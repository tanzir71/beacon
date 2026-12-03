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
		// Mandatory read-only compatibility inputs are not product copy. Scope
		// these exceptions to exact private constant declarations, rather than
		// accepting the same literal anywhere in a file. In particular, the
		// earlier filename exception is now stricter than before. Import smoke
		// checks prove that labels and newly owned config keep Beacon identifiers.
		name, input := "", ""
		switch relative {
		case "internal/sites/app/manifest.go":
			name, input = "legacyManifestName", "dropserve.json"
		case "internal/platform/firstrun/previous.go":
			name, input = "previousProductDirectory", "Dropserve"
		}
		readOnlyInputs := make(map[*ast.BasicLit]bool)
		for _, declaration := range file.Decls {
			group, ok := declaration.(*ast.GenDecl)
			if !ok || group.Tok != token.CONST || name == "" {
				continue
			}
			for _, spec := range group.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok || len(value.Names) != 1 || value.Names[0].Name != name || len(value.Values) != 1 {
					continue
				}
				literal, ok := value.Values[0].(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue
				}
				decoded, err := strconv.Unquote(literal.Value)
				if err == nil && decoded == input {
					readOnlyInputs[literal] = true
				}
			}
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
			if readOnlyInputs[literal] {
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
