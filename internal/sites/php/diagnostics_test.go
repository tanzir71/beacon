package php

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/yookoala/gofast"
)

func TestPHPHTTPDiagnosticBoundaryKeepsLanguageAndCause(t *testing.T) {
	cause := &os.PathError{Op: "open", Path: "raw %v {0} বাংলা", Err: os.ErrPermission}
	for _, language := range []string{"en", "bn-Latn", "en"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/", nil)
		request.Header.Set("Accept-Language", language)
		boundary := localizeRequestErrors(func(gofast.Client, *gofast.Request) (*gofast.ResponsePipe, error) {
			return nil, i18n.Errorf("runtime.errorStartPHPWorker", 7, cause)
		})
		_, err := boundary(nil, &gofast.Request{Raw: request})
		want := "start PHP worker 7: " + cause.Error()
		if language != "en" {
			want = "PHP worker 7 chalu kora jayni: " + cause.Error()
		}
		var concrete *os.PathError
		if err == nil || err.Error() != want || !errors.Is(err, os.ErrPermission) || !errors.As(err, &concrete) || concrete != cause {
			t.Fatalf("HTTP boundary changed language/cause: %v", err)
		}
		foreign := errors.New("PHP output %v {0} বাংলা")
		boundary = localizeRequestErrors(func(gofast.Client, *gofast.Request) (*gofast.ResponsePipe, error) { return nil, foreign })
		_, err = boundary(nil, &gofast.Request{Raw: request})
		if err.Error() != foreign.Error() || !errors.Is(err, foreign) || strings.Contains(err.Error(), "%!") {
			t.Fatalf("foreign diagnostic was interpreted: %v", err)
		}
	}
}
