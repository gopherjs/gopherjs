package build

import (
	"errors"
	"go/build"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestPkgCacheMatchesImport(t *testing.T) {
	bctx := goListCacheCtx(t).bctx
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		importPath string
		srcDir     string
		mode       build.ImportMode
	}{
		{name: "main module package", importPath: "github.com/gopherjs/gopherjs/compiler"},
		{name: "dependency", importPath: "github.com/spf13/cobra"},
		{name: "transitive dependency", importPath: "github.com/spf13/pflag"},
		{name: "FindOnly", importPath: "golang.org/x/tools/go/buildutil", mode: build.FindOnly},
		{name: "with srcDir", importPath: "github.com/google/go-cmp/cmp", srcDir: wd},
		{name: "missing package in main module", importPath: "github.com/gopherjs/gopherjs/does/not/exist"},
		{name: "missing module", importPath: "example.com/does/not/exist"},
	}

	dc := newPkgCache()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if !resolvesWithGoList(bctx, test.importPath, test.srcDir, test.mode) {
				t.Fatalf("resolvesWithGoList(%q) = false, want true", test.importPath)
			}
			want, wantErr := bctx.Import(test.importPath, test.srcDir, test.mode)
			got, gotErr := dc.importPackage(bctx, test.importPath, test.srcDir, test.mode)

			if errString(gotErr) != errString(wantErr) {
				t.Errorf("importPackage(%q) returned error %q, want %q", test.importPath, errString(gotErr), errString(wantErr))
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("importPackage(%q) returned diff (-want,+got):\n%s", test.importPath, diff)
			}
		})
	}
}

const (
	cachedNonStdPkg = "github.com/gopherjs/gopherjs/js"
	missingNoDotPkg = "does/not/exist"
)

func TestPkgCacheSharedWithIsStd(t *testing.T) {
	t.Run("isStd then import", func(t *testing.T) {
		sc := goListCacheCtx(t)
		runs := countGoRuns(sc)
		if sc.isStd(cachedNonStdPkg, "") {
			t.Errorf("isStd(%q) = true, want false", cachedNonStdPkg)
		}
		assertImportMatches(t, sc, cachedNonStdPkg)
		if *runs != 1 {
			t.Errorf("go list ran %d times, want 1", *runs)
		}
	})

	t.Run("import then isStd", func(t *testing.T) {
		sc := goListCacheCtx(t)
		runs := countGoRuns(sc)
		assertImportMatches(t, sc, "github.com/spf13/cobra")
		assertImportMatches(t, sc, cachedNonStdPkg)
		if !sc.isStd("fmt", "") {
			t.Errorf("isStd(%q) = false, want true", "fmt")
		}
		if sc.isStd(cachedNonStdPkg, "") {
			t.Errorf("isStd(%q) = true, want false", cachedNonStdPkg)
		}
		if *runs != 2 {
			t.Errorf("go list ran %d times, want 2", *runs)
		}
	})

	t.Run("isStd without go list then import", func(t *testing.T) {
		sc := goListCacheCtx(t)
		runs := countGoRuns(sc)
		t.Run("cache disabled", func(t *testing.T) {
			t.Setenv("GOPHERJS_NO_PKGCACHE", "1")
			if sc.isStd(cachedNonStdPkg, "") {
				t.Errorf("isStd(%q) = true, want false", cachedNonStdPkg)
			}
		})
		assertImportMatches(t, sc, cachedNonStdPkg)
		if *runs != 1 {
			t.Errorf("go list ran %d times, want 1: a note from isStd must not count as a finished lookup", *runs)
		}
	})

	t.Run("missing package", func(t *testing.T) {
		sc := goListCacheCtx(t)
		runs := countGoRuns(sc)
		if sc.isStd(missingNoDotPkg, "") {
			t.Errorf("isStd(%q) = true, want false", missingNoDotPkg)
		}
		assertImportMatches(t, sc, missingNoDotPkg)
		if sc.isStd(missingNoDotPkg, "") {
			t.Errorf("second isStd(%q) = true, want false", missingNoDotPkg)
		}
		if *runs != 1 {
			t.Errorf("go list ran %d times, want 1", *runs)
		}
	})
}

