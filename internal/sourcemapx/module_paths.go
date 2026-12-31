package sourcemapx

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

type moduleInfo struct {
	root string
	name string
}

type fallbackPathMapper struct {
	cache          map[string]string
	dirs           map[string]moduleInfo
	loadPackages   func() map[string]string
	packages       map[string]string
	packagesLoaded bool
}

// SetPackagePaths sets a lazy provider of package import paths keyed by source
// directory. These paths identify source files outside GOPATH and GOROOT.
func (f *Filter) SetPackagePaths(load func() map[string]string) {
	f.fallback = &fallbackPathMapper{loadPackages: load}
}

func (f *Filter) modulePath(file string) string {
	if file == "" {
		return filepath.Base(file)
	}
	if f.fallback == nil {
		f.fallback = &fallbackPathMapper{}
	}
	m := f.fallback
	if cached, ok := m.cache[file]; ok {
		return cached
	}
	if m.cache == nil {
		m.cache = make(map[string]string)
		m.dirs = make(map[string]moduleInfo)
	}
	result := m.normalize(file)
	m.cache[file] = result
	return result
}

func (m *fallbackPathMapper) normalize(file string) string {
	dir := filepath.Dir(file)
	if !m.packagesLoaded {
		m.packagesLoaded = true
		if m.loadPackages != nil {
			m.packages = m.loadPackages()
		}
	}
	if importPath, ok := m.packages[dir]; ok {
		// Files built directly by name are assigned the import path "main".
		if importPath != "" && importPath != "main" && !path.IsAbs(importPath) &&
			importPath != "." && !strings.HasPrefix(importPath, "./") &&
			!strings.HasPrefix(importPath, "../") {
			return path.Join(importPath, filepath.ToSlash(filepath.Base(file)))
		}
	}

	if filepath.IsAbs(file) {
		if mod := m.findModule(dir); mod.root != "" && mod.name != "" {
			if rel, err := filepath.Rel(mod.root, file); err == nil {
				return path.Join(mod.name, filepath.ToSlash(rel))
			}
		}
	} else {
		// Binaries built with -trimpath can contain module-relative paths.
		clean := path.Clean(filepath.ToSlash(file))
		if clean != ".." && !strings.HasPrefix(clean, "../") && strings.Contains(clean, "/") {
			return clean
		}
	}
	return filepath.ToSlash(filepath.Base(file))
}

func (m *fallbackPathMapper) findModule(dir string) moduleInfo {
	if mod, ok := m.dirs[dir]; ok {
		return mod
	}
	var mod moduleInfo
	goMod := filepath.Join(dir, "go.mod")
	if data, err := os.ReadFile(goMod); err == nil {
		mod = moduleInfo{root: dir, name: modfile.ModulePath(data)}
	} else {
		parent := filepath.Dir(dir)
		if parent != dir {
			mod = m.findModule(parent)
		}
	}
	m.dirs[dir] = mod
	return mod
}
