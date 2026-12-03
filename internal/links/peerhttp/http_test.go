package peerhttp

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestBoundedPeerHTTPPrivacySmoke(t *testing.T) {
	request, err := ReadRequest(strings.NewReader("POST /demo/form HTTP/1.1\r\nHost: peer\r\nCookie: private\r\nAuthorization: secret\r\nConnection: X-Beacon-Operator\r\nX-Beacon-Operator: operator\r\nContent-Length: 3\r\n\r\nabc"))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(request.Body)
	if string(body) != "abc" || request.Header.Get("Cookie") != "" || request.Header.Get("Authorization") != "" || request.Header.Get("X-Beacon-Operator") != "" {
		t.Fatal("request leaked credentials", request.Header)
	}
	if _, err := ReadRequest(strings.NewReader("GET /demo/sw.js HTTP/1.1\r\nHost: peer\r\nService-Worker: script\r\n\r\n")); err == nil {
		t.Fatal("service worker accepted")
	}
	if _, err := ReadRequest(strings.NewReader("GET /demo/ HTTP/1.1\r\nHost: peer\r\nX-Oversized: " + strings.Repeat("x", policy.PeerHTTP().HeaderBytes) + "\r\n\r\n")); err == nil {
		t.Fatal("unbounded header")
	}
	response := NewResponse()
	response.Header().Set("Set-Cookie", "secret=1")
	response.Header().Set("Authorization", "secret")
	response.Header().Set("Content-Security-Policy", "default-src *")
	if _, err := response.Write([]byte("<p>unchanged remote markup</p>")); err != nil {
		t.Fatal(err)
	}
	var wire bytes.Buffer
	if err := response.WriteTo(&wire, request); err != nil {
		t.Fatal(err)
	}
	got, err := ReadResponse(&wire, request)
	if err != nil {
		t.Fatal(err)
	}
	content, _ := io.ReadAll(got.Body)
	if string(content) != "<p>unchanged remote markup</p>" || got.Header.Get("Set-Cookie") != "" || got.Header.Get("Authorization") != "" || got.Header.Get("Content-Security-Policy") != Sandbox {
		t.Fatal("response privacy/markup", got.Header, string(content))
	}
	oversized := NewResponse()
	if _, err := oversized.Write(make([]byte, policy.PeerHTTP().ResponseBytes+1)); err == nil {
		t.Fatal("oversized response buffered")
	}
	if err := oversized.WriteTo(io.Discard, request); err == nil {
		t.Fatal("oversized response served")
	}
	grant, revoke := context.WithCancel(t.Context())
	response.Owner = grant
	revoke()
	if err := response.WriteTo(io.Discard, request); err == nil {
		t.Fatal("revoked site response escaped")
	}
}
