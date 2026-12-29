package build

import (
	"go/build"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"golang.org/x/tools/go/buildutil"

	"github.com/gopherjs/gopherjs/compiler/gopherjspkg"
)

func init() {
	gopherjspkg.RegisterFS(http.Dir(".."))
}

func TestSimpleCtx(t *testing.T) {
	e := DefaultEnv()

	gopherjsRoot := filepath.Join(e.GOROOT, "src", "github.com", "gopherjs", "gopherjs")
	fs := &withPrefix{gopherjspkg.FS, gopherjsRoot}
	ec := embeddedCtx(fs, e)
	ec.bctx.JoinPath = filepath.Join // Avoid diffs in the test on Windows.

	gc := goCtx(e)

	t.Run("exists", func(t *testing.T) {
		tests := []struct {
			name     string
			buildCtx XContext
			wantPkg  *PackageData
		}{
			{
				name:     `embeddedCtx`,
				buildCtx: ec,
				wantPkg: &PackageData{
					Package:   expectedPackage(&ec.bctx, "github.com/gopherjs/gopherjs/js", "wasm"),
					IsVirtual: true,
				},
			}, {
				name:     `goCtx`,
				buildCtx: gc,
				wantPkg: &PackageData{
					Package:   expectedPackage(&gc.bctx, "fmt", "wasm"),
					IsVirtual: false,
				},
			},
		}

		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				importPath := test.wantPkg.ImportPath
				got, err := test.buildCtx.Import(importPath, "", build.FindOnly)
				if err != nil {
					t.Fatalf("ec.Import(%q) returned error: %s. Want: no error.", importPath, err)
				}
				if diff := cmp.Diff(test.wantPkg, got, cmpopts.IgnoreUnexported(*got)); diff != "" {
					t.Errorf("ec.Import(%q) returned diff (-want,+got):\n%s", importPath, diff)
				}
			})
		}
	})

	t.Run("not found", func(t *testing.T) {
		tests := []struct {
			name       string
			buildCtx   XContext
			importPath string
		}{
			{
				name:       `embeddedCtx`,
				buildCtx:   ec,
				importPath: "package/not/found",
			}, {
				name:       `goCtx outside of the main module`,
				buildCtx:   gc,
				importPath: "package/not/found",
			}, {
				name:       `goCtx in the main module`,
				buildCtx:   gc,
				importPath: "github.com/gopherjs/gopherjs/not/found",
			},
		}

		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				_, err := ec.Import(test.importPath, "", build.FindOnly)
				want := "cannot find package"
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("ec.Import(%q) returned error: %s. Want error containing %q.", test.importPath, err, want)
				}
			})
		}
	})
}

func TestImportIncJSBuildConstraints(t *testing.T) {
	files := map[string]string{
		"p.go":            "package p",
		"debug.inc.js":    "//go:build debug && js && ecmascript\n\n/debug/.test(input);",
		"legacy.inc.js":   "// +build debug\n// +build go1.21\n\nlegacy();",
		"release.inc.js":  "//go:build !debug\n\nrelease();",
		"future.inc.js":   "//go:build go1.999\n\nfuture();",
		"wasm.inc.js":     "//go:build wasm\n\nwasm();",
		"plain.inc.js":    "plain();\n//go:build ignore\n",
		".hidden.inc.js":  "//go:build (",
		"_ignored.inc.js": "//go:build (",
	}
	ctx := simpleCtx{bctx: *buildutil.FakeContext(map[string]map[string]string{
		"example.org/p": files,
		"p":             files,
	})}
	ctx.bctx.GOOS, ctx.bctx.GOARCH = "js", "ecmascript"
	ctx.bctx.ReleaseTags = []string{"go1.21"}

	for _, tt := range []struct {
		pkg  string
		tags []string
		want []string
	}{
		{"example.org/p", nil, []string{"plain.inc.js", "release.inc.js"}},
		{"example.org/p", []string{"debug"}, []string{"debug.inc.js", "legacy.inc.js", "plain.inc.js"}},
		// Standard library packages use js/wasm, including their .inc.js files.
		{"p", nil, []string{"plain.inc.js", "release.inc.js", "wasm.inc.js"}},
	} {
		ctx.bctx.BuildTags = tt.tags
		pkg, err := ctx.Import(tt.pkg, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range pkg.JSFiles {
			got = append(got, filepath.Base(f.Path))
		}
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("Import(%q) with tags %v (-want +got):\n%s", tt.pkg, tt.tags, diff)
		}
	}
}

