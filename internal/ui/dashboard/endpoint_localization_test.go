package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/links/discovery"
)

func TestMissingTailscaleEndpointCarriesLanguageIndependentState(t *testing.T) {
	status, err := discovery.ProbeTailscale(t.Context(), discovery.TailscaleProbes{GOOS: "linux", LookPath: func(string) (string, error) { return "", os.ErrNotExist }, Exists: func(string) bool { return false }})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewWithOptions(nil, Options{Discovery: func() discovery.Snapshot { return discovery.Snapshot{Tailscale: status} }})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/urls?lang=bn", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var urls []advertisedURL
	if err := json.Unmarshal(response.Body.Bytes(), &urls); err != nil {
		t.Fatal(err)
	}
	if len(urls) != 2 || urls[1].State != "NotInstalled" || urls[1].URL != "" || !strings.Contains(urls[1].Message, "Tailscale install kora nei") {
		t.Fatalf("missing client state/copy: %#v", urls)
	}
}

func TestTailscaleEndpointMessagesUseRequestLanguage(t *testing.T) {
	status, err := discovery.ParseTailscaleStatus([]byte(`{"BackendState":"Stopped"}`))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewWithOptions(nil, Options{Discovery: func() discovery.Snapshot { return discovery.Snapshot{Tailscale: status} }})
	if err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"bn-Latn", "en", "bn-Latn"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/urls", nil)
		request.Header.Set("Accept-Language", language)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var urls []advertisedURL
		if err := json.Unmarshal(response.Body.Bytes(), &urls); err != nil || response.Code != http.StatusOK {
			t.Fatalf("urls %d: %v", response.Code, err)
		}
		want := "Tailscale is stopped."
		if language == "bn-Latn" {
			want = "Tailscale bondho ache."
		}
		if len(urls) != 2 || urls[1].Kind != "tailscale" || urls[1].State != "Stopped" || urls[1].URL != "" || !strings.Contains(urls[1].Message, want) {
			t.Fatalf("%s lost language or invented an address: %#v", language, urls)
		}
	}
}

func TestTailscaleExplanationVariantsPreserveVerifiedURLs(t *testing.T) {
	for _, test := range []struct {
		name, payload, wantURL, wantBN string
		serve                          bool
		unverified                     bool
	}{
		{"login", `{"BackendState":"NeedsLogin"}`, "", "Tailscale-e sign in korun", false, false},
		{"starting", `{"BackendState":"Starting"}`, "", "Tailscale ekhono toiri noy", false, false},
		{"no address", `{"BackendState":"Running"}`, "", "pouchhanor moto address nei", false, false},
		{"IP fallback", `{"BackendState":"Running","Self":{"TailscaleIPs":["invalid","100.64.0.3"]}}`, "http://100.64.0.3:8000/", "Tailscale IP babohar kora hocche", false, false},
		{"verified Serve", `{"BackendState":"Running","Self":{"DNSName":"node.example.ts.net."}}`, "https://node.example.ts.net/", "Shudhu tailnet-er jonno HTTPS chalu ache", true, false},
		{"unverified Serve", `{"BackendState":"Running","Self":{"DNSName":"node.example.ts.net."}}`, "http://node.example.ts.net:8000/", "Beacon tailnet-er HTTPS jachai korte pareni", false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			status, err := discovery.ParseTailscaleStatus([]byte(test.payload))
			if err != nil {
				t.Fatal(err)
			}
			status.ServeEnabled = test.serve
			if test.unverified {
				status = status.WithNotice("notice.tailscaleServeUnverified")
			}
			manager := discovery.NewManager(discovery.ManagerOptions{})
			defer manager.Close()
			manager.UpdateTailscale(status)
			handler, err := NewWithOptions(nil, Options{Discovery: manager.Snapshot})
			if err != nil {
				t.Fatal(err)
			}
			for _, language := range []string{"bn-Latn", "en", "bn-Latn"} {
				request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test:8000/_beacon/api/urls", nil)
				request.Header.Set("Accept-Language", language)
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				var urls []advertisedURL
				if err := json.Unmarshal(response.Body.Bytes(), &urls); err != nil {
					t.Fatal(err)
				}
				if len(urls) != 2 || urls[1].Kind != "tailscale" || urls[1].State != status.BackendState || urls[1].URL != test.wantURL {
					t.Fatalf("language changed/invented endpoint facts: %#v", urls)
				}
				if language != "en" && !strings.Contains(urls[1].Message, test.wantBN) {
					t.Fatalf("endpoint stayed English: %#v", urls)
				}
				if language == "en" && urls[1].Message != manager.Snapshot().Endpoints("http", 8000)[1].Message {
					t.Fatal("English endpoint fallback changed")
				}
			}
		})
	}
}
