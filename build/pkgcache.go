package build

import (
	"go/build"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/gopherjs/gopherjs/compiler"
)

// pkgCache remembers where packages live on disk and whether they are in GOROOT.
//
// It records every package from one `go list -deps` run, so a dependency tree
// is resolved with one go command instead of the one per package that go/build
// runs in module mode. simpleCtx.isStd answers from the same entries.
//
// go/build runs `go list` in build.Context.Dir regardless of the importing
// package, so a package's location depends only on its import path for a given
// build context. A pkgCache must therefore not be shared between build contexts.
//
// A pkgCache is safe for concurrent use. A nil *pkgCache disables caching.
type pkgCache struct {
	mu      sync.Mutex
	entries map[string]*pkgLocation // nil: go list didn't locate it, or go list failed
	runGo   func(bctx build.Context, subcommand string, args ...string) (string, error)
}

type pkgLocation struct {
	goroot     bool
	fromList   bool // produced by go list; a GOROOT-only note is not a finished lookup
	importPath string
	dir, root  string
}

func newPkgCache() *pkgCache {
	return &pkgCache{entries: map[string]*pkgLocation{}, runGo: runGoTool}
}

// cachedStd reports whether importPath is known to be in GOROOT.
func (c *pkgCache) cachedStd(importPath string) (goroot, ok bool) {
	if c == nil {
		return false, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[importPath]
	if !ok {
		return false, false
	}
	if e == nil {
		return false, true
	}
	return e.goroot, true
}

// noteStd records whether importPath is in GOROOT.
// A go list result is left in place.
func (c *pkgCache) noteStd(importPath string, goroot bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[importPath]
	if ok && e != nil && e.fromList {
		return
	}
	if ok && e == nil && !goroot {
		return
	}
	c.entries[importPath] = &pkgLocation{goroot: goroot}
}

// importPackage is equivalent to bctx.Import, but resolves package directories
// from the cache when go/build would otherwise have run `go list`.
func (c *pkgCache) importPackage(bctx build.Context, importPath, srcDir string, mode build.ImportMode) (*build.Package, error) {
	if c == nil || !resolvesWithGoList(bctx, importPath, srcDir, mode) {
		return bctx.Import(importPath, srcDir, mode)
	}
	entry := c.lookup(bctx, importPath)
	if entry == nil {
		return bctx.Import(importPath, srcDir, mode)
	}

	pkg, err := bctx.ImportDir(entry.dir, mode)
	if pkg == nil {
		return pkg, err
	}
	setListedLocation(bctx, pkg, *entry)
	return pkg, err
}

// resolvesWithGoList reports whether bctx.Import would locate importPath by
// running `go list`. It mirrors the conditions in go/build's importGo, and errs
// on the side of returning false.
func resolvesWithGoList(bctx build.Context, importPath, srcDir string, mode build.ImportMode) bool {
	if os.Getenv("GOPHERJS_NO_PKGCACHE") != "" {
		return false
	}
	if mode&(build.AllowBinary|build.IgnoreVendor) != 0 {
		return false
	}
	if bctx.JoinPath != nil || bctx.SplitPathList != nil || bctx.IsAbsPath != nil || bctx.IsDir != nil ||
		bctx.HasSubdir != nil || bctx.ReadDir != nil || bctx.OpenFile != nil {
		return false
	}
	// versionhack makes these the go/build defaults that importGo compares against.
	if !slices.Equal(bctx.ToolTags, build.Default.ToolTags) ||
		!slices.Equal(bctx.ReleaseTags, build.Default.ReleaseTags[:compiler.GoVersion]) {
		return false
	}
	if bctx.Compiler != "gc" || bctx.GOROOT == "" {
		return false
	}
	// "auto" needs a go.mod lookup to decide; leave that to go/build.
	if gm := os.Getenv("GO111MODULE"); gm == "off" || gm == "auto" {
		return false
	}
	if importPath == "" || build.IsLocalImport(importPath) || strings.HasPrefix(importPath, "/") {
		return false
	}
	if srcDir != "" {
		if !filepath.IsAbs(srcDir) && bctx.Dir != "" {
			return false
		}
		absSrcDir, err := filepath.Abs(srcDir)
		if err != nil || isSubdir(filepath.Join(bctx.GOROOT, "src"), absSrcDir) {
			return false
		}
	}
	if fi, err := os.Stat(filepath.Join(bctx.GOROOT, "src", importPath)); err == nil && fi.IsDir() {
		return false
	}
	return true
}

// isSubdir reports whether dir is root or inside it, also comparing the paths
// with symlinks resolved, as go/build's hasSubdir does.
func isSubdir(root, dir string) bool {
	inside := func(root, dir string) bool {
		rel, err := filepath.Rel(root, dir)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	if inside(root, dir) {
		return true
	}
	realRoot, err1 := filepath.EvalSymlinks(root)
	realDir, err2 := filepath.EvalSymlinks(dir)
	if err1 != nil || err2 != nil {
		return false
	}
	return inside(realRoot, dir) || inside(root, realDir) || inside(realRoot, realDir)
}

// lookup returns the location of importPath, listing its dependency tree on
// the first miss. It returns nil for GOROOT packages, which are left to
// go/build.
func (c *pkgCache) lookup(bctx build.Context, importPath string) *pkgLocation {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[importPath]
	if !ok || (e != nil && !e.fromList) {
		c.entries[importPath] = nil
		if err := c.listDeps(bctx, importPath); err != nil {
			return nil
		}
		e = c.entries[importPath]
	}
	if e == nil || e.goroot {
		return nil
	}
	return e
}

// listDeps runs `go list -deps` the same way go/build's importGo runs
// `go list`, and records every package that has a directory.
func (c *pkgCache) listDeps(bctx build.Context, importPath string) error {
	args := append(goListFlags(bctx),
		"-deps",
		"-f={{if .Dir}}{{.ImportPath}}\t{{.Dir}}\t{{.Root}}\t{{.Goroot}}{{end}}",
		"--", importPath)
	out, err := c.runGo(bctx, "list", args...)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			continue
		}
		if e := c.entries[f[0]]; e == nil || !e.fromList {
			c.entries[f[0]] = &pkgLocation{
				goroot:     f[3] == "true",
				fromList:   true,
				importPath: f[0],
				dir:        f[1],
				root:       f[2],
			}
		}
	}
	return nil
}

// setListedLocation sets the fields that bctx.Import derives from the `go list`
// result, replacing the ones ImportDir derived from the directory alone.
func setListedLocation(bctx build.Context, pkg *build.Package, e pkgLocation) {
	pkg.ImportPath = e.importPath
	pkg.Root = e.root
	pkg.Goroot = false
	pkg.ConflictDir = ""
	if e.root == "" {
		pkg.SrcRoot, pkg.PkgRoot, pkg.BinDir, pkg.PkgTargetRoot, pkg.PkgObj = "", "", "", "", ""
		return
	}
	suffix := ""
	if bctx.InstallSuffix != "" {
		suffix = "_" + bctx.InstallSuffix
	}
	pkgTargetRoot := "pkg/" + bctx.GOOS + "_" + bctx.GOARCH + suffix
	pkg.SrcRoot = filepath.Join(e.root, "src")
	pkg.PkgRoot = filepath.Join(e.root, "pkg")
	pkg.BinDir = filepath.Join(e.root, "bin")
	pkg.PkgTargetRoot = filepath.Join(e.root, pkgTargetRoot)
	pkg.PkgObj = filepath.Join(e.root, pkgTargetRoot+"/"+e.importPath+".a")
}
