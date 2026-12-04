package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	gobuild "go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/links/addressbook"
	"golang.org/x/net/html"
)

type hostSource struct {
	path string
	wire []byte
	file *ast.File
}

type hostAudit struct {
	positions  *token.FileSet
	sources    map[string]hostSource
	keys       map[string]bool
	problems   []string
	classified map[string]int
}

// I8: inspect the application import graph across release source profiles,
// including reachable replaced SDK packages and actual go:embed inputs. This is
// a source contract; blocked-path and real dial guards supply separate evidence.
func TestNoHostLiteralsOutsideSeedLists(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	a := &hostAudit{positions: token.NewFileSet(), sources: map[string]hostSource{}, keys: map[string]bool{}, classified: map[string]int{}}
	if err := a.collect(root, "cmd/beacon"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"assets/landing.js", "docs/assets/landing.js", "web/landing/landing.html", "docs/index.html", "docs/en/index.html", "docs/bn/index.html", "docs/demo/index.html", "docs/demo/_beacon/sites.js"} {
		wire, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		a.sources[path] = hostSource{path: path, wire: wire}
	}
	if !bytes.Equal(a.sources["assets/landing.js"].wire, a.sources["docs/assets/landing.js"].wire) {
		t.Fatal("deployed landing lookup source differs from its canonical input")
	}
	if !bytes.Equal(a.sources["docs/demo/_beacon/sites.js"].wire, a.sources["internal/ui/dashboard/modules/sites.js"].wire) {
		t.Fatal("demo guide module is stale")
	}
	for _, name := range []string{"internal/i18n/en.json", "internal/i18n/bn.json"} {
		var table map[string]string
		if err := json.Unmarshal(a.sources[name].wire, &table); err != nil {
			t.Fatal(err)
		}
		for key := range table {
			a.keys[key] = true
		}
	}
	paths := make([]string, 0, len(a.sources))
	for path := range a.sources {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		source := a.sources[path]
		if source.file != nil {
			a.checkGo(source)
		} else if err := a.checkAsset(source); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.problems) > 0 {
		for _, problem := range a.problems[:min(len(a.problems), 45)] {
			t.Error(problem)
		}
		if len(a.problems) > 45 {
			t.Errorf("%d further unclassified uses", len(a.problems)-45)
		}
	}
	if len(a.sources) < 100 {
		t.Fatal("application/embedded inventory unexpectedly small", len(a.sources))
	}
	t.Logf("inspected %d shipped/source inputs; non-WAN classifications: %v", len(a.sources), a.classified)
}

