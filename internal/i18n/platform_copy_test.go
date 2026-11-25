package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestOwnedDiagnosticBindings(t *testing.T) {
	t.Parallel()
	seen := make(map[string]bool)
	verbs := regexp.MustCompile(`%[-+#0 .0-9\[\]]*[a-zA-Z%]`)
	paths := []string{"../../cmd/beacon/local_https.go", "../../cmd/beacon/main.go", "../sites/server/server.go", "../sites/server/events.go", "../sites/server/php_page.go"}
	for _, directory := range []string{"../platform/access", "../platform/autostart", "../platform/launch", "../platform/updatecheck", "../platform/systemmemory", "../platform/firstrun", "../sites/watcher", "../sites/ports", "../platform/tlsca", "../links/discovery", "../sites/runtimes", "../sites/php", "../platform/config", "../platform/state", "../identity", "../sites/scanner", "../sites/app", "../app", "../ui", "../ui/dashboard", "../ui/preferences", "../sites/supervisor", "../sites/indexer", "../links", "../events", "../bundle", "../sites/sqlitebrowser", "../sites/static"} {
		entries, err := os.ReadDir(directory)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
				paths = append(paths, filepath.Join(directory, entry.Name()))
			}
		}
	}
	for _, path := range paths {
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if literal, ok := node.(*ast.BasicLit); ok && literal.Kind == token.STRING {
				key, err := strconv.Unquote(literal.Value)
				if err == nil && (strings.HasPrefix(key, "access.") || strings.HasPrefix(key, "platform.") || strings.HasPrefix(key, "discovery.") || strings.HasPrefix(key, "runtime.") || strings.HasPrefix(key, "inspection.") || strings.HasPrefix(key, "service.") || strings.HasPrefix(key, "transport.") || strings.HasPrefix(key, "message.") || strings.HasPrefix(key, "bundle.") || strings.HasPrefix(key, "storage.") || strings.HasPrefix(key, "static.")) {
					seen[key] = true
					for _, language := range []string{"en", "bn"} {
						if _, exists := Table(language)[key]; !exists {
							t.Errorf("%s: missing %s key %q", set.Position(literal.Pos()), language, key)
						}
					}
				}
			}
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			function, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			owner, ok := function.X.(*ast.Ident)
			if !ok {
				return true
			}
			if (owner.Name == "fmt" && function.Sel.Name == "Errorf") || (owner.Name == "errors" && function.Sel.Name == "New") {
				t.Errorf("%s: owned diagnostic bypasses the catalog", set.Position(call.Pos()))
			}
			if owner.Name == "i18n" && function.Sel.Name == "Errorf" {
				literal, ok := call.Args[0].(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return true
				}
				key, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatal(err)
				}
				if call.Ellipsis == token.NoPos && len(verbs.FindAllString(Text("en", key), -1)) != len(call.Args)-1 {
					t.Errorf("%s: %s printf argument count differs", set.Position(call.Pos()), key)
				}
			}
			return true
		})
	}
	for key := range Table("en") {
		if (strings.HasPrefix(key, "access.") || strings.HasPrefix(key, "platform.") || strings.HasPrefix(key, "discovery.") || strings.HasPrefix(key, "runtime.") || strings.HasPrefix(key, "inspection.") || strings.HasPrefix(key, "service.") || strings.HasPrefix(key, "transport.") || strings.HasPrefix(key, "message.") || strings.HasPrefix(key, "bundle.") || strings.HasPrefix(key, "storage.") || strings.HasPrefix(key, "static.")) && !seen[key] {
			t.Errorf("diagnostic key has no source binding: %s", key)
		}
	}
}
