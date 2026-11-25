package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestShippedProductCopyUsesBeaconIdentifiers(t *testing.T) {
	t.Parallel()
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel("..", path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "node_modules" || entry.Name() == ".tools" || entry.Name() == "testdata" || relative == "docs/history" || relative == "bin" || relative == "dist" {
				return fs.SkipDir
			}
			return nil
		}
		// The build ledger and test inputs are not shipped application copy.
		if relative == "STATE.md" || strings.HasSuffix(relative, "_test.go") || strings.HasSuffix(relative, ".spec.js") || strings.HasSuffix(relative, ".test.js") || strings.HasSuffix(relative, ".browser.cjs") {
			return nil
		}
		if strings.Contains(strings.ToLower(relative), "dropserve") {
			t.Errorf("shipped product path retains the earlier name: %s", relative)
		}
		data, err := os.ReadFile(path) // #nosec G304,G122 -- read-only repository copy audit; fixtures, build outputs and history excluded above.
		if err != nil {
			return err
		}
		if filepath.Ext(relative) != ".go" {
			if strings.Contains(strings.ToLower(string(data)), "dropserve") {
				t.Errorf("shipped copy retains the earlier name: %s", relative)
			}
			return nil
		}
		positions := token.NewFileSet()
		file, err := parser.ParseFile(positions, path, data, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Error(err)
				return false
			}
			if !strings.Contains(strings.ToLower(value), "dropserve") {
				return true
			}
			// U1 explicitly requires read-only compatibility with this input
			// filename. Runtime diagnostic tests ensure it is not product copy.
			if relative == "internal/sites/app/manifest.go" && value == "dropserve.json" {
				return true
			}
			t.Errorf("shipped string retains the earlier name at %s", positions.Position(literal.Pos()))
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