func (a *hostAudit) collect(root, first string) error {
	visited := map[string]bool{}
	queue := []string{first}
	for len(queue) > 0 {
		directory := queue[0]
		queue = queue[1:]
		if visited[directory] {
			continue
		}
		visited[directory] = true
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory)))
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			included := false
			for _, targetOS := range []string{"windows", "linux", "darwin"} {
				for _, arch := range []string{"amd64", "arm64"} {
					for _, tray := range []bool{false, true} {
						profile := gobuild.Default
						profile.GOOS, profile.GOARCH, profile.CgoEnabled = targetOS, arch, false
						profile.BuildTags = nil
						if tray && targetOS == "windows" {
							profile.BuildTags = []string{"tray"}
						}
						matches, err := profile.MatchFile(filepath.Join(root, filepath.FromSlash(directory)), entry.Name())
						if err != nil {
							return err
						}
						included = included || matches
					}
				}
			}
			if !included {
				continue
			}
			name := directory + "/" + entry.Name()
			wire, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
			if err != nil {
				return err
			}
			file, err := parser.ParseFile(a.positions, name, wire, parser.ParseComments)
			if err != nil {
				return err
			}
			a.sources[name] = hostSource{name, wire, file}
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				for prefix, target := range map[string]string{"github.com/tanzir71/beacon": "", "fiatjaf.com/nostr": "internal/events/upstream/nostr", "fiatjaf.com/lib": "internal/events/upstream/fiatlib"} {
					if imported == prefix || strings.HasPrefix(imported, prefix+"/") {
						queue = append(queue, strings.Trim(target+strings.TrimPrefix(imported, prefix), "/"))
					}
				}
			}
			for _, group := range file.Comments {
				for _, comment := range group.List {
					line := strings.TrimPrefix(comment.Text, "//go:embed ")
					if line == comment.Text {
						continue
					}
					for _, pattern := range strings.Fields(line) {
						includeHidden := strings.HasPrefix(strings.Trim(pattern, "\"`"), "all:")
						pattern = strings.TrimPrefix(strings.Trim(pattern, "\"`"), "all:")
						matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(directory), pattern))
						if err != nil || len(matches) == 0 {
							return fmt.Errorf("embed %s: %s (%v)", name, pattern, err)
						}
						for _, match := range matches {
							if err := filepath.WalkDir(match, func(path string, info fs.DirEntry, walkErr error) error {
								if walkErr != nil {
									return walkErr
								}
								if info.IsDir() {
									if !includeHidden && (strings.HasPrefix(info.Name(), ".") || strings.HasPrefix(info.Name(), "_")) {
										return fs.SkipDir
									}
									return nil
								}
								if info.Type()&os.ModeSymlink != 0 {
									return fmt.Errorf("embedded symlink: %s", path)
								}
								relative, err := filepath.Rel(root, path)
								if err != nil {
									return err
								}
								data, err := os.ReadFile(path)
								if err != nil {
									return err
								}
								relative = filepath.ToSlash(relative)
								a.sources[relative] = hostSource{path: relative, wire: data}
								// Check the maintained source alongside each generated shell/module.
								if directory == "internal/ui/dashboard" {
									base := filepath.Base(path)
									if strings.HasSuffix(base, ".js") || strings.HasSuffix(base, ".html") || strings.HasSuffix(base, ".css") {
										paired := directory + "/source/" + base
										data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(paired)))
										if err == nil {
											a.sources[paired] = hostSource{path: paired, wire: data}
										} else if !os.IsNotExist(err) {
											return err
										}
									}
								}
								return nil
							}); err != nil {
								return err
							}
						}
					}
				}
			}
		}
	}
	return nil
}

var uriHost = regexp.MustCompile(`(?i)\b(?:https?|wss?|tcp|udp|mysql|postgresql)://([^\s/?#"'<>\\]+)`)
var multiHost = regexp.MustCompile(`/(?:dns4|dns6|dns|ip4|ip6)/([^/\s]+)`)
var dottedIP = regexp.MustCompile(`(^|[^a-zA-Z0-9_.])((?:[0-9]{1,3}\.){3}[0-9]{1,3})([/:\s"']|$)`)
var domainName = regexp.MustCompile(`(?i)^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,62}\.?$`)

func literalHosts(value string) []string {
	var hosts []string
	if strings.HasPrefix(value, "//") && !strings.HasPrefix(value, "///") {
		hosts = append(hosts, literalHosts("https:"+value)...)
	}
	for _, match := range uriHost.FindAllStringSubmatch(value, -1) {
		host := match[1]
		if at := strings.LastIndex(host, "@"); at >= 0 {
			host = host[at+1:]
		}
		if strings.HasPrefix(host, "[") {
			if end := strings.Index(host, "]"); end >= 0 {
				host = host[1:end]
			}
		} else if colon := strings.LastIndex(host, ":"); colon >= 0 {
			host = host[:colon]
		}
		if host != "" && !dynamicHost(host) {
			hosts = append(hosts, host)
		}
	}
	for _, match := range multiHost.FindAllStringSubmatch(value, -1) {
		if !dynamicHost(match[1]) {
			hosts = append(hosts, match[1])
		}
	}
	for _, match := range dottedIP.FindAllStringSubmatch(value, -1) {
		hosts = append(hosts, match[2])
	}
	if ip, err := netip.ParseAddr(value); err == nil {
		hosts = append(hosts, ip.String())
	}
	if domainName.MatchString(value) {
		hosts = append(hosts, value)
	}
	plain := value
	if equals := strings.LastIndex(plain, "="); equals >= 0 {
		plain = plain[equals+1:]
	}
	if host, _, err := net.SplitHostPort(plain); err == nil && (domainName.MatchString(host) || literalIP(host).IsValid()) {
		hosts = append(hosts, host)
	}
	slices.Sort(hosts)
	return slices.Compact(hosts)
}

func dynamicHost(value string) bool {
	return value == "%s" || value == "%[1]s" || strings.HasPrefix(value, "${") && strings.HasSuffix(value, "}") && strings.Count(value, "${") == 1
}

