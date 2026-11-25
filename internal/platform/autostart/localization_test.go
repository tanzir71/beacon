package autostart

import (
	"errors"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestRegistrationVerificationKeepsNestedLanguageAndCause(t *testing.T) {
	cause := i18n.Errorf("platform.errorParseState", "raw %v {0} বাংলা", errors.New("external %s {1}"))
	checks := 0
	err := verifyEnabled("raw %v {0} registration", func() (bool, error) { checks++; return false, cause })
	for _, language := range []string{"bn", "en", "bn"} {
		got := i18n.ErrorText(language, err)
		if !errors.Is(err, cause) || !strings.Contains(got, "raw %v {0} registration") || !strings.Contains(got, "external %s {1}") || language == "bn" && (!strings.Contains(got, "Jachai kora jayni") || !strings.Contains(got, "State bujhe pora jayni")) {
			t.Fatalf("verification lost binding/cause/data: %q", got)
		}
	}
	if checks != 1 {
		t.Fatal("language rendering repeated the OS probe")
	}
	if unit := string(makeSystemdUnit("/owned/beacon")); !strings.Contains(unit, "Description=Blackout Beacon\n") {
		t.Fatal("startup metadata still presents the app as a server")
	}
}