func TestPkgCacheReusesListing(t *testing.T) {
	sc := goListCacheCtx(t)
	runs := countGoRuns(sc)

	assertImportMatches(t, sc, "github.com/spf13/cobra")
	assertImportMatches(t, sc, "github.com/spf13/pflag")
	if *runs != 1 {
		t.Errorf("go list ran %d times after importing a dependency of a listed package, want 1", *runs)
	}

	assertImportMatches(t, sc, missingNoDotPkg)
	assertImportMatches(t, sc, missingNoDotPkg)
	if *runs != 2 {
		t.Errorf("go list ran %d times after importing a missing package twice, want 2", *runs)
	}
}

func TestPkgCacheGoListFails(t *testing.T) {
	sc := goListCacheCtx(t)
	sc.pkgs.runGo = func(build.Context, string, ...string) (string, error) {
		return "", errors.New("go list failed")
	}
	runs := countGoRuns(sc)
	assertImportMatches(t, sc, "github.com/spf13/cobra")
	if *runs != 1 {
		t.Errorf("go list ran %d times, want 1", *runs)
	}
}

// countGoRuns makes sc's cache count the go commands it runs.
func countGoRuns(sc *simpleCtx) *int {
	runs := new(int)
	runGo := sc.pkgs.runGo
	sc.pkgs.runGo = func(bctx build.Context, subcommand string, args ...string) (string, error) {
		*runs++
		return runGo(bctx, subcommand, args...)
	}
	return runs
}

// goListCacheCtx returns a context whose cache resolves packages with go list,
// regardless of environment variables that would disable it.
func goListCacheCtx(t *testing.T) *simpleCtx {
	t.Helper()
	t.Setenv("GOPHERJS_NO_PKGCACHE", "")
	t.Setenv("GO111MODULE", "")
	return goCtx(DefaultEnv())
}

func assertImportMatches(t *testing.T, sc *simpleCtx, importPath string) {
	t.Helper()
	want, wantErr := sc.bctx.Import(importPath, "", 0)
	got, gotErr := sc.pkgs.importPackage(sc.bctx, importPath, "", 0)
	if errString(gotErr) != errString(wantErr) {
		t.Errorf("importPackage(%q) returned error %q, want %q", importPath, errString(gotErr), errString(wantErr))
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("importPackage(%q) returned diff (-want,+got):\n%s", importPath, diff)
	}
}

func TestResolvesWithGoList(t *testing.T) {
	bctx := goListCacheCtx(t).bctx
	const modulePkg = "github.com/spf13/cobra"

	withCallback := bctx
	withCallback.JoinPath = filepath.Join
	oldReleaseTags := bctx
	oldReleaseTags.ReleaseTags = bctx.ReleaseTags[:len(bctx.ReleaseTags)-1]
	withDir := bctx
	withDir.Dir = os.TempDir()

	tests := []struct {
		name       string
		bctx       build.Context
		importPath string
		srcDir     string
		mode       build.ImportMode
		env        map[string]string
		want       bool
	}{
		{name: "module package", bctx: bctx, importPath: modulePkg, want: true},
		{name: "standard library", bctx: bctx, importPath: "fmt"},
		{name: "local import", bctx: bctx, importPath: "./foo", srcDir: os.TempDir()},
		{name: "absolute import", bctx: bctx, importPath: "/foo"},
		{name: "IgnoreVendor", bctx: bctx, importPath: modulePkg, mode: build.IgnoreVendor},
		{name: "AllowBinary", bctx: bctx, importPath: modulePkg, mode: build.AllowBinary},
		{name: "file system callback", bctx: withCallback, importPath: modulePkg},
		{name: "non-default release tags", bctx: oldReleaseTags, importPath: modulePkg},
		{name: "srcDir in GOROOT", bctx: bctx, importPath: modulePkg, srcDir: filepath.Join(bctx.GOROOT, "src", "net")},
		{name: "relative srcDir with Dir set", bctx: withDir, importPath: modulePkg, srcDir: "foo"},
		{name: "GO111MODULE=off", bctx: bctx, importPath: modulePkg, env: map[string]string{"GO111MODULE": "off"}},
		{name: "GO111MODULE=auto", bctx: bctx, importPath: modulePkg, env: map[string]string{"GO111MODULE": "auto"}},
		{name: "GOPHERJS_NO_PKGCACHE", bctx: bctx, importPath: modulePkg, env: map[string]string{"GOPHERJS_NO_PKGCACHE": "1"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for k, v := range test.env {
				t.Setenv(k, v)
			}
			if got := resolvesWithGoList(test.bctx, test.importPath, test.srcDir, test.mode); got != test.want {
				t.Errorf("resolvesWithGoList(%q, %q) = %v, want %v", test.importPath, test.srcDir, got, test.want)
			}
		})
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
