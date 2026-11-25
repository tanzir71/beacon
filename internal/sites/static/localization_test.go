package static

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/sites/app"
	nethtml "golang.org/x/net/html"
)

func TestStaticGeneratedPagesKeepLanguageDataAndPathPolicy(t *testing.T) {
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	name := "raw & %v {0} বাংলা.txt"
	if err := root.WriteFile(name, []byte("raw file content"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := New(app.App{Path: directory, DirectoryListing: true})
	for _, fixture := range []struct {
		name, path, want, english string
		status                    int
	}{
		{"directory", "/", "Folder-er talika", "Directory listing", http.StatusOK},
		{"notfound", "/missing", "Beacon ei app ba file khuje payni.", "Beacon could not find that app or file.", http.StatusNotFound},
	} {
		for _, language := range []string{"en", "bn"} {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, fixture.path+"?lang="+language, nil))
			want := fixture.english
			if language == "bn" {
				want = fixture.want
			}
			if response.Code != fixture.status || !strings.Contains(response.Body.String(), want) {
				t.Fatalf("generated page stayed English: %d %q", response.Code, response.Body.String())
			}
			if response.Header().Get("Content-Language") != i18n.Language(language) || response.Header().Get("Vary") != "Accept-Language" {
				t.Fatal("generated page lost its language/cache boundary")
			}
			if fixture.status == http.StatusOK && !strings.Contains(response.Body.String(), "raw &amp; %v {0} বাংলা.txt") {
				t.Fatal("listing reinterpreted file data")
			}
			if output := os.Getenv("BEACON_TEST_STATIC_PAGES"); output != "" {
				outputRoot, err := os.OpenRoot(output)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = outputRoot.Close() }()
				if err := outputRoot.WriteFile(fixture.name+"-"+language+".html", response.Body.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			head := httptest.NewRecorder()
			handler.ServeHTTP(head, httptest.NewRequestWithContext(t.Context(), http.MethodHead, fixture.path+"?lang="+language, nil))
			if head.Code != response.Code || head.Body.Len() != 0 {
				t.Fatal("language changed HEAD semantics")
			}
		}
	}
	_, unsafe := Resolve(directory, "../outside")
	if !errors.Is(unsafe, ErrUnsafePath) || !strings.Contains(i18n.ErrorText("bn", unsafe), "App-er root-er baire") {
		t.Fatalf("path refusal lost cause/language: %v", unsafe)
	}
	content, err := root.ReadFile(name)
	if err != nil || string(content) != "raw file content" {
		t.Fatal("generated page changed a file")
	}
}

func TestDirectoryHrefKeepsEntityLikeFilename(t *testing.T) {
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	name := "raw&copy.txt"
	if err := root.WriteFile(name, []byte("literal filename"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := New(app.App{Path: directory, DirectoryListing: true})
	listing := httptest.NewRecorder()
	handler.ServeHTTP(listing, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	document, err := nethtml.Parse(strings.NewReader(listing.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	var href string
	var find func(*nethtml.Node)
	find = func(node *nethtml.Node) {
		if node.Type == nethtml.ElementNode && node.Data == "a" {
			for _, attribute := range node.Attr {
				if attribute.Key == "href" {
					href = attribute.Val
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			find(child)
		}
	}
	find(document)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+href, nil))
	if response.Code != http.StatusOK || response.Body.String() != "literal filename" {
		t.Fatalf("listing reinterpreted filename as an entity: href=%q status=%d", href, response.Code)
	}
}
