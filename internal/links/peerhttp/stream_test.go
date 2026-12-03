package peerhttp

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestGrantedSiteStreamWireSmoke(t *testing.T) {
	for _, truncated := range []bool{false, true} {
		server, client := net.Pipe()
		_ = client.SetDeadline(time.Now().Add(3 * time.Second))
		request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://peer/site/", nil)
		done := make(chan error, 1)
		content := bytes.Repeat([]byte("unchanged"), 40000)
		go func() {
			defer server.Close()
			response := NewNativeResponse(server, request, bufio.NewReader(server), nil)
			defer response.Close()
			if err := response.EnableSite(context.Background()); err != nil {
				done <- err
				return
			}
			response.Header().Set("Set-Cookie", "source=secret")
			_, err := response.Write(content)
			if err == nil && !truncated {
				err = response.WriteTo(server, request)
			}
			done <- err
		}()
		response, err := ReadSiteResponse(client, request)
		if err != nil {
			t.Fatal(err)
		}
		body, readErr := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(body, content) || response.Header.Get("Set-Cookie") != "" || response.Header.Get("Content-Security-Policy") != Sandbox || !truncated && readErr != nil || truncated && readErr == nil {
			t.Fatal("chunked bytes/privacy/completion", truncated, len(body), readErr)
		}
	}
	// A hostile peer cannot turn a forged upgrade or declared oversized response
	// into a successful origin, even if it bypasses the publisher implementation.
	for _, wire := range []string{
		"HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: forged\r\n\r\n",
		"HTTP/1.1 200 OK\r\nContent-Length: 67108865\r\n\r\n",
		"HTTP/2.0 200 OK\r\nContent-Length: 0\r\n\r\n",
		"HTTP/1.1 700 Invalid\r\nContent-Length: 0\r\n\r\n",
	} {
		server, client := net.Pipe()
		_ = client.SetDeadline(time.Now().Add(time.Second))
		done := make(chan struct{})
		go func() { defer close(done); defer server.Close(); _, _ = io.WriteString(server, wire) }()
		request, _ := http.NewRequest(http.MethodGet, "http://peer/site/", nil)
		request.Header.Set("Connection", "Upgrade")
		request.Header.Set("Upgrade", "websocket")
		request.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
		request.Header.Set("Sec-WebSocket-Version", "13")
		if _, err := ReadSiteResponse(client, request); err == nil {
			t.Fatal("untrusted response accepted")
		}
		_ = client.Close()
		<-done
	}
	if policy.PeerHTTP().ResponseBytes != 256<<10 {
		t.Fatal("control response bound changed")
	}
	if _, err := ReadRequest(strings.NewReader("GET /site/ws HTTP/1.1\r\nHost: peer\r\nConnection: upgrade\r\nUpgrade: arbitrary\r\n\r\n")); err == nil {
		t.Fatal("arbitrary upgrade accepted")
	}
}
