// Command hanariu-css collects the style.css files of the hanariu components an
// application uses, including the components those components use.
//
// Run it from the application's module (after `templ generate`, because the
// imports are read from the generated *_templ.go files):
//
//	go run github.com/hanariu/hanariu/cmd/hanariu-css                       # list the files
//	go run github.com/hanariu/hanariu/cmd/hanariu-css -o web/hanariu.css    # @import entry for esbuild/Vite
//	go run github.com/hanariu/hanariu/cmd/hanariu-css -bundle -o web/hanariu.css  # one plain CSS file
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hanariu/hanariu/internal/cssdeps"
)

func main() {
	var (
		module    = flag.String("module", cssdeps.DefaultModule, "module path of the component library")
		moduleDir = flag.String("module-dir", "", "library source directory (default: resolved with `go list -m`, honouring replace and go.work)")
		out       = flag.String("o", "", "write an entry stylesheet to this file instead of listing paths on stdout")
		bundle    = flag.Bool("bundle", false, "with -o: inline the stylesheets instead of writing @import lines")
		absolute  = flag.Bool("abs", false, "with -o: write absolute @import paths instead of paths relative to the output file")
		verbose   = flag.Bool("v", false, "print the library packages that were reached, to stderr")
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: hanariu-css [flags] [app dir ...]\n\n")
		fmt.Fprintf(flag.CommandLine.Output(), "Scans the Go files of the app dirs (default \".\") and follows their imports\n")
		fmt.Fprintf(flag.CommandLine.Output(), "through the component library to find every style.css they need.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	dirs := flag.Args()
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	if *bundle && *out == "" {
		fail("-bundle needs -o")
	}

	dir := *moduleDir
	if dir == "" {
		var err error
		if dir, err = cssdeps.ModuleDir(dirs[0], *module); err != nil {
			fail(err.Error())
		}
	}

	s := cssdeps.New(*module, dir)
	s.Warn = func(msg string) { fmt.Fprintln(os.Stderr, "hanariu-css: warning:", msg) }
	for _, d := range dirs {
		if err := s.ScanApp(d); err != nil {
			fail(err.Error())
		}
	}
	if *verbose {
		for _, p := range s.Packages() {
			fmt.Fprintln(os.Stderr, p)
		}
	}

	styles := s.Styles()
	if len(styles) == 0 {
		fmt.Fprintf(os.Stderr, "hanariu-css: warning: no %s components with a %s are imported (did you run `templ generate`?)\n", *module, cssdeps.StyleFile)
	}

	if *out == "" {
		fmt.Print(strings.Join(styles, "\n"))
		if len(styles) > 0 {
			fmt.Println()
		}
		return
	}

	var content string
	var err error
	if *bundle {
		content, err = cssdeps.Bundle(styles, dir)
	} else {
		base := ""
		if !*absolute {
			if base, err = filepath.Abs(filepath.Dir(*out)); err != nil {
				fail(err.Error())
			}
		}
		content, err = cssdeps.ImportEntry(styles, base)
	}
	if err != nil {
		fail(err.Error())
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		fail(err.Error())
	}
	if err := os.WriteFile(*out, []byte(content), 0o644); err != nil {
		fail(err.Error())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "hanariu-css:", msg)
	os.Exit(1)
}