func literalIP(value string) netip.Addr { address, _ := netip.ParseAddr(value); return address }

func networkArgument(file *ast.File, expression ast.Expr) bool {
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		index := -1
		switch selector.Sel.Name {
		case "Get", "Head", "Post", "PostForm":
			index = 0
		case "Dial", "DialTimeout", "ResolveTCPAddr", "ResolveUDPAddr":
			index = 1
		case "DialContext":
			index = 2
		case "JoinHostPort":
			index = 0
		case "NewRequest":
			index = 1
		case "NewRequestWithContext":
			index = 2
		case "LookupHost", "LookupIP", "LookupIPAddr", "LookupCNAME", "LookupTXT", "LookupAddr":
			index = len(call.Args) - 1
		}
		if index >= 0 && index < len(call.Args) && expression.Pos() >= call.Args[index].Pos() && expression.End() <= call.Args[index].End() {
			found = true
		}
		return !found
	})
	return found
}

func osDataRole(path, function, value string) bool {
	switch path {
	case "internal/i18n/notice.go":
		return function == "Text" && value == "inspection.detect"
	case "internal/platform/autostart/launchd.go":
		return value == "dev.beacon.agent"
	case "internal/platform/systemmemory/memory_darwin.go":
		return function == "totalBytes" && value == "hw.memsize"
	case "internal/platform/activity/native_linux.go":
		return function == "linuxBoolean" && value == "org.freedesktop.DBus.Properties" || function == "readNativeState" && slices.Contains([]string{"org.freedesktop.UPower", "org.freedesktop.login1", "org.freedesktop.login1.Manager"}, value)
	}
	return false
}

func stringValue(expression ast.Expr) (string, bool) { return constantString(expression, nil, 0) }

func constantString(expression ast.Expr, definitions map[string]ast.Expr, depth int) (string, bool) {
	if depth > 16 {
		return "", false
	}
	switch expression := expression.(type) {
	case *ast.BasicLit:
		if expression.Kind == token.STRING {
			value, err := strconv.Unquote(expression.Value)
			return value, err == nil
		}
	case *ast.BinaryExpr:
		if expression.Op == token.ADD {
			first, ok := constantString(expression.X, definitions, depth+1)
			second, other := constantString(expression.Y, definitions, depth+1)
			return first + second, ok && other
		}
	case *ast.ParenExpr:
		return constantString(expression.X, definitions, depth+1)
	case *ast.Ident:
		if expression.Obj != nil {
			if expression.Obj.Kind != ast.Con {
				return "", false
			}
			if declaration, ok := expression.Obj.Decl.(*ast.ValueSpec); ok && len(declaration.Names) == len(declaration.Values) {
				for i, name := range declaration.Names {
					if name.Name == expression.Name {
						return constantString(declaration.Values[i], definitions, depth+1)
					}
				}
			}
		}
		if value := definitions[expression.Name]; value != nil {
			return constantString(value, definitions, depth+1)
		}
	}
	return "", false
}

func functionAt(file *ast.File, position token.Pos) string {
	for _, declaration := range file.Decls {
		if function, ok := declaration.(*ast.FuncDecl); ok && position >= function.Pos() && position < function.End() {
			return function.Name.Name
		}
	}
	return ""
}

func (a *hostAudit) report(path string, line int, host, value, role string) {
	if ip, err := netip.ParseAddr(host); err == nil && (ip.IsLoopback() || ip.IsUnspecified()) {
		a.classified["local address"]++
		return
	}
	a.problems = append(a.problems, fmt.Sprintf("%s:%d: unclassified host %q (%s) in %q", path, line, host, role, value))
}

