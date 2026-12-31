package build

import (
	"fmt"
	gobuild "go/build"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/shurcooL/go/importgraphutil"

	"github.com/gopherjs/gopherjs/compiler"
	"github.com/gopherjs/gopherjs/internal/srctesting"
)

// Natives augment the standard library with GopherJS-specific changes.
// This test ensures that none of the standard library packages are modified
// in a way that adds imports which the original upstream standard library package
// does not already import. Doing that can increase generated output size or cause
// other unexpected issues (since the cmd/go tool does not know about these extra imports),
// so it's best to avoid it.
//
// It checks all standard library packages. Each package is considered as a normal
// package, as a test package, and as an external test package.
func TestNativesDontImportExtraPackages(t *testing.T) {
	// Calculate the forward import graph for all standard library packages.
	// It's needed for populateImportSet.
	stdOnly := goCtx(DefaultEnv())
	// Skip post-load package tweaks, since we are interested in the complete set
	// of original sources.
	stdOnly.noPostTweaks = true
	// We only care about standard library, so skip all GOPATH packages.
	stdOnly.bctx.GOPATH = ""
	forward, _, err := importgraphutil.BuildNoTests(&stdOnly.bctx)
	if err != nil {
		t.Fatalf("importgraphutil.BuildNoTests: %v", err)
	}

	// populateImportSet takes a slice of imports, and populates set with those
	// imports, as well as their transitive dependencies. That way, the set can
	// be quickly queried to check if a package is in the import graph of imports.
	//
	// Note, this does not include transitive imports of test/xtest packages,
	// which could cause some false positives. It currently doesn't, but if it does,
	// then support for that should be added here.
	populateImportSet := func(imports []string) stringSet {
		set := stringSet{}
		for _, p := range imports {
			set[p] = struct{}{}
			switch p {
			case "sync":
				set["github.com/gopherjs/gopherjs/nosync"] = struct{}{}
			}
			transitiveImports := forward.Search(p)
			for p := range transitiveImports {
				set[p] = struct{}{}
			}
		}
		return set
	}

	// Check all standard library packages.
	//
	// The general strategy is to first import each standard library package using the
	// normal build.Import, which returns a *build.Package. That contains Imports, TestImports,
	// and XTestImports values that are considered the "real imports".
	//
	// That list of direct imports is then expanded to the transitive closure by populateImportSet,
	// meaning all packages that are indirectly imported are also added to the set.
	//
	// Then, github.com/gopherjs/gopherjs/build.parseAndAugment(*build.Package) returns []*ast.File.
	// Those augmented parsed Go files of the package are checked, one file at at time, one import
	// at a time. Each import is verified to belong in the set of allowed real imports.
	matches, matchErr := stdOnly.Match([]string{"std"})
	if matchErr != nil {
		t.Fatalf("Failed to list standard library packages: %s", err)
	}
	for _, pkgName := range matches {
		pkgName := pkgName // Capture for the goroutine.
		t.Run(pkgName, func(t *testing.T) {
			t.Parallel()

			pkg, err := stdOnly.Import(pkgName, "", gobuild.ImportComment)
			if err != nil {
				t.Fatalf("gobuild.Import: %v", err)
			}

			for _, pkgVariant := range []*PackageData{pkg, pkg.TestPackage(), pkg.XTestPackage()} {
				t.Logf("Checking package %s...", pkgVariant)

				// Capture the set of unmodified package imports.
				realImports := populateImportSet(pkgVariant.Imports)

				// Use parseAndAugment to get a list of augmented AST files.
				fset := token.NewFileSet()
				files, _, err := parseAndAugment(stdOnly, pkgVariant, pkgVariant.IsTest, fset)
				if err != nil {
					t.Fatalf("github.com/gopherjs/gopherjs/build.parseAndAugment: %v", err)
				}

				// Verify imports of augmented AST files.
				for _, f := range files {
					fileName := fset.File(f.Pos()).Name()
					for _, imp := range f.Imports {
						importPath, err := strconv.Unquote(imp.Path.Value)
						if err != nil {
							t.Fatalf("strconv.Unquote(%v): %v", imp.Path.Value, err)
						}
						if importPath == "github.com/gopherjs/gopherjs/js" {
							continue
						}
						if _, ok := realImports[importPath]; !ok {
							t.Errorf("augmented package %q imports %q in file %v, but real %q doesn't:\nrealImports = %v",
								pkgVariant, importPath, fileName, pkgVariant.ImportPath, realImports)
						}
					}
				}
			}
		})
	}
}

