package debugbar

import (
	"os"
	"path/filepath"
	"testing"
)

func TestASourceFileThatIsMissingGivesTheNeutralName(t *testing.T) {
	if got := viewNameAt(filepath.Join(t.TempDir(), "missing.go"), 3); got != unnamedRender {
		t.Fatalf("got %q, want %q", got, unnamedRender)
	}
}

func TestASourceFileThatDoesNotParseGivesTheNeutralName(t *testing.T) {
	file := filepath.Join(t.TempDir(), "broken.go")
	if err := os.WriteFile(file, []byte("package x\nfunc ("), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := viewNameAt(file, 2); got != unnamedRender {
		t.Fatalf("got %q, want %q", got, unnamedRender)
	}
}

func TestTwoRenderCallsOnOneLineGiveTheNeutralName(t *testing.T) {
	file := filepath.Join(t.TempDir(), "two.go")
	source := "package x\n\nfunc f(v v) { v.Render(r, \"a\", nil); v.Render(r, \"b\", nil) }\n"
	if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := viewNameAt(file, 3); got != unnamedRender {
		t.Fatalf("got %q, want %q", got, unnamedRender)
	}
}

func BenchmarkWalkingTheStackWithoutAViewRender(b *testing.B) {
	for b.Loop() {
		callerOfViewRender()
	}
}

func BenchmarkParsingASourceFileForAViewName(b *testing.B) {
	for b.Loop() {
		viewNameAt("views_test.go", 45)
	}
}
