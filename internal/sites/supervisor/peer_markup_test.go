package supervisor

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/links/peerhttp"
)

func TestPeerResponseKeepsOriginalMarkupSmoke(t *testing.T) {
	const html = "<!doctype html><html><head><title>Untouched</title></head><body><a href='/'>Home</a></body></html>"
	request, _ := http.NewRequestWithContext(peerhttp.SiteContext(t.Context()), "GET", "http://peer.invalid/", nil)
	response := &http.Response{Request: request, Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader(html)), ContentLength: int64(len(html))}
	if err := rewriteHTMLResponse(response, "/local-prefix", "always"); err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil || string(body) != html {
		t.Fatal("peer markup changed", string(body), err)
	}
}