// stringSet is used to print a set of strings in a more readable way.
type stringSet map[string]struct{}

func (m stringSet) String() string {
	s := make([]string, 0, len(m))
	for v := range m {
		s = append(s, v)
	}
	return fmt.Sprintf("%q", s)
}

func TestOverlayAugmentation(t *testing.T) {
	tests := []struct {
		desc         string
		src          string
		noCodeChange bool
		want         string
		expInfo      map[string]overrideInfo
	}{
		{
			desc: `remove function`,
			src: `func Foo(a, b int) int {
					return a + b
				}`,
			noCodeChange: true,
			expInfo: map[string]overrideInfo{
				`Foo`: {},
			},
		}, {
			desc: `keep function`,
			src: `//gopherjs:keep-original
				func Foo(a, b int) int {
					return a + b
				}`,
			noCodeChange: true,
			expInfo: map[string]overrideInfo{
				`Foo`: {keepOriginal: true},
			},
		}, {
			desc: `remove constants and values`,
			src: `import "time"

				const (
					foo = 42
					bar = "gopherjs"
				)

				var now = time.Now`,
			noCodeChange: true,
			expInfo: map[string]overrideInfo{
				`foo`: {},
				`bar`: {},
				`now`: {},
			},
		}, {
			desc: `remove types`,
			src: `type (
					foo struct {}
					bar int
				)

				type bob interface {}`,
			noCodeChange: true,
			expInfo: map[string]overrideInfo{
				`foo`: {},
				`bar`: {},
				`bob`: {},
			},
		}, {
			desc: `remove methods`,
			src: `type Foo struct {
					bar int
				}

				func (x *Foo) GetBar() int    { return x.bar }
				func (x *Foo) SetBar(bar int) { x.bar = bar }`,
			noCodeChange: true,
			expInfo: map[string]overrideInfo{
				`Foo`:        {},
				`Foo.GetBar`: {},
				`Foo.SetBar`: {},
			},
		}, {
			desc: `remove generics`,
			src: `import "cmp"

				type Pointer[T any] struct {}

				func Sort[S ~[]E, E cmp.Ordered](x S) {}

				// this is a stub for "func Equal[S ~[]E, E any](s1, s2 S) bool {}"
				func Equal[S ~[]E, E any](s1, s2 S) bool {}`,
			noCodeChange: true,
			expInfo: map[string]overrideInfo{
				`Pointer`: {},
				`Sort`:    {},
				`Equal`:   {},
			},
		}, {
			desc:    `prune an unused import`,
			src:     `import foo "some/other/bar"`,
			want:    ``,
			expInfo: map[string]overrideInfo{},
		}, {
			desc: `purge function`,
			src: `//gopherjs:purge
				func Foo(a, b int) int {
					return a + b
				}`,
			want: ``,
			expInfo: map[string]overrideInfo{
				`Foo`: {},
			},
		}, {
			desc: `purge struct removes an import`,
			src: `import "bytes"
				import "math"

				//gopherjs:purge
				type Foo struct {
					bar *bytes.Buffer
				}

				const Tau = math.Pi * 2.0`,
			want: `import "math"

				const Tau = math.Pi * 2.0`,
			expInfo: map[string]overrideInfo{
				`Foo`: {purgeMethods: true},
				`Tau`: {},
			},
		}, {
			desc: `purge whole type decl`,
			src: `//gopherjs:purge
				type (
					Foo struct {}
					bar any
					bob int
				)`,
			want: ``,
			expInfo: map[string]overrideInfo{
				`Foo`: {purgeMethods: true},
				`bar`: {purgeMethods: true},
				`bob`: {purgeMethods: true},
			},
		}, {
			desc: `purge part of type decl`,
			src: `type (
					Foo struct {}

					//gopherjs:purge
					bar any

					//gopherjs:purge
					bob int
				)`,
			want: `type (
					Foo struct {}
				)`,
			expInfo: map[string]overrideInfo{
				`Foo`: {},
				`bar`: {purgeMethods: true},
				`bob`: {purgeMethods: true},
			},
		}, {
			desc: `purge all of a type decl`,
			src: `type (
					//gopherjs:purge
					Foo struct {}
				)`,
			want: ``,
			expInfo: map[string]overrideInfo{
				`Foo`: {purgeMethods: true},
			},
		}, {
			desc: `remove and purge values`,
			src: `import "time"

				const (
					foo = 42
					//gopherjs:purge
					bar = "gopherjs"
				)

				//gopherjs:purge
				var now = time.Now`,
			want: `const (
					foo = 42
				)`,
			expInfo: map[string]overrideInfo{
				`foo`: {},
				`bar`: {},
				`now`: {},
			},
		}, {
			desc: `purge all value names`,
			src: `//gopherjs:purge
				var foo, bar int

				//gopherjs:purge
				const bob, sal = 12, 42`,
			want: ``,
			expInfo: map[string]overrideInfo{
				`foo`: {},
				`bar`: {},
				`bob`: {},
				`sal`: {},
			},
		}, {
			desc: `imports not confused by local variables`,
			src: `import (
					"cmp"
					"time"
				)

				//gopherjs:purge
				func Sort[S ~[]E, E cmp.Ordered](x S) {}

				func SecondsSince(start time.Time) int {
					cmp := time.Now().Sub(start)
					return int(cmp.Second())
				}`,
			want: `import (
					"time"
				)

				func SecondsSince(start time.Time) int {
					cmp := time.Now().Sub(start)
					return int(cmp.Second())
				}`,
			expInfo: map[string]overrideInfo{
				`Sort`:         {},
				`SecondsSince`: {},
			},
		}, {
			desc: `purge generics`,
			src: `import "cmp"

				//gopherjs:purge
				type Pointer[T any] struct {}

				//gopherjs:purge
				func Sort[S ~[]E, E cmp.Ordered](x S) {}

				// stub for "func Equal[S ~[]E, E any](s1, s2 S) bool"
				func Equal() {}`,
			want: `// stub for "func Equal[S ~[]E, E any](s1, s2 S) bool"
				func Equal() {}`,
			expInfo: map[string]overrideInfo{
				`Pointer`: {purgeMethods: true},
				`Sort`:    {},
				`Equal`:   {},
			},
		}, {
			desc: `remove unsafe and embed if not needed`,
			src: `import "unsafe"
				import "embed"

				//gopherjs:purge
				var eFile embed.FS

				//gopherjs:purge
				func SwapPointer(addr *unsafe.Pointer, new unsafe.Pointer) (old unsafe.Pointer)`,
			want: ``,
			expInfo: map[string]overrideInfo{
				`SwapPointer`: {},
				`eFile`:       {},
			},
		}, {
			desc: `keep unsafe and embed for directives`,
			src: `import "unsafe"
				import "embed"

				//go:embed hello.txt
				var eFile embed.FS

				//go:linkname runtimeNano runtime.nanotime
				func runtimeNano() int64`,
			want: `import _ "unsafe"
				import "embed"

				//go:embed hello.txt
				var eFile embed.FS
				
				//go:linkname runtimeNano runtime.nanotime
				func runtimeNano() int64`,
			expInfo: map[string]overrideInfo{
				`eFile`:       {},
				`runtimeNano`: {},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			const pkgName = "package testpackage\n\n"
			if test.noCodeChange {
				test.want = test.src
			}

			f := srctesting.New(t)
			fileSrc := f.Parse("test.go", pkgName+test.src)

			overrides := map[string]overrideInfo{}
			augmentOverlayFile(fileSrc, overrides)
			pruneImports(fileSrc)

			got := srctesting.Format(t, f.FileSet, fileSrc)

			fileWant := f.Parse("test.go", pkgName+test.want)
			want := srctesting.Format(t, f.FileSet, fileWant)

			if got != want {
				t.Errorf("augmentOverlayFile and pruneImports got unexpected code:\n"+
					"returned:\n\t%q\nwant:\n\t%q", got, want)
			}

			for key, expInfo := range test.expInfo {
				if gotInfo, ok := overrides[key]; !ok {
					t.Errorf(`%q was expected but not gotten`, key)
				} else if expInfo != gotInfo {
					t.Errorf(`%q had wrong info, got %+v`, key, gotInfo)
				}
			}
			for key, gotInfo := range overrides {
				if _, ok := test.expInfo[key]; !ok {
					t.Errorf(`%q with %+v was not expected`, key, gotInfo)
				}
			}
		})
	}
}