func (a *hostAudit) checkGo(source hostSource) {
	definitions := map[string]ast.Expr{}
	for _, declaration := range source.file.Decls {
		if group, ok := declaration.(*ast.GenDecl); ok && group.Tok == token.CONST {
			for _, spec := range group.Specs {
				if value, ok := spec.(*ast.ValueSpec); ok && len(value.Names) == len(value.Values) {
					for i, name := range value.Names {
						definitions[name.Name] = value.Values[i]
					}
				}
			}
		}
	}
	imports := map[*ast.BasicLit]bool{}
	for _, spec := range source.file.Imports {
		imports[spec.Path] = true
	}
	ast.Inspect(source.file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			a.checkNumericIP(source, call)
		}
		expression, ok := node.(ast.Expr)
		if !ok {
			return true
		}
		if literal, ok := node.(*ast.BasicLit); ok && imports[literal] {
			return false
		}
		value, ok := constantString(expression, definitions, 0)
		if !ok {
			return true
		}
		function := functionAt(source.file, expression.Pos())
		networkUse := networkArgument(source.file, expression)
		for _, host := range literalHosts(value) {
			role := "Go literal"
			if _, err := netip.ParsePrefix(value); err == nil && !networkUse {
				a.classified["network prefix"]++
				continue
			}
			if a.keys[value] && !networkUse {
				a.classified["catalog key"]++
				continue
			}
			if !strings.Contains(value, "://") && fileLiteral(value) && !networkUse {
				a.classified["file name"]++
				continue
			}
			if !networkUse && osDataRole(source.path, function, value) {
				a.classified["local OS/catalog identifier"]++
				continue
			}
			if !networkUse && source.path == "internal/platform/autostart/launchd.go" && function == "makeLaunchAgent" && host == "www.apple.com" && strings.Contains(value, "<!DOCTYPE plist PUBLIC") {
				a.classified["OS XML identifier"]++
				continue
			}
			if !networkUse && source.path == "internal/platform/autostart/autostart_windows.go" && function == "makeTaskXML" && value == "http://schemas.microsoft.com/windows/2004/02/mit/task" {
				a.classified["OS XML identifier"]++
				continue
			}
			if !networkUse && source.path == "internal/platform/tlsca/authority.go" && function == "issueLeaf" && value == "beacon.local" {
				a.classified["certificate SAN"]++
				continue
			}
			if source.path == "cmd/beacon/squares.go" && function == "exchangeSquare" && value == "http://beacon-peer" {
				a.classified["private stream authority"]++
				continue
			}
			if source.path == "internal/links/router/ssdp.go" && value == "239.255.255.250:1900" {
				a.classified["consented LAN SSDP"]++
				continue
			}
			a.report(source.path, a.positions.Position(expression.Pos()).Line, host, value, role)
		}
		return true
	})
}

func fileLiteral(value string) bool {
	if strings.ContainsAny(value, "/\\ \t\r\n") {
		return false
	}
	switch strings.ToLower(filepath.Ext(value)) {
	case ".json", ".toml", ".ini", ".db", ".key", ".pem", ".crt", ".exe", ".dll", ".pid", ".sock", ".html", ".htm", ".css", ".js", ".svg", ".txt", ".woff2", ".png", ".ico", ".plist", ".zip", ".gz", ".log", ".sqlite", ".sqlite3", ".age", ".service", ".bak", ".py", ".php", ".yaml", ".yml", ".lock", ".lockb", ".md", ".db-wal", ".db-shm", ".db-journal":
		return true
	}
	return false
}

