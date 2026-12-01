package build

import (
	"fmt"
	"go/build"
	"go/token"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/buildutil"

	_ "github.com/gopherjs/gopherjs/build/versionhack" // go/build release tags hack.
	"github.com/gopherjs/gopherjs/compiler"
	"github.com/gopherjs/gopherjs/compiler/gopherjspkg"
	"github.com/gopherjs/gopherjs/compiler/incjs"
	"github.com/gopherjs/gopherjs/compiler/natives"
)

// Env contains build environment configuration required to define an instance
// of XContext.
type Env struct {
	GOROOT string
	GOPATH string

	GOOS   string
	GOARCH string

	BuildTags     []string
	InstallSuffix string
}

// DefaultEnv creates a new instance of build Env according to environment
// variables.
//
// By default, GopherJS will use GOOS=js GOARCH=ecmascript to build non-standard
// library packages. If GOOS or GOARCH environment variables are set and not
// empty, user-provided values will be used instead. This is done to facilitate
// transition from the legacy GopherJS behavior, which used native GOOS, and may
// be removed in future.
func DefaultEnv() Env {
	e := Env{}
	e.GOROOT = DefaultGOROOT
	e.GOPATH = build.Default.GOPATH

	if val := os.Getenv("GOOS"); val != "" {
		e.GOOS = val
	} else {
		e.GOOS = "js"
	}

	if val := os.Getenv("GOARCH"); val != "" {
		e.GOARCH = val
	} else {
		e.GOARCH = "ecmascript"
	}
	return e
}

// XContext is an extension of go/build.Context with GopherJS-specific features.
//
// It abstracts away several different sources GopherJS can load its packages
// from, with a minimal API.
type XContext interface {
	// Import returns details about the Go package named by the importPath,
	// interpreting local import paths relative to the srcDir directory.
	Import(path string, srcDir string, mode build.ImportMode) (*PackageData, error)

	// Env returns build environment configuration this context has been set up for.
	Env() Env

	// Match explans build patterns into a set of matching import paths (see go help packages).
	Match(patterns []string) ([]string, error)
}

// simpleCtx is a wrapper around go/build.Context with support for GopherJS-specific
// features.
type simpleCtx struct {
	bctx         build.Context
	pkgs         *pkgCache
	isVirtual    bool // Imported packages don't have a physical directory on disk.
	noPostTweaks bool // Don't apply post-load tweaks to packages. For tests only.
}

// Import implements XContext.Import().
func (sc simpleCtx) Import(importPath string, srcDir string, mode build.ImportMode) (*PackageData, error) {
	bctx, mode := sc.applyPreloadTweaks(importPath, srcDir, mode)
	pkg, err := sc.pkgs.importPackage(bctx, importPath, srcDir, mode)
	if err != nil {
		return nil, err
	}
	jsFiles, err := incjs.FromDir(&sc.bctx, pkg.Dir)
	if err != nil {
		return nil, fmt.Errorf("failed to enumerate %s files in %s: %w", incjs.Ext, pkg.Dir, err)
	}
	if !path.IsAbs(pkg.Dir) {
		pkg.Dir = mustAbs(pkg.Dir)
	}
	pkg = sc.applyPostloadTweaks(pkg)

	return &PackageData{
		Package:   pkg,
		IsVirtual: sc.isVirtual,
		JSFiles:   jsFiles,
		bctx:      &sc.bctx,
	}, nil
}

// Match implements XContext.Match.
func (sc simpleCtx) Match(patterns []string) ([]string, error) {
	if sc.isVirtual {
		// We can't use go tool to enumerate packages in a virtual file system,
		// so we fall back onto a simpler implementation provided by the buildutil
		// package. It doesn't support all valid patterns, but should be good enough.
		//
		// Note: this code path will become unnecessary after
		// https://github.com/gopherjs/gopherjs/issues/1021 is implemented.
		args := []string{}
		for _, p := range patterns {
			switch p {
			case "all":
				args = append(args, "...")
			case "std", "main", "cmd":
				// These patterns are not supported by buildutil.ExpandPatterns(),
				// but they would be matched by the real context correctly, so skip them.
			default:
				args = append(args, p)
			}
		}
		matches := []string{}
		for importPath := range buildutil.ExpandPatterns(&sc.bctx, args) {
			if importPath[0] == '.' {
				p, err := sc.Import(importPath, ".", build.FindOnly)
				// Resolve relative patterns into canonical import paths.
				if err != nil {
					continue
				}
				importPath = p.ImportPath
			}
			matches = append(matches, importPath)
		}
		sort.Strings(matches)
		return matches, nil
	}

	args := append(goListFlags(sc.bctx), "-f={{.ImportPath}}", "--")
	args = append(args, patterns...)

	out, err := sc.gotool("list", args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list packages on FS: %w", err)
	}
	matches := strings.Split(strings.TrimSpace(out), "\n")
	sort.Strings(matches)
	return matches, nil
}

