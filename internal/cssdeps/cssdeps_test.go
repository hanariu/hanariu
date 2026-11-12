package cssdeps

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// repoRoot is the library checkout this test runs in.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeApp(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func rel(t *testing.T, root string, paths []string) []string {
	t.Helper()
	out := make([]string, len(paths))
	for i, p := range paths {
		r, err := filepath.Rel(root, p)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = filepath.ToSlash(r)
	}
	return out
}

func TestTransitiveStylesDependenciesFirst(t *testing.T) {
	root := repoRoot(t)
	app := writeApp(t, `package main

import (
	"fmt"

	"github.com/hanariu/hanariu/pkg/hanariu/molecules/alert"
)

func main() { fmt.Println(alert.Alert) }
`)
	s := New(DefaultModule, root)
	if err := s.ScanApp(app); err != nil {
		t.Fatal(err)
	}
	got := rel(t, root, s.Styles())

	// alert -> atoms/buttonlink -> protons/iconbutton, and alert -> protons/icon
	want := []string{
		"pkg/hanariu/atoms/buttonlink/style.css",
		"pkg/hanariu/molecules/alert/style.css",
		"pkg/hanariu/protons/icon/style.css",
		"pkg/hanariu/protons/iconbutton/style.css",
	}
	sorted := slices.Sorted(slices.Values(got))
	if !slices.Equal(sorted, want) {
		t.Fatalf("styles:\n got %v\nwant %v", got, want)
	}

	pos := func(p string) int { return slices.Index(got, p) }
	if !(pos("pkg/hanariu/protons/iconbutton/style.css") < pos("pkg/hanariu/atoms/buttonlink/style.css") &&
		pos("pkg/hanariu/atoms/buttonlink/style.css") < pos("pkg/hanariu/molecules/alert/style.css") &&
		pos("pkg/hanariu/protons/icon/style.css") < pos("pkg/hanariu/molecules/alert/style.css")) {
		t.Fatalf("dependencies must come before their dependents: %v", got)
	}
}

func TestAggregatePackageDoesNotPullSubpackages(t *testing.T) {
	root := repoRoot(t)
	// atoms only embeds the stylesheets; importing it must not count every
	// atom as used.
	app := writeApp(t, `package main

import "github.com/hanariu/hanariu/pkg/hanariu/atoms"

var _ = atoms.CSS
`)
	s := New(DefaultModule, root)
	if err := s.ScanApp(app); err != nil {
		t.Fatal(err)
	}
	if got := s.Styles(); len(got) != 0 {
		t.Fatalf("expected no styles, got %v", rel(t, root, got))
	}
	if got := s.Packages(); !slices.Equal(got, []string{DefaultModule + "/pkg/hanariu/atoms"}) {
		t.Fatalf("packages: %v", got)
	}
}

func TestEachPackageListedOnce(t *testing.T) {
	root := repoRoot(t)
	// both use protons/icon
	app := writeApp(t, `package main

import (
	"github.com/hanariu/hanariu/pkg/hanariu/molecules/alert"
	"github.com/hanariu/hanariu/pkg/hanariu/molecules/modalheader"
)

var _, _ = alert.Alert, modalheader.ModalHeader
`)
	s := New(DefaultModule, root)
	if err := s.ScanApp(app); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range s.Packages() {
		if seen[p] {
			t.Fatalf("%s listed twice", p)
		}
		seen[p] = true
	}
	if !seen[DefaultModule+"/pkg/hanariu/protons/icon"] {
		t.Fatal("protons/icon not reached")
	}
}

func TestImportEntryRelative(t *testing.T) {
	base := filepath.FromSlash("/app/web")
	css := filepath.FromSlash("/lib/pkg/hanariu/atoms/button/style.css")
	got, err := ImportEntry([]string{css}, base)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `@import "../../lib/pkg/hanariu/atoms/button/style.css";`) {
		t.Fatalf("unexpected entry:\n%s", got)
	}
}

func TestModuleDirFollowsWorkspace(t *testing.T) {
	root := repoRoot(t)
	dir, err := ModuleDir(root, DefaultModule)
	if err != nil {
		t.Skip("go list unavailable:", err)
	}
	if filepath.Clean(dir) != filepath.Clean(root) {
		t.Fatalf("ModuleDir = %s, want %s", dir, root)
	}
}