func (a *hostAudit) checkAsset(source hostSource) error {
	if !utf8.Valid(source.wire) {
		switch strings.ToLower(filepath.Ext(source.path)) {
		case ".woff2", ".woff", ".ttf", ".png", ".ico", ".jpg", ".jpeg", ".gif", ".webp":
			a.classified["opaque image/font"]++
			return nil
		}
		return fmt.Errorf("uninspected embedded binary format: %s", source.path)
	}
	if strings.HasPrefix(source.path, "internal/ui/resources/fonts/OFL-") && strings.HasSuffix(source.path, ".txt") {
		// These embedded license documents are served as inert text, not executed
		// or parsed for destinations. Preserve required publisher/license URLs.
		a.classified["font license text"]++
		return nil
	}
	if strings.HasSuffix(source.path, ".json") {
		if source.path == "internal/links/defaultseeds/internet.json" {
			if _, _, err := addressbook.ReviewBundledInternetSeeds(source.wire, time.Now()); err != nil {
				return fmt.Errorf("unverified compiled internet seeds: %s (%v)", source.path, err)
			}
			a.classified["compiled SDK seed document"]++
			return nil
		}
		var value any
		if err := json.Unmarshal(source.wire, &value); err != nil {
			return err
		}
		if object, ok := value.(map[string]any); ok && object["manifest"] != nil && object["signatures"] != nil {
			review, err := addressbook.ReviewSeedBundle(source.wire, time.Now())
			if err != nil || len(review.Signers) == 0 || !allSeedProofs(review) {
				return fmt.Errorf("unverified embedded seed data: %s (%v)", source.path, err)
			}
			a.classified["SDK-signed seed data"]++
			return nil
		}
		var visit func(any)
		visit = func(value any) {
			switch value := value.(type) {
			case string:
				for _, host := range literalHosts(value) {
					if !fileLiteral(value) {
						a.report(source.path, 1, host, value, "embedded JSON value")
					}
				}
			case []any:
				for _, child := range value {
					visit(child)
				}
			case map[string]any:
				for key, child := range value {
					if strings.Contains(key, "//") {
						for _, host := range literalHosts(key) {
							a.report(source.path, 1, host, key, "embedded JSON key")
						}
					}
					visit(child)
				}
			}
		}
		visit(value)
		return nil
	}
	if strings.HasSuffix(source.path, ".html") || strings.HasSuffix(source.path, ".svg") {
		tokens := html.NewTokenizer(strings.NewReader(string(source.wire)))
		for {
			kind := tokens.Next()
			if kind == html.ErrorToken {
				return nil
			}
			if kind != html.StartTagToken && kind != html.SelfClosingTagToken && kind != html.TextToken {
				continue
			}
			token := tokens.Token()
			if kind == html.TextToken {
				for _, host := range literalHosts(token.Data) {
					a.report(source.path, 1, host, token.Data, "embedded markup text")
				}
				continue
			}
			attributes := map[string]string{}
			for _, attr := range token.Attr {
				attributes[attr.Key] = attr.Val
			}
			for _, attr := range token.Attr {
				if !strings.Contains(attr.Val, "://") && !strings.HasPrefix(attr.Val, "//") {
					continue
				} // Browser-relative attributes never name a remote authority.
				for _, host := range literalHosts(attr.Val) {
					if token.Data == "svg" && attr.Key == "xmlns" && attr.Val == "http://www.w3.org/2000/svg" {
						a.classified["SVG namespace"]++
						continue
					}
					publicLanding := source.path == "web/landing/landing.html" || strings.HasPrefix(source.path, "docs/") && !strings.HasPrefix(source.path, "docs/demo/")
					if token.Data == "link" && attr.Key == "href" && attributes["rel"] == "canonical" && publicLanding {
						a.classified["page identity metadata"]++
						continue
					}
					if publicLanding && token.Data == "div" && attributes["id"] == "downloads" && attr.Key == "data-repository" {
						a.classified["manual release-link origin"]++
						continue
					}
					if token.Data == "a" && attr.Key == "href" && (publicLanding && attributes["target"] == "" || attributes["target"] == "_blank" && slices.Contains(strings.Fields(attributes["rel"]), "noopener") && slices.Contains(strings.Fields(attributes["rel"]), "noreferrer")) {
						a.classified["manual navigation"]++
						continue
					}
					if attr.Key == "href" || attr.Key == "src" || attr.Key == "action" || strings.Contains(attr.Val, "://") {
						a.report(source.path, 1, host, attr.Val, "embedded markup attribute")
					}
				}
			}
		}
	}
	text := string(source.wire)
	manualStart, manualEnd := -1, -1
	if source.path == "internal/ui/dashboard/source/sites.js" || source.path == "internal/ui/dashboard/modules/sites.js" || source.path == "docs/demo/_beacon/sites.js" {
		manualStart, manualEnd = manualGuideRange(text)
		if regexp.MustCompile(`(?:\b(?:fetch|WebSocket|EventSource|Worker|open)\s*\(|\.(?:src|srcset|location)\s*=)\s*hostingManualGuide\s*\(`).MatchString(text) {
			manualStart, manualEnd = -1, -1
		}
	}
	lookupStart, lookupEnd := -1, -1
	if source.path == "assets/landing.js" || source.path == "docs/assets/landing.js" {
		declaration := regexp.MustCompile(`const\s+COUNTRY_LOOKUP\s*=\s*"https://get\.geojs\.io/v1/ip/country\.json"`).FindAllStringIndex(text, -1)
		if len(declaration) != 1 {
			return fmt.Errorf("landing must have exactly its reviewed COUNTRY_LOOKUP declaration: %s", source.path)
		}
		lookupStart, lookupEnd = declaration[0][0], declaration[0][1]
		for _, request := range regexp.MustCompile(`\b(?:fetch|XMLHttpRequest|WebSocket|EventSource|sendBeacon|Worker|importScripts)\s*\(`).FindAllStringIndex(text, -1) {
			call := text[request[0]:]
			if !strings.HasPrefix(call, "fetch(COUNTRY_LOOKUP,") && !strings.HasPrefix(call, "fetch(new URL(page.dataset.releasePath, root),") {
				return fmt.Errorf("unclassified landing request input: %s", source.path)
			}
		}
	}
	for _, match := range uriHost.FindAllStringSubmatchIndex(text, -1) {
		value := text[match[0]:match[1]]
		for _, host := range literalHosts(value) {
			if lookupStart >= 0 && match[0] >= lookupStart && match[1] <= lookupEnd {
				a.classified["landing lookup constant"]++
				continue
			}
			if match[0] >= manualStart && match[1] <= manualEnd && manualStart >= 0 {
				a.classified["manual navigation"]++
				continue
			}
			a.report(source.path, 1+strings.Count(text[:match[0]], "\n"), host, value, "embedded active source")
		}
	}
	for _, match := range regexp.MustCompile(`(?:"(?:\\.|[^"\\\r\n])*"|'(?:\\.|[^'\\\r\n])*')`).FindAllStringIndex(text, -1) {
		raw := text[match[0]:match[1]]
		if !strings.Contains(raw, `\x`) && !strings.Contains(raw, `\u`) && !strings.Contains(raw, `\/`) && !strings.HasPrefix(raw[1:], "//") {
			continue
		}
		value, err := decodeJSQuoted(raw)
		if err != nil {
			continue
		}
		for _, host := range literalHosts(value) {
			a.report(source.path, 1+strings.Count(text[:match[0]], "\n"), host, value, "escaped/protocol-relative embedded source")
		}
	}
	for _, match := range regexp.MustCompile(`(?i)url\(\s*(//[^\s)]+)`).FindAllStringSubmatch(text, -1) {
		for _, host := range literalHosts(match[1]) {
			a.report(source.path, 1, host, match[1], "CSS resource")
		}
	}
	return nil
}

