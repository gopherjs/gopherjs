package sourcemapx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeModulePaths(t *testing.T) {
	root := t.TempDir()
	module := filepath.Join(root, "module")
	dep := filepath.Join(root, "dependency")
	for _, dir := range []string{module, dep} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(dir, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(module, "module example.com/app\n\ngo 1.21\n")
	write(dep, "// dependency\nmodule \"example.com/dependency\"\n\ngo 1.21\n")

	gopath := filepath.Join(root, "gopath")
	goroot := filepath.Join(root, "goroot")
	loads := 0
	f := &Filter{}
	f.EnableMapping("out.js", goroot, gopath, false)
	f.SetPackagePaths(func() map[string]string {
		loads++
		return map[string]string{
			filepath.Join(module, "a"):        "example.com/app/a",
			filepath.Join(module, "b"):        "example.com/app/b",
			filepath.Join(root, "replaced"):   "example.com/original",
			filepath.Join(root, "standalone"): "main",
			filepath.Join(module, "command"):  "main",
		}
	})

	tests := []struct {
		name string
		file string
		want string
	}{
		{"first package", filepath.Join(module, "a", "util.go"), "example.com/app/a/util.go"},
		{"second package", filepath.Join(module, "b", "util.go"), "example.com/app/b/util.go"},
		{"JavaScript source", filepath.Join(module, "a", "helper.inc.js"), "example.com/app/a/helper.inc.js"},
		{"direct file build", filepath.Join(module, "command", "main.go"), "example.com/app/command/main.go"},
		{"package without session metadata", filepath.Join(dep, "util.go"), "example.com/dependency/util.go"},
		{"replaced module", filepath.Join(root, "replaced", "util.go"), "example.com/original/util.go"},
		{"unknown file", filepath.Join(root, "standalone", "main.go"), "main.go"},
		{"GOPATH", filepath.Join(gopath, "src", "example.com", "legacy", "util.go"), "/example.com/legacy/util.go"},
		{"GOROOT", filepath.Join(goroot, "src", "fmt", "print.go"), "/fmt/print.go"},
		{"trimmed path", "github.com/gopherjs/gopherjs/compiler/prelude/goroutines.js", "github.com/gopherjs/gopherjs/compiler/prelude/goroutines.js"},
		{"relative file", "main.go", "main.go"},
		{"relative parent path", "../private/main.go", "main.go"},
		{"empty", "", "."},
	}
	for i := 0; i < 2; i++ {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := f.normalizePath(tt.file); got != tt.want {
					t.Errorf("normalizePath(%q) = %q, want %q", tt.file, got, tt.want)
				}
			})
		}
	}
	if loads != 1 {
		t.Errorf("package paths loaded %d times, want 1", loads)
	}

	local := filepath.Join(module, "a", "util.go")
	f.EnableMapping("out.js", goroot, gopath, true)
	if got := f.normalizePath(local); got != local {
		t.Errorf("local mapping = %q, want %q", got, local)
	}
}