func (sc simpleCtx) Env() Env {
	return Env{
		GOROOT:        sc.bctx.GOROOT,
		GOPATH:        sc.bctx.GOPATH,
		GOOS:          sc.bctx.GOOS,
		GOARCH:        sc.bctx.GOARCH,
		BuildTags:     sc.bctx.BuildTags,
		InstallSuffix: sc.bctx.InstallSuffix,
	}
}

// gotool executes the go tool set up for the build context and returns standard output.
func (sc simpleCtx) gotool(subcommand string, args ...string) (string, error) {
	if sc.isVirtual {
		panic(fmt.Errorf("can't use go tool with a virtual build context"))
	}
	return runGoTool(sc.bctx, subcommand, args...)
}

// runGoTool executes the go tool set up for bctx the same way go/build does,
// and returns standard output.
func runGoTool(bctx build.Context, subcommand string, args ...string) (string, error) {
	args = append([]string{subcommand}, args...)
	cmd := exec.Command(filepath.Join(bctx.GOROOT, "bin", "go"), args...)

	if bctx.Dir != "" {
		cmd.Dir = bctx.Dir
	}

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	cgo := "0"
	if bctx.CgoEnabled {
		cgo = "1"
	}
	cmd.Env = append(cmd.Environ(),
		"GOOS="+bctx.GOOS,
		"GOARCH="+bctx.GOARCH,
		"GOROOT="+bctx.GOROOT,
		"GOPATH="+bctx.GOPATH,
		"CGO_ENABLED="+cgo,
	)

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("go tool error: %v: %w\n%s", cmd, err, stderr.String())
	}
	return stdout.String(), nil
}

// goListFlags returns the `go list` flags that match bctx's build configuration.
func goListFlags(bctx build.Context) []string {
	return []string{
		"-e",
		"-compiler=" + bctx.Compiler,
		"-tags=" + strings.Join(bctx.BuildTags, ","),
		"-installsuffix=" + bctx.InstallSuffix,
	}
}

// applyPreloadTweaks makes several package-specific adjustments to package importing.
//
// Ideally this method would not be necessary, but currently several packages
// require special handing in order to be compatible with GopherJS. This method
// returns a copy of the build context, keeping the original one intact.
func (sc simpleCtx) applyPreloadTweaks(importPath string, srcDir string, mode build.ImportMode) (build.Context, build.ImportMode) {
	bctx := sc.bctx
	if sc.isStd(importPath, srcDir) {
		// For most of the platform-dependent code in the standard library we simply
		// reuse implementations targeting WebAssembly. For the user-supplied we use
		// regular gopherjs-specific GOOS/GOARCH.
		bctx.GOOS = "js"
		bctx.GOARCH = "wasm"
	}
	if isGopherJSImportPath(importPath) {
		// These packages are already embedded via gopherjspkg.FS virtual filesystem
		// (which can be safely vendored). Don't try to use vendor directory to
		// resolve them.
		mode |= build.IgnoreVendor
	}

	return bctx, mode
}