func allSeedProofs(review addressbook.SeedReview) bool {
	for _, signer := range review.Signers {
		if !signer.Verified {
			return false
		}
	}
	return true
}

func (a *hostAudit) checkNumericIP(source hostSource, call *ast.CallExpr) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	var values []ast.Expr
	switch selector.Sel.Name {
	case "IPv4":
		if len(call.Args) == 4 {
			values = call.Args
		}
	case "AddrFrom4", "AddrFrom16":
		if len(call.Args) == 1 {
			if literal, ok := call.Args[0].(*ast.CompositeLit); ok {
				values = literal.Elts
			}
		}
	}
	if len(values) != 4 && len(values) != 16 {
		return
	}
	var data [16]byte
	for i, value := range values {
		number, ok := value.(*ast.BasicLit)
		if !ok || number.Kind != token.INT {
			return
		}
		parsed, err := strconv.ParseUint(number.Value, 0, 8)
		if err != nil {
			return
		}
		data[i] = byte(parsed)
	}
	var address netip.Addr
	if len(values) == 4 {
		address = netip.AddrFrom4([4]byte(data[:4]))
	} else {
		address = netip.AddrFrom16(data)
	}
	a.report(source.path, a.positions.Position(call.Pos()).Line, address.String(), address.String(), "numeric IP constructor")
}

func decodeJSQuoted(raw string) (string, error) {
	var result strings.Builder
	for i := 1; i < len(raw)-1; i++ {
		if raw[i] != '\\' {
			result.WriteByte(raw[i])
			continue
		}
		i++
		if i >= len(raw)-1 {
			return "", fmt.Errorf("incomplete escape")
		}
		switch raw[i] {
		case '\\', '\'', '"', '/':
			result.WriteByte(raw[i])
		case 'x', 'u':
			length := 2
			if raw[i] == 'u' {
				length = 4
			}
			if i+length >= len(raw)-1 {
				return "", fmt.Errorf("incomplete hex escape")
			}
			value, err := strconv.ParseUint(raw[i+1:i+1+length], 16, 32)
			if err != nil {
				return "", err
			}
			result.WriteRune(rune(value))
			i += length
		case 'n', 'r', 't':
			result.WriteByte(' ')
		default:
			result.WriteByte(raw[i])
		}
	}
	return result.String(), nil
}

