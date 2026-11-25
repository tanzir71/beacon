package access

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// Opt-in browser fixture exercises the real gate. Only this test wrapper gives
// loopback browser requests a non-loopback address; production bypass is intact.
func TestPINBrowserFixture(t *testing.T) {
	directory := os.Getenv("BEACON_PIN_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires an owned browser coordination directory")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	digest := sha256.Sum256([]byte("123456"))
	gate, err := New(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = response.Write([]byte("Unlocked app"))
	}), true, hex.EncodeToString(digest[:]))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		request.RemoteAddr = "192.0.2.1:1234"
		gate.ServeHTTP(response, request)
	}))
	defer server.Close()
	data, err := json.Marshal(map[string]string{"url": server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err := control.WriteFile("session.tmp", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := control.Rename("session.tmp", "session.json"); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(75 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-t.Context().Done():
			t.Fatal(t.Context().Err())
		case <-timeout.C:
			t.Fatal("PIN browser did not request shutdown")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
	}
}