func TestOriginalAugmentation(t *testing.T) {
	tests := []struct {
		desc string
		info map[string]overrideInfo
		src  string
		want string
	}{
		{
			desc: `do not affect function`,
			info: map[string]overrideInfo{},
			src: `func Foo(a, b int) int {
						return a + b
					}`,
			want: `func Foo(a, b int) int {
						return a + b
					}`,
		}, {
			desc: `change unnamed sync import`,
			info: map[string]overrideInfo{},
			src: `import "sync"

				var _ = &sync.Mutex{}`,
			want: `import sync "github.com/gopherjs/gopherjs/nosync"

				var _ = &sync.Mutex{}`,
		}, {
			desc: `change named sync import`,
			info: map[string]overrideInfo{},
			src: `import foo "sync"

				var _ = &foo.Mutex{}`,
			want: `import foo "github.com/gopherjs/gopherjs/nosync"

				var _ = &foo.Mutex{}`,
		}, {
			desc: `remove function`,
			info: map[string]overrideInfo{
				`Foo`: {},
			},
			src: `func Foo(a, b int) int {
					return a + b
				}`,
			want: ``,
		}, {
			desc: `keep original function`,
			info: map[string]overrideInfo{
				`Foo`: {keepOriginal: true},
			},
			src: `func Foo(a, b int) int {
					return a + b
				}`,
			want: `func _gopherjs_original_Foo(a, b int) int {
					return a + b
				}`,
		}, {
			desc: `remove types and values`,
			info: map[string]overrideInfo{
				`Foo`:  {},
				`now`:  {},
				`bar1`: {},
			},
			src: `import "time"

				type Foo interface{
					bob(a, b string) string
				}

				var now = time.Now
				const bar1, bar2 = 21, 42`,
			want: `const bar2 = 42`,
		}, {
			desc: `remove in multi-value context`,
			info: map[string]overrideInfo{
				`bar`: {},
			},
			src: `const foo, bar = func() (int, int) {
					return 24, 12
				}()`,
			want: `const foo, _ = func() (int, int) {
					return 24, 12
				}()`,
		}, {
			desc: `full remove in multi-value context`,
			info: map[string]overrideInfo{
				`bar`: {},
			},
			src: `const _, bar = func() (int, int) {
					return 24, 12
				}()`,
			want: ``,
		}, {
			desc: `remove methods`,
			info: map[string]overrideInfo{
				`Foo.GetBar`: {},
				`Foo.SetBar`: {},
			},
			src: `
				func (x Foo) GetBar() int     { return x.bar }
				func (x *Foo) SetBar(bar int) { x.bar = bar }`,
			want: ``,
		}, {
			desc: `purge struct and methods`,
			info: map[string]overrideInfo{
				`Foo`: {purgeMethods: true},
			},
			src: `type Foo struct{
					bar int
				}

				func (f Foo) GetBar() int     { return f.bar }
				func (f *Foo) SetBar(bar int) { f.bar = bar }

				func NewFoo(bar int) *Foo { return &Foo{bar: bar} }`,
			// NewFoo is not removed automatically since
			// only functions with Foo as a receiver are removed.
			want: `func NewFoo(bar int) *Foo { return &Foo{bar: bar} }`,
		}, {
			desc: `remove generics`,
			info: map[string]overrideInfo{
				`Pointer`: {},
				`Sort`:    {},
				`Equal`:   {},
			},
			src: `import "cmp"
			
				// keeps the isOnlyImports from skipping what is being tested.
				func foo() {}

				type Pointer[T any] struct {}

				func Sort[S ~[]E, E cmp.Ordered](x S) {}

				// overlay had stub "func Equal() {}"
				func Equal[S ~[]E, E any](s1, s2 S) bool {}`,
			want: `// keeps the isOnlyImports from skipping what is being tested.
				func foo() {}`,
		}, {
			desc: `purge generics`,
			info: map[string]overrideInfo{
				`Pointer`: {purgeMethods: true},
				`Sort`:    {},
				`Equal`:   {},
			},
			src: `import "cmp"

				// keeps the isOnlyImports from skipping what is being tested.
				func foo() {}

				type Pointer[T any] struct {}
				func (x *Pointer[T]) Load() *T {}
				func (x *Pointer[T]) Store(val *T) {}

				func Sort[S ~[]E, E cmp.Ordered](x S) {}

				// overlay had stub "func Equal() {}"
				func Equal[S ~[]E, E any](s1, s2 S) bool {}`,
			want: `// keeps the isOnlyImports from skipping what is being tested.
				func foo() {}`,
		}, {
			desc: `prune an unused import`,
			info: map[string]overrideInfo{},
			src: `import foo "some/other/bar"
			
				// keeps the isOnlyImports from skipping what is being tested.
				func foo() {}`,
			want: `// keeps the isOnlyImports from skipping what is being tested.
				func foo() {}`,
		}, {
			desc: `override signature of function`,
			info: map[string]overrideInfo{
				`Foo`: {
					overrideSignature: srctesting.ParseFuncDecl(t,
						`package whatever
						func Foo(a, b any) (any, bool) {}`),
				},
			},
			src: `func Foo[T comparable](a, b T) (T, bool) {
					if a == b {
						return a, true
					}
					return b, false
				}`,
			want: `func Foo(a, b any) (any, bool) {
				if a == b {
					return a, true
				}
				return b, false
			}`,
		}, {
			desc: `override signature of method`,
			info: map[string]overrideInfo{
				`Foo.Bar`: {
					overrideSignature: srctesting.ParseFuncDecl(t,
						`package whatever
						func (r *Foo) Bar(a, b any) (any, bool) {}`),
				},
			},
			src: `func (r *Foo[T]) Bar(a, b T) (T, bool) {
					if r.isSame(a, b) {
						return a, true
					}
					return b, false
				}`,
			want: `func (r *Foo) Bar(a, b any) (any, bool) {
					if r.isSame(a, b) {
						return a, true
					}
					return b, false
				}`,
		}, {
			desc: `empty file removes all imports`,
			info: map[string]overrideInfo{
				`foo`: {},
			},
			src: `import . "math/rand"
				func foo() int {
					return Int()
				}`,
			want: ``,
		}, {
			desc: `empty file with directive`,
			info: map[string]overrideInfo{
				`foo`: {},
			},
			src: `//go:linkname foo bar
				import _ "unsafe"`,
			want: `//go:linkname foo bar
				import _ "unsafe"`,
		}, {
			desc: `multiple imports for directives`,
			info: map[string]overrideInfo{
				`A`: {},
				`C`: {},
			},
			src: `import "unsafe"
				import "embed"

				//go:embed hello.txt
				var A embed.FS

				//go:embed goodbye.txt
				var B string
				
				var C unsafe.Pointer
				
				// override Now with hardcoded time for testing
				//go:linkname timeNow time.Now
				func timeNow() time.Time {
					return time.Date(2012, 8, 6, 0, 0, 0, 0, time.UTC)
				}`,
			want: `import _ "unsafe"
				import _ "embed"

				//go:embed goodbye.txt
				var B string

				// override Now with hardcoded time for testing
				//go:linkname timeNow time.Now
				func timeNow() time.Time {
					return time.Date(2012, 8, 6, 0, 0, 0, 0, time.UTC)
				}`,
		},
	}

	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			pkgName := "package testpackage\n\n"
			importPath := `math/rand`
			f := srctesting.New(t)
			fileSrc := f.Parse("test.go", pkgName+test.src)

			augmentOriginalImports(importPath, fileSrc)
			found := make(map[string]struct{})
			augmentOriginalFile(fileSrc, test.info, found)
			if err := checkOverrides(test.info, found, importPath); err != nil {
				t.Errorf("check overrides: %v", err)
			}
			pruneImports(fileSrc)

			got := srctesting.Format(t, f.FileSet, fileSrc)

			fileWant := f.Parse("test.go", pkgName+test.want)
			want := srctesting.Format(t, f.FileSet, fileWant)

			if got != want {
				t.Errorf("augmentOriginalImports, augmentOriginalFile, and pruneImports got unexpected code:\n"+
					"returned:\n\t%q\nwant:\n\t%q", got, want)
			}
		})
	}
}