func TestImportInvalidIncJSBuildConstraint(t *testing.T) {
	ctx := simpleCtx{bctx: *buildutil.FakeContext(map[string]map[string]string{
		"p": {"p.go": "package p", "bad.inc.js": "//go:build debug &&\n\nrun();"},
	})}
	if _, err := ctx.Import("p", "", 0); err == nil || !strings.Contains(err.Error(), "bad.inc.js") {
		t.Errorf("expected an error naming bad.inc.js, got %v", err)
	}
}

func TestImportShouldIncludeIncJSFilesHoldingNULBytes(t *testing.T) {
	const source = "var s = \"\x00 +build\";"
	ctx := simpleCtx{bctx: *buildutil.FakeContext(map[string]map[string]string{
		"p": {"p.go": "package p", "nul.inc.js": source},
	})}
	pkg, err := ctx.Import("p", "", 0)
	if err != nil {
		t.Fatalf("should include an unconstrained .inc.js file that holds a NUL byte and mentions +build: %v", err)
	}
	var got []string
	for _, f := range pkg.JSFiles {
		got = append(got, string(f.Content))
	}
	if diff := cmp.Diff([]string{source}, got); diff != "" {
		t.Errorf("should include the .inc.js file with its contents unchanged (-want +got):\n%s", diff)
	}
}

