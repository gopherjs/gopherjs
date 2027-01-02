package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestListCommand(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"go.mod":          "module example.test/list\n\ngo 1.21\n",
		"root.go":         "package root\n",
		"browser/only.go": "//go:build js && ecmascript\n\npackage browser\n",
		"server/only.go":  "//go:build !js\n\npackage server\n",
		"extra/only.go":   "//go:build listtest\n\npackage extra\n",
	} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(cwd); err != nil {
			t.Error(err)
		}
	})
	// Exercise the default target even if the test runner overrides the host target.
	t.Setenv("GOOS", "js")
	t.Setenv("GOARCH", "ecmascript")

	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"current", nil, "example.test/list\n"},
		{"pattern", []string{"./..."}, "example.test/list\nexample.test/list/browser\n"},
		{"tags", []string{"--tags=listtest", "./..."}, "example.test/list\nexample.test/list/browser\nexample.test/list/extra\n"},
		{"no matches", []string{"./server/..."}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			cmd := newListCommand()
			cmd.SetArgs(tt.args)
			cmd.SetOut(&out)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tt.want {
				t.Errorf("list %v = %q, want %q", tt.args, got, tt.want)
			}
		})
	}
}