func TestImportCycle(t *testing.T) {
	files := map[string]string{
		"go.mod":               "module example.com/cycle\n\ngo 1.21\n",
		"self/self.go":         "package self\n\nimport _ \"example.com/cycle/self\"\n",
		"a/a.go":               "package a\n\nimport _ \"example.com/cycle/b\"\n",
		"b/b.go":               "package b\n\nimport _ \"example.com/cycle/c\"\n",
		"c/c.go":               "package c\n\nimport _ \"example.com/cycle/b\"\n",
		"diamond/main.go":      "package main\n\nimport (\n\t_ \"example.com/cycle/left\"\n\t_ \"example.com/cycle/right\"\n)\n\nfunc main() {}\n",
		"left/left.go":         "package left\n\nimport _ \"example.com/cycle/bottom\"\n",
		"right/right.go":       "package right\n\nimport _ \"example.com/cycle/bottom\"\n",
		"bottom/bottom.go":     "package bottom\n",
		"xtest/xtest.go":       "package xtest\n",
		"xtest/x_test.go":      "package xtest_test\n\nimport _ \"example.com/cycle/helper\"\n",
		"intest/intest.go":     "package intest\n",
		"intest/in_test.go":    "package intest\n\nimport _ \"example.com/cycle/inhelper\"\n",
		"inhelper/inhelper.go": "package inhelper\n\nimport _ \"example.com/cycle/intest\"\n",
		"helper/helper.go":     "package helper\n\nimport _ \"example.com/cycle/xtest\"\n",
	}
	root := t.TempDir()
	for name, src := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Imports are resolved relative to the module in the current directory.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)

	tests := []struct {
		desc    string
		pkg     string
		isTest  bool
		wantErr string // Empty if no error is expected.
	}{
		{
			desc:    "package imports itself",
			pkg:     "self",
			wantErr: "import cycle not allowed: example.com/cycle/self imports example.com/cycle/self",
		}, {
			desc:    "cycle below the root package",
			pkg:     "a",
			wantErr: "import cycle not allowed: example.com/cycle/b imports example.com/cycle/c imports example.com/cycle/b",
		}, {
			desc:    "root package is a part of the cycle",
			pkg:     "b",
			wantErr: "import cycle not allowed: example.com/cycle/c imports example.com/cycle/b imports example.com/cycle/c",
		}, {
			desc: "package imported twice",
			pkg:  "diamond",
		}, {
			desc:   "external test imports a package that imports the tested one",
			pkg:    "xtest",
			isTest: true,
		}, {
			desc:    "internal test imports a package that imports the tested one",
			pkg:     "intest",
			isTest:  true,
			wantErr: "import cycle not allowed: example.com/cycle/inhelper indirectly imports itself",
		},
	}

	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			s, err := NewSession(&Options{NoCache: true})
			if err != nil {
				t.Fatalf("Got: NewSession() returned error: %s. Want: no error.", err)
			}
			pkg, err := s.XContext().Import("example.com/cycle/"+test.pkg, root, 0)
			if err != nil {
				t.Fatalf("Got: Import(%q) returned error: %s. Want: no error.", test.pkg, err)
			}

			if test.isTest {
				if _, err := s.LoadPackages(pkg.TestPackage()); err != nil {
					t.Fatalf("Got: error: %s. Want: no error.", err)
				}
				_, err = s.LoadPackages(pkg.XTestPackage())
			} else {
				_, err = s.LoadPackages(pkg)
			}
			if err == nil {
				err = compiler.PrepareAllSources(s.GetSortedSources(), s.SourcesForImport, types.NewContext())
			}

			if test.wantErr == "" {
				if err != nil {
					t.Errorf("Got: error: %s. Want: no error.", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Errorf("Got: error: %v. Want: error containing %q.", err, test.wantErr)
			}
		})
	}
}