// applyPostloadTweaks makes adjustments to the contents of the loaded package.
//
// Some of the standard library packages require additional tweaks that are not
// covered by our augmentation logic, for example excluding or including
// particular source files. This method ensures that all such tweaks are applied
// before the package is returned to the caller.
func (sc simpleCtx) applyPostloadTweaks(pkg *build.Package) *build.Package {
	if sc.isVirtual {
		// GopherJS overlay package sources don't need tweaks to their content,
		// since we already control them directly.
		return pkg
	}
	if sc.noPostTweaks {
		return pkg
	}
	switch pkg.ImportPath {
	case "runtime":
		pkg.GoFiles = []string{} // Package sources are completely replaced in natives.
	case "runtime/pprof":
		pkg.GoFiles = nil
	case "sync":
		// GopherJS completely replaces sync.Pool implementation with a simpler one,
		// since it always executes in a single-threaded environment.
		pkg.GoFiles = exclude(pkg.GoFiles, "pool.go")
	case "syscall/js":
		// Reuse upstream tests to ensure conformance, but completely replace
		// implementation.
		pkg.GoFiles = []string{}
		pkg.TestGoFiles = []string{}
	}

	pkg.Imports, pkg.ImportPos = updateImports(pkg.GoFiles, pkg.ImportPos)
	pkg.TestImports, pkg.TestImportPos = updateImports(pkg.TestGoFiles, pkg.TestImportPos)
	pkg.XTestImports, pkg.XTestImportPos = updateImports(pkg.XTestGoFiles, pkg.XTestImportPos)

	return pkg
}

// isStd returns true if the given importPath resolves into a standard library
// package. Relative paths are interpreted relative to srcDir.
func (sc simpleCtx) isStd(importPath, srcDir string) bool {
	if !isGopherJSImportPath(importPath) && isDefinitelyNotStdImportPath(importPath) {
		return false
	}

	if goroot, ok := sc.pkgs.cachedStd(importPath); ok {
		return goroot
	}
	pkg, err := sc.pkgs.importPackage(sc.bctx, importPath, srcDir, build.FindOnly)
	goroot := err == nil && pkg.Goroot
	sc.pkgs.noteStd(importPath, goroot)
	return goroot
}

// isGopherJSImportPath reports whether importPath is one of the special
// GopherJS runtime packages that may be resolved from embedded std-like sources.
func isGopherJSImportPath(importPath string) bool {
	switch importPath {
	case "github.com/gopherjs/gopherjs/js", "github.com/gopherjs/gopherjs/nosync":
		return true
	default:
		return false
	}
}

var defaultBuildTags = []string{
	"netgo",            // See https://godoc.org/net#hdr-Name_Resolution.
	"purego",           // See https://golang.org/issues/23172.
	"math_big_pure_go", // Use pure Go version of math/big.
	// We can't set compiler to gopherjs, since Go tooling doesn't support that,
	// but, we can at least always set this build tag.
	"gopherjs",
}

// embeddedCtx creates simpleCtx that imports from a virtual FS embedded into
// the GopherJS compiler.
func embeddedCtx(embedded http.FileSystem, e Env) *simpleCtx {
	fs := &vfs{embedded}
	ec := goCtx(e)
	ec.bctx.GOPATH = ""

	// Path functions must behave unix-like to work with the VFS.
	ec.bctx.JoinPath = path.Join
	ec.bctx.SplitPathList = splitPathList
	ec.bctx.IsAbsPath = path.IsAbs
	ec.bctx.HasSubdir = hasSubdir

	// Substitute real FS with the embedded one.
	ec.bctx.IsDir = fs.IsDir
	ec.bctx.ReadDir = fs.ReadDir
	ec.bctx.OpenFile = fs.OpenFile
	ec.isVirtual = true
	return ec
}

// overlayCtx creates simpleCtx that imports from the embedded standard library
// overlays.
func overlayCtx(e Env) *simpleCtx {
	return embeddedCtx(&withPrefix{fs: http.FS(natives.FS), prefix: e.GOROOT}, e)
}

// gopherjsCtx creates a simpleCtx that imports from the embedded gopherjs
// packages in case they are not present in the user's source tree.
func gopherjsCtx(e Env) *simpleCtx {
	gopherjsRoot := filepath.Join(e.GOROOT, "src", "github.com", "gopherjs", "gopherjs")
	return embeddedCtx(&withPrefix{gopherjspkg.FS, gopherjsRoot}, e)
}

