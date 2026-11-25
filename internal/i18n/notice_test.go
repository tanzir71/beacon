package i18n

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestWarningProducerBindingsResolveInBothLanguages(t *testing.T) {
	t.Parallel()
	seen := make(map[string]bool)
	for _, name := range []string{"internal/platform/autostart/autostart_linux.go", "internal/platform/autostart/autostart_darwin.go", "internal/platform/autostart/autostart_windows.go", "internal/sites/scanner/scanner.go", "internal/sites/app/detect.go", "internal/sites/indexer/indexer.go", "internal/sites/server/server.go", "internal/sites/ports/ports.go", "cmd/beacon/main.go", "internal/links/discovery/tailscale.go", "internal/links/discovery/tailscale_probe.go", "internal/links/discovery/sharing.go"} {
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, filepath.Join("../..", name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			keyIndex, prefix := 0, ""
			switch function := call.Fun.(type) {
			case *ast.SelectorExpr:
				if function.Sel.Name == "warn" {
					keyIndex = 2
				} else if function.Sel.Name != "NewNotice" && function.Sel.Name != "WithNotice" {
					return true
				}
			case *ast.Ident:
				if function.Name != "manifestWarning" {
					return true
				}
				keyIndex, prefix = 1, "notice."
			default:
				return true
			}
			if len(call.Args) <= keyIndex {
				return true
			}
			literal, ok := call.Args[keyIndex].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			key, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Error(err)
				return true
			}
			key = prefix + key
			seen[key] = true
			descriptor := Copy{Key: key, Arguments: make([]string, len(call.Args)-keyIndex-1)}
			for _, language := range []string{"en", "bn"} {
				if got := descriptor.Text(language, "UNRESOLVED"); got == "UNRESOLVED" {
					t.Errorf("%s: %s key/arguments do not resolve for %s", set.Position(call.Pos()), key, language)
				}
			}
			return true
		})
	}
	for key := range TableFor("en", "notice") {
		if !seen["notice."+key] {
			t.Errorf("warning catalog key has no producer binding: %s", key)
		}
	}
	for key := range TableFor("en", "inspection") {
		if strings.HasPrefix(key, "detect") && !seen["inspection."+key] {
			t.Errorf("detection catalog key has no producer binding: %s", key)
		}
	}
}

func TestNoticeRoundTripPreservesDataAndFallback(t *testing.T) {
	t.Parallel()
	arguments := []string{`<img onerror=bad> %v {1} বাংলা`}
	notice := NewNotice("notice.rootMissing", arguments...)
	arguments[0] = "changed"
	encoded, err := json.Marshal(notice)
	if err != nil {
		t.Fatal(err)
	}
	var restored Notice
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"bn-Latn", "en", "bn-Latn"} {
		got := restored.Localize(language)
		if !strings.Contains(got, `<img onerror=bad> %v {1} বাংলা`) || strings.Contains(got, "changed") {
			t.Fatalf("changed or reprocessed data: %q", got)
		}
		if language == "en" && got != notice.Message {
			t.Fatalf("English fallback changed: %q", got)
		}
		if language != "en" && !strings.Contains(got, "Apps folder toiri korun") {
			t.Fatalf("language lost in storage: %q", got)
		}
	}
	if !reflect.DeepEqual(notice, restored) {
		t.Fatal("rendering mutated the stored notice")
	}
	cloned := CloneNotices([]Notice{notice})
	cloned[0].Copy.Arguments[0] = "changed"
	if !reflect.DeepEqual(notice, restored) {
		t.Fatal("clone shares its arguments")
	}
}

func TestNoticeUnknownOrIncompleteCopyKeepsLegacyMessage(t *testing.T) {
	t.Parallel()
	for _, descriptor := range []Copy{
		{}, {Key: "notice.future"}, {Key: "setup.heading"},
		{Key: "notice.rootMissing"}, {Key: "notice.rootMissing", Arguments: []string{"one", "extra"}},
		{Key: "inspection.detectNodeFile"}, {Key: "inspection.detectNodeFile", Arguments: []string{"one", "extra"}},
		{Key: "inspection.errorParse", Arguments: []string{"one", "two"}}, {Key: "service.pageStartingTitle", Arguments: []string{"one"}},
	} {
		if got := (Notice{Message: "original %v {0} বাংলা", Copy: descriptor}).Localize("bn"); got != "original %v {0} বাংলা" {
			t.Fatalf("%#v: %q", descriptor, got)
		}
	}
}
