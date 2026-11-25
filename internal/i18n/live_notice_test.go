package i18n

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestLiveErrorNoticeKeepsLanguageAndSerializationFallback(t *testing.T) {
	cause := errors.New("external %v {0} বাংলা")
	diagnostic := Errorf("platform.errorValidateConfig", cause)
	notice := ErrorNotice(diagnostic)
	for _, locale := range []string{"bn", "en", "bn"} {
		want := "validate config: " + cause.Error()
		if locale == "bn" {
			want = "Config jachai kora jayni: " + cause.Error()
		}
		if got := CloneNotices([]Notice{notice})[0].Localize(locale); got != want {
			t.Fatalf("live notice lost bindings/data: %q", got)
		}
	}
	encoded, err := json.Marshal(notice)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "diagnostic") || strings.Contains(string(encoded), "causes") {
		t.Fatal("serialization exposed private diagnostic metadata")
	}
	var stored Notice
	if err := json.Unmarshal(encoded, &stored); err != nil {
		t.Fatal(err)
	}
	if got := stored.Localize("bn"); got != diagnostic.Error() {
		t.Fatalf("serialized live warning lost its legacy fallback: %q", got)
	}
	if !errors.Is(diagnostic, cause) || ErrorNotice(nil).Message != "" {
		t.Fatal("live notice changed its cause or nil behavior")
	}
}
