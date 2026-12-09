package code

import (
	"slices"
	"testing"
)

func TestIndentFoldsCoverBlocksAndTheirClosers(t *testing.T) {
	goSrc := []string{
		"func a() {",
		"\tif x {",
		"\t\ty()",
		"\t}",
		"",
		"\tz()",
		"}",
		"func b() {}",
	}
	if got, want := IndentFolds(goSrc, 4), []Fold{{0, 6}, {1, 3}}; !slices.Equal(got, want) {
		t.Errorf("go folds = %v, want %v", got, want)
	}
	py := []string{
		"class A:",
		"    def f(self):",
		"        return 1",
		"",
		"    def g(self):",
		"        pass",
		"x = 1",
	}
	if got, want := IndentFolds(py, 4), []Fold{{0, 5}, {1, 2}, {4, 5}}; !slices.Equal(got, want) {
		t.Errorf("python folds = %v, want %v", got, want)
	}
	if got := IndentFolds([]string{"a", "b"}, 4); len(got) != 0 {
		t.Errorf("flat text folds = %v", got)
	}
}