// goCtx creates simpleCtx that imports from the real file system GOROOT, GOPATH
// or Go Modules.
func goCtx(e Env) *simpleCtx {
	gc := simpleCtx{
		pkgs: newPkgCache(),
		bctx: build.Context{
			GOROOT:        e.GOROOT,
			GOPATH:        e.GOPATH,
			GOOS:          e.GOOS,
			GOARCH:        e.GOARCH,
			InstallSuffix: e.InstallSuffix,
			Compiler:      "gc",
			BuildTags:     append(append([]string{}, e.BuildTags...), defaultBuildTags...),
			CgoEnabled:    false, // CGo is not supported by GopherJS.

			// go/build supports modules, but only when no FS access functions are
			// overridden and when provided ReleaseTags match those of the default
			// context (matching Go compiler's version).
			// This limitation stems from the fact that it will invoke the Go tool
			// which can only see files on the real FS and will assume release tags
			// based on the Go tool's version.
			//
			// See also comments to the versionhack package.
			ReleaseTags: build.Default.ReleaseTags[:compiler.GoVersion],
		},
	}
	return &gc
}

// A hauristic that will identify some import paths that definitely don't belong
// to the standard library, so we can skip expensive checks for them.
func isDefinitelyNotStdImportPath(importPath string) bool {
	// Relative import paths and local imports can't be standard library packages.
	if importPath == "" || build.IsLocalImport(importPath) {
		return true
	}

	// Standard library packages don't contain dots in the first path element
	firstElement := importPath
	if i := strings.Index(firstElement, "/"); i >= 0 {
		firstElement = firstElement[:i]
	}
	return strings.Contains(firstElement, ".")
}

// chainedCtx combines two build contexts. Secondary context acts as a fallback
// when a package is not found in the primary, and is ignored otherwise.
//
// This allows GopherJS to load its core "js" and "nosync" packages from the
// embedded VFS whenever user's code doesn't directly depend on them, but
// augmented stdlib does.
type chainedCtx struct {
	primary   XContext
	secondary XContext
}

// Import implements buildCtx.Import().
func (cc chainedCtx) Import(importPath string, srcDir string, mode build.ImportMode) (*PackageData, error) {
	pkg, err := cc.primary.Import(importPath, srcDir, mode)
	if err == nil {
		return pkg, nil
	}

	if IsPkgNotFound(err) {
		if pkg, err2 := cc.secondary.Import(importPath, srcDir, mode); err2 == nil {
			return pkg, nil
		}
		// if err2 != nil, return the original error that occurred in primary
		// context since the secondary is for the virtual gopherjs context,
		// meaning err2 will say that GOPATH is not set which is misleading.
	}

	return nil, err
}

func (cc chainedCtx) Env() Env { return cc.primary.Env() }

// Match implements XContext.Match().
//
// Packages from both contexts are included and returned as a deduplicated
// sorted list.
func (cc chainedCtx) Match(patterns []string) ([]string, error) {
	m1, err := cc.primary.Match(patterns)
	if err != nil {
		return nil, fmt.Errorf("failed to list packages in the primary context: %s", err)
	}
	m2, err := cc.secondary.Match(patterns)
	if err != nil {
		return nil, fmt.Errorf("failed to list packages in the secondary context: %s", err)
	}

	seen := map[string]bool{}
	matches := []string{}
	for _, m := range append(m1, m2...) {
		if seen[m] {
			continue
		}
		seen[m] = true
		matches = append(matches, m)
	}
	sort.Strings(matches)
	return matches, nil
}

// IsPkgNotFound returns true if the error was caused by package not found.
//
// Unfortunately, go/build doesn't make use of typed errors, so we have to
// rely on the error message.
func IsPkgNotFound(err error) bool {
	return err != nil &&
		(strings.Contains(err.Error(), "cannot find package") || // Modules off.
			strings.Contains(err.Error(), "is not in GOROOT")) // Modules on.
}

// updateImports package's list of import paths to only those present in sources
// after post-load tweaks.
func updateImports(sources []string, importPos map[string][]token.Position) (newImports []string, newImportPos map[string][]token.Position) {
	if importPos == nil {
		// Short-circuit for tests when no imports are loaded.
		return nil, nil
	}
	sourceSet := map[string]bool{}
	for _, source := range sources {
		sourceSet[source] = true
	}

	newImportPos = map[string][]token.Position{}
	for importPath, positions := range importPos {
		for _, pos := range positions {
			if sourceSet[filepath.Base(pos.Filename)] {
				newImportPos[importPath] = append(newImportPos[importPath], pos)
			}
		}
	}

	for importPath := range newImportPos {
		newImports = append(newImports, importPath)
	}
	sort.Strings(newImports)
	return newImports, newImportPos
}
