// Package cssdeps finds the style.css files an application needs from the
// hanariu component library.
//
// It parses the application's Go files (including templ-generated *_templ.go),
// collects the imports that point into the library, and then follows the
// imports of every library package it reaches (organism -> molecule -> atom ->
// proton). Each library package is parsed once.
//
// Only the files directly inside a package directory are parsed: a package
// does not depend on its subdirectories.
package cssdeps

import (
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// DefaultModule is the import path of the hanariu component library.
const DefaultModule = "github.com/hanariu/hanariu"

// StyleFile is the stylesheet name every component folder may contain.
const StyleFile = "style.css"

// Scanner walks the import graph from an application into the library.
type Scanner struct {
	Module    string // module path of the library, e.g. DefaultModule
	ModuleDir string // directory holding the library's go.mod

	// Warn receives non-fatal problems (unparsable files, missing packages).
	// Nil discards them.
	Warn func(msg string)

	fset    *token.FileSet
	imports map[string][]string // library package -> library packages it imports
	order   []string            // library packages, dependencies first
	state   map[string]int      // 0 unvisited, 1 visiting, 2 done
}

// New returns a Scanner for module, whose source is in moduleDir.
func New(module, moduleDir string) *Scanner {
	return &Scanner{
		Module:    module,
		ModuleDir: moduleDir,
		fset:      token.NewFileSet(),
		imports:   map[string][]string{},
		state:     map[string]int{},
	}
}

// ModuleDir returns the directory of module as seen from appDir, using
// `go list -m`. It honours replace directives, go.work and the module cache,
// so the result matches the code the application actually builds against.
func ModuleDir(appDir, module string) (string, error) {
	cmd := exec.Command("go", "list", "-m", "-json", module)
	cmd.Dir = appDir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go list -m %s: %v: %s", module, err, strings.TrimSpace(stderr.String()))
	}
	var m struct {
		Dir     string
		Replace *struct{ Dir string }
	}
	if err := json.Unmarshal(out, &m); err != nil {
		return "", fmt.Errorf("go list -m %s: %v", module, err)
	}
	if m.Replace != nil && m.Replace.Dir != "" {
		m.Dir = m.Replace.Dir
	}
	if m.Dir == "" {
		return "", fmt.Errorf("module %s has no source directory (run `go mod download %s`)", module, module)
	}
	println(m.Dir)
	return m.Dir, nil
}

// ScanApp parses every non-test Go file under dir (recursively, skipping
// vendor, node_modules, testdata and hidden directories) and visits the
// library packages it imports, together with their transitive dependencies.
// It may be called several times to add more entry points.
func (s *Scanner) ScanApp(dir string) error {
	entries := map[string]bool{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if p != dir && (name == "vendor" || name == "node_modules" || name == "testdata" ||
				strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !isSourceFile(d.Name()) {
			return nil
		}
		for _, imp := range s.parseImports(p) {
			if s.inModule(imp) {
				entries[imp] = true
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, pkg := range sortedKeys(entries) {
		s.visit(pkg)
	}
	return nil
}

// Packages returns every library package reached so far, dependencies before
// the packages that import them.
func (s *Scanner) Packages() []string {
	return append([]string(nil), s.order...)
}

// Styles returns the absolute paths of the style.css files of the reached
// packages, dependencies first, so later (higher-level) components can
// override lower ones in the cascade.
func (s *Scanner) Styles() []string {
	var out []string
	for _, pkg := range s.order {
		css := filepath.Join(s.dir(pkg), StyleFile)
		if fi, err := os.Stat(css); err == nil && !fi.IsDir() {
			out = append(out, css)
		}
	}
	return out
}

// visit is a depth-first, post-order walk: a package is appended to order
// after all of its dependencies.
func (s *Scanner) visit(pkg string) {
	switch s.state[pkg] {
	case 1: // import cycle; Go forbids it, but do not loop forever on bad input
		s.warn("import cycle through %s", pkg)
		return
	case 2:
		return
	}
	s.state[pkg] = 1

	deps := map[string]bool{}
	dir := s.dir(pkg)
	files, err := os.ReadDir(dir)
	if err != nil {
		s.warn("package %s: %v", pkg, err)
	}
	for _, f := range files {
		if f.IsDir() || !isSourceFile(f.Name()) {
			continue
		}
		for _, imp := range s.parseImports(filepath.Join(dir, f.Name())) {
			if imp != pkg && s.inModule(imp) {
				deps[imp] = true
			}
		}
	}
	s.imports[pkg] = sortedKeys(deps)
	for _, dep := range s.imports[pkg] {
		s.visit(dep)
	}

	s.state[pkg] = 2
	s.order = append(s.order, pkg)
}

func (s *Scanner) parseImports(file string) []string {
	f, err := parser.ParseFile(s.fset, file, nil, parser.ImportsOnly)
	if err != nil {
		s.warn("%v", err)
		return nil
	}
	out := make([]string, 0, len(f.Imports))
	for _, imp := range f.Imports {
		if p, err := strconv.Unquote(imp.Path.Value); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func (s *Scanner) inModule(imp string) bool {
	return imp == s.Module || strings.HasPrefix(imp, s.Module+"/")
}

// dir maps a library import path to its directory on disk.
func (s *Scanner) dir(pkg string) string {
	rel := strings.TrimPrefix(strings.TrimPrefix(pkg, s.Module), "/")
	return filepath.Join(s.ModuleDir, filepath.FromSlash(rel))
}

func (s *Scanner) warn(format string, args ...any) {
	if s.Warn != nil {
		s.Warn(fmt.Sprintf(format, args...))
	}
}

func isSourceFile(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ImportEntry renders an entry stylesheet with one @import per file, for a
// bundler such as esbuild or Vite. When baseDir is not empty, paths are
// written relative to it (the directory the entry file is saved in).
func ImportEntry(styles []string, baseDir string) (string, error) {
	var b strings.Builder
	b.WriteString("/* Code generated by hanariu-css - DO NOT EDIT. */\n")
	for _, css := range styles {
		p := css
		if baseDir != "" {
			rel, err := filepath.Rel(baseDir, css)
			if err != nil {
				return "", err
			}
			p = filepath.ToSlash(rel)
			if !strings.HasPrefix(p, ".") {
				p = "./" + p
			}
		} else {
			p = filepath.ToSlash(p)
		}
		b.WriteString("@import ")
		b.WriteString(strconv.Quote(p))
		b.WriteString(";\n")
	}
	return b.String(), nil
}

// Bundle concatenates the stylesheets into one, each preceded by a comment
// naming the package it comes from (relative to moduleDir).
func Bundle(styles []string, moduleDir string) (string, error) {
	var b strings.Builder
	b.WriteString("/* Code generated by hanariu-css - DO NOT EDIT. */\n")
	for _, css := range styles {
		data, err := os.ReadFile(css)
		if err != nil {
			return "", err
		}
		name := css
		if rel, err := filepath.Rel(moduleDir, css); err == nil {
			name = path.Clean(filepath.ToSlash(rel))
		}
		b.WriteString("\n/* ")
		b.WriteString(name)
		b.WriteString(" */\n")
		b.Write(data)
		if len(data) > 0 && data[len(data)-1] != '\n' {
			b.WriteByte('\n')
		}
	}
	return b.String(), nil
}
