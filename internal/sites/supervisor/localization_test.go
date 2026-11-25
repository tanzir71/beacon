package supervisor

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/sites/app"
)

func TestLifecyclePagesUseRequestLanguageAndEscapeDiagnostics(t *testing.T) {
	application := app.App{Name: "raw %v {0} <script>window.injected=true</script>", Runtime: "fixture-runtime"}
	cause := i18n.Errorf("platform.errorValidateConfig", errors.New("--><script>window.injected=true</script> raw %v {0} বাংলা"))
	for _, fixture := range []struct {
		name     string
		handler  http.Handler
		banglish string
	}{
		{"starting", startingHandler(application), "chalu hocche"},
		{"runtime", needsRuntimeHandler(application), "dorkar"},
		{"crashed", crashedHandler(application, cause), "panchbar"},
	} {
		for _, language := range []string{"en", "bn"} {
			t.Run(fixture.name+"/"+language, func(t *testing.T) {
				request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?lang="+language, nil)
				response := httptest.NewRecorder()
				fixture.handler.ServeHTTP(response, request)
				body := response.Body.String()
				if response.Code != http.StatusOK || (language == "bn" && !strings.Contains(body, fixture.banglish)) {
					t.Fatalf("lifecycle page stayed English: %d %q", response.Code, body)
				}
				if strings.Contains(body, "<script>") || !strings.Contains(body, "raw %v {0}") {
					t.Fatal("page interpreted raw name/diagnostic data")
				}
				if fixture.name == "crashed" && language == "bn" && !strings.Contains(body, "Config jachai kora jayni") {
					t.Fatal("crash page flattened the owned nested diagnostic")
				}
				if output := os.Getenv("BEACON_TEST_STATUS_PAGES"); output != "" {
					root, err := os.OpenRoot(output)
					if err != nil {
						t.Fatal(err)
					}
					defer func() { _ = root.Close() }()
					if err := root.WriteFile(fixture.name+"-"+language+".html", response.Body.Bytes(), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				head := httptest.NewRecorder()
				fixture.handler.ServeHTTP(head, httptest.NewRequestWithContext(t.Context(), http.MethodHead, "/?lang="+language, nil))
				if head.Code != response.Code || head.Body.Len() != 0 || head.Header().Get("Retry-After") != response.Header().Get("Retry-After") {
					t.Fatal("localization changed HEAD/retry behavior")
				}
			})
		}
	}
}
