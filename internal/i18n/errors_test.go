package i18n

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestPrintfCatalogsRetainVerbsAndWrapping(t *testing.T) {
	t.Parallel()
	verbs := regexp.MustCompile(`%([-+#0 .0-9\[\]]*[a-zA-Z%])`)
	for key, english := range Table("en") {
		if !strings.HasPrefix(key, "cli.") && !strings.HasPrefix(key, "doctor.error") {
			continue
		}
		left, right := verbs.FindAllString(english, -1), verbs.FindAllString(Text("bn", key), -1)
		if !slices.Equal(left, right) {
			t.Errorf("%s: English verbs %v, Banglish verbs %v", key, left, right)
		}
	}
}

func TestStructuredDiagnosticsLocalizeAtBoundaryAndKeepCause(t *testing.T) {
	t.Parallel()
	cause := errors.New("OS data %v বাংলা <b>{0}")
	inner := Errorf("cli.reachTheRunningBeaconServer", cause)
	outer := Errorf("cli.unavailable", inner)
	if !errors.Is(outer, cause) {
		t.Fatal("catalog error broke the wrapped cause")
	}
	english := "unavailable: reach the running Beacon server: " + cause.Error()
	if outer.Error() != english {
		t.Fatalf("English diagnostic changed: %q", outer)
	}
	translated := "pawa jacche na: choloman Beacon server-e pouchhano jayni: " + cause.Error()
	if got := Format("bn", "cli.languageError", outer); got != "Beacon: "+translated+"\n" {
		t.Fatalf("structured argument lost copy/data: %q", got)
	}
	if got := Text("bn", "setup.completionError", outer); got != "Beacon setup shesh korte pareni: "+translated {
		t.Fatalf("numbered interface argument did not localize: %q", got)
	}
	if got := Format("bn", "cli.unknownArea", `%s <b>{0} বাংলা`); got != `ojana area "%s <b>{0} বাংলা"` {
		t.Fatalf("argument was reinterpreted: %q", got)
	}
}