// The only public UI address table is confined to a pure safe-anchor factory.
// Calls/globals outside this small DOM vocabulary reject the whole role, so a
// fetch/open/prefetch added beside a manual URL cannot inherit its classification.
func manualGuideRange(text string) (int, int) {
	start := strings.Index(text, "function hostingManualGuide(")
	if start < 0 {
		return -1, -1
	}
	brace := strings.Index(text[start:], "{") + start
	if brace < start {
		return -1, -1
	}
	depth, quote, escaped, end := 0, byte(0), false, -1
	var code strings.Builder
	for i := brace; i < len(text); i++ {
		character := text[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if character == '\\' {
				escaped = true
				continue
			}
			if character == quote {
				quote = 0
				code.WriteByte(' ')
			}
			continue
		}
		if character == '\'' || character == '"' {
			quote = character
			continue
		}
		code.WriteByte(character)
		if character == '{' {
			depth++
		}
		if character == '}' {
			depth--
			if depth == 0 {
				end = i + 1
				break
			}
		}
	}
	if end < 0 {
		return -1, -1
	}
	body := text[brace:end]
	plain := code.String()
	anchor := regexp.MustCompile(`const\s+([a-zA-Z_$][a-zA-Z0-9_$]*)\s*=\s*document\.createElement\(`).FindStringSubmatch(body)
	targets := regexp.MustCompile(`const\s+([a-zA-Z_$][a-zA-Z0-9_$]*)\s*=\s*\{`).FindStringSubmatch(body)
	if len(anchor) != 2 || len(targets) != 2 {
		return -1, -1
	}
	parameters := regexp.MustCompile(`function hostingManualGuide\(\s*([a-zA-Z_$][a-zA-Z0-9_$]*)\s*,\s*([a-zA-Z_$][a-zA-Z0-9_$]*)\s*\)`).FindStringSubmatch(text[start:brace])
	if len(parameters) != 3 {
		return -1, -1
	}
	allowedNames := []string{"const", "return", "document", "createElement", "Object", "hasOwn", "href", "target", "rel", "textContent", "node", "python", "command", "tailscale", anchor[1], targets[1], parameters[1], parameters[2]}
	for _, name := range regexp.MustCompile(`[a-zA-Z_$][a-zA-Z0-9_$]*`).FindAllString(plain, -1) {
		if !slices.Contains(allowedNames, name) {
			return -1, -1
		}
	}
	if !regexp.MustCompile(`(?:return\s+|,)` + regexp.QuoteMeta(anchor[1]) + `\s*;?\s*\}$`).MatchString(plain) {
		return -1, -1
	}
	for _, property := range regexp.MustCompile(`([a-zA-Z_$][a-zA-Z0-9_$]*)\.([a-zA-Z_$][a-zA-Z0-9_$]*)`).FindAllStringSubmatch(plain, -1) {
		allowed := property[1] == "document" && property[2] == "createElement" || property[1] == "Object" && property[2] == "hasOwn" || property[1] == targets[1] && property[2] == "command" || property[1] == anchor[1] && slices.Contains([]string{"href", "target", "rel", "textContent"}, property[2])
		if !allowed {
			return -1, -1
		}
	}
	if regexp.MustCompile(`(?:document|Object)\s*\[`).MatchString(plain) {
		return -1, -1
	}
	for _, match := range regexp.MustCompile(`([a-zA-Z_$][a-zA-Z0-9_$.]*)\s*\(`).FindAllStringSubmatch(plain, -1) {
		if match[1] != "document.createElement" && match[1] != "Object.hasOwn" {
			return -1, -1
		}
	}
	if !strings.Contains(body, "createElement('a')") && !strings.Contains(body, `createElement("a")`) {
		return -1, -1
	}
	for _, field := range []string{".href", ".target", ".rel", ".textContent", "noopener noreferrer", "_blank"} {
		if !strings.Contains(body, field) {
			return -1, -1
		}
	}
	return start, end
}
