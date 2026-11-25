package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestStreamAndPHPRefusalsUseRequestLanguage(t *testing.T) {
	stream := httptest.NewRecorder()
	newEventHub().serveHTTP(stream, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/?lang=bn", nil))
	if stream.Code != http.StatusMethodNotAllowed || stream.Header().Get("Allow") != "GET" || !strings.Contains(stream.Body.String(), "stream khulte GET") {
		t.Fatalf("stream refusal stayed English: %d %q", stream.Code, stream.Body.String())
	}
	for _, language := range []string{"en", "bn"} {
		page := httptest.NewRecorder()
		needsPHPRuntimeHandler().ServeHTTP(page, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?lang="+language, nil))
		want := "This app needs PHP."
		if language == "bn" {
			want = "Ei app-er PHP dorkar."
		}
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), want) || strings.Contains(page.Body.String(), "<script") {
			t.Fatalf("PHP page language/status: %d %q", page.Code, page.Body.String())
		}
		head := httptest.NewRecorder()
		needsPHPRuntimeHandler().ServeHTTP(head, httptest.NewRequestWithContext(t.Context(), http.MethodHead, "/?lang="+language, nil))
		if head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(page.Body.Len()) || head.Header().Get("Content-Language") != page.Header().Get("Content-Language") {
			t.Fatal("PHP HEAD differs from GET metadata or returned a body")
		}
		if directory := os.Getenv("BEACON_TEST_PHP_PAGES"); directory != "" {
			control, err := os.OpenRoot(directory)
			if err != nil {
				t.Fatal(err)
			}
			if err := control.WriteFile("php-"+language+".html", page.Body.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			_ = control.Close()
		}
	}
}
