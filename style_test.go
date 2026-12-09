package tide

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// tide has no look of its own: no string in its packages holds a color, an
// attribute, a box glyph or a spinner frame. The program gives them. A reset
// (\x1b[0m) is not a style. Tests and the programs in cmd have their own.
func TestNoStyleInTide(t *testing.T) {
	sgr := regexp.MustCompile(`\x1b\[[0-9;:]*m`)
	glyph := regexp.MustCompile(`[\x{2500}-\x{257F}\x{2800}-\x{28FF}]`)
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path == "cmd" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0) // no comments
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING && lit.Kind != token.CHAR {
				return true
			}
			s := lit.Value
			if v, err := strconv.Unquote(lit.Value); err == nil {
				s = v
			}
			for _, m := range sgr.FindAllString(s, -1) {
				if m != "\x1b[0m" {
					t.Errorf("%s: the style %q", fset.Position(lit.Pos()), m)
				}
			}
			if g := glyph.FindString(s); g != "" {
				t.Errorf("%s: the glyph %q", fset.Position(lit.Pos()), g)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