func TestImportShouldIncludeOnlyIncJSFilesNamedForTheTarget(t *testing.T) {
	ctx := simpleCtx{bctx: *buildutil.FakeContext(map[string]map[string]string{
		"example.org/p": {"p.go": "package p", "app_js.inc.js": "js();", "app_windows.inc.js": "windows();", "app_linux.inc.js": "//go:build js\n\nlinux();"},
	})}
	ctx.bctx.GOOS, ctx.bctx.GOARCH = "js", "ecmascript"
	pkg, err := ctx.Import("example.org/p", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range pkg.JSFiles {
		got = append(got, filepath.Base(f.Path))
	}
	if diff := cmp.Diff([]string{"app_js.inc.js"}, got); diff != "" {
		t.Errorf("should include only the .inc.js files whose filename suffix matches the build target (-want +got):\n%s", diff)
	}
}

func TestChainedCtx(t *testing.T) {
	// Construct a chained context of two fake contexts so that we could verify
	// fallback behavior.
	cc := chainedCtx{
		primary: simpleCtx{
			bctx: *buildutil.FakeContext(map[string]map[string]string{
				"primaryonly": {"po.go": "package primaryonly"},
				"both":        {"both.go": "package both"},
			}),
			isVirtual: false,
		},
		secondary: simpleCtx{
			bctx: *buildutil.FakeContext(map[string]map[string]string{
				"both":          {"both_secondary.go": "package both"},
				"secondaryonly": {"so.go": "package secondaryonly"},
			}),
			isVirtual: true,
		},
	}

	tests := []struct {
		importPath      string
		wantFromPrimary bool
	}{
		{
			importPath:      "primaryonly",
			wantFromPrimary: true,
		}, {
			importPath:      "both",
			wantFromPrimary: true,
		}, {
			importPath:      "secondaryonly",
			wantFromPrimary: false,
		},
	}

	for _, test := range tests {
		t.Run(test.importPath, func(t *testing.T) {
			pkg, err := cc.Import(test.importPath, "", 0)
			if err != nil {
				t.Errorf("cc.Import() returned error: %v. Want: no error.", err)
			}
			gotFromPrimary := !pkg.IsVirtual
			if gotFromPrimary != test.wantFromPrimary {
				t.Errorf("Got package imported from primary: %t. Want: %t.", gotFromPrimary, test.wantFromPrimary)
			}
		})
	}
}

func TestIsStd(t *testing.T) {
	realGOROOT := goCtx(DefaultEnv())
	overlayGOROOT := overlayCtx(DefaultEnv())
	gopherjsPackages := gopherjsCtx(DefaultEnv())
	tests := []struct {
		descr      string
		importPath string
		context    *simpleCtx
		want       bool
	}{
		{
			descr:      "real goroot, standard package",
			importPath: "fmt",
			context:    realGOROOT,
			want:       true,
		},
		{
			descr:      "real goroot, non-standard package",
			importPath: "github.com/gopherjs/gopherjs/build",
			context:    realGOROOT,
			want:       false,
		},
		{
			descr:      "real goroot, non-exiting package",
			importPath: "does/not/exist",
			context:    realGOROOT,
			want:       false,
		},
		{
			descr:      "overlay goroot, standard package",
			importPath: "fmt",
			context:    overlayGOROOT,
			want:       true,
		},
		{
			descr:      "embedded gopherjs packages, gopherjs/js package",
			importPath: "github.com/gopherjs/gopherjs/js",
			context:    gopherjsPackages,
			// When user's source tree doesn't contain gopherjs package (e.g. it uses
			// syscall/js API only), we pretend that gopherjs/js package is included
			// in the standard library.
			want: true,
		},
	}

	for _, test := range tests {
		t.Run(test.descr, func(t *testing.T) {
			got := test.context.isStd(test.importPath, "")
			if got != test.want {
				t.Errorf("Got: simpleCtx.isStd(%q) = %v. Want: %v", test.importPath, got, test.want)
			}
		})
	}
}

func TestIsDefinitelyNotStdImportPath(t *testing.T) {
	tests := []struct {
		name       string
		importPath string
		expected   bool
	}{
		{
			name:     "empty path",
			expected: true,
		},
		{
			name:       "relative local import",
			importPath: "./pkg",
			expected:   true,
		},
		{
			name:       "parent local import",
			importPath: "../pkg",
			expected:   true,
		},
		{
			name:       "dot in first element",
			importPath: "github.com/gopherjs/gopherjs/build",
			expected:   true,
		},
		{
			name:       "standard package",
			importPath: "fmt",
		},
		{
			name:       "standard subpackage",
			importPath: "net/http",
		},
	}

	for _, test := range tests {
		t.Run(test.name,
			func(t *testing.T) {
				actual := isDefinitelyNotStdImportPath(test.importPath)
				if actual != test.expected {
					t.Errorf("isDefinitelyNotStdImportPath(%q) = %v, expected %v",
						test.importPath,
						actual,
						test.expected)
				}
			})
	}
}

func expectedPackage(bctx *build.Context, importPath string, goarch string) *build.Package {
	targetRoot := filepath.Clean(filepath.Join(bctx.GOROOT, "pkg", bctx.GOOS+"_"+goarch))
	return &build.Package{
		Dir:           filepath.Join(bctx.GOROOT, "src", importPath),
		ImportPath:    importPath,
		Root:          bctx.GOROOT,
		SrcRoot:       filepath.Join(bctx.GOROOT, "src"),
		PkgRoot:       filepath.Join(bctx.GOROOT, "pkg"),
		PkgTargetRoot: targetRoot,
		BinDir:        filepath.Join(bctx.GOROOT, "bin"),
		Goroot:        true,
		PkgObj:        ``, // not populated for Goroot packages since 1.20
	}
}
