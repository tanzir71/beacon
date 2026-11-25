package i18n

import (
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestPrintfCatalogsRetainVerbsAndWrapping(t *testing.T) {
	t.Parallel()
	verbs := regexp.MustCompile(`%([-+#0 .0-9\[\]]*[a-zA-Z%])`)
	for key, english := range Table("en") {
		if !strings.HasPrefix(key, "cli.") && !strings.HasPrefix(key, "doctor.error") && !strings.HasPrefix(key, "access.") && !strings.HasPrefix(key, "paths.") && !strings.HasPrefix(key, "platform.") && !strings.HasPrefix(key, "discovery.") && !strings.HasPrefix(key, "runtime.") && !strings.HasPrefix(key, "inspection.") && !strings.HasPrefix(key, "service.") && !strings.HasPrefix(key, "transport.") && !strings.HasPrefix(key, "message.") && !strings.HasPrefix(key, "bundle.") && !strings.HasPrefix(key, "storage.") && !strings.HasPrefix(key, "static.") {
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

func TestJoinedDiagnosticsPreserveErrorsJoinSemantics(t *testing.T) {
	t.Parallel()
	if Join(nil, nil) != nil {
		t.Fatal("joining absent diagnostics must remain nil")
	}
	pathCause := &os.PathError{Op: "read", Path: "%v {0} বাংলা", Err: os.ErrPermission}
	owned := Errorf("platform.errorReadBeaconLocalRoot", pathCause)
	foreign := errors.New("foreign %s {1} বাংলা")
	inputs := []error{nil, owned, foreign}
	joined := Join(inputs...)
	inputs[1] = errors.New("mutated input")
	if joined.Error() != errors.Join(owned, foreign).Error() || !errors.Is(joined, os.ErrPermission) {
		t.Fatal("join changed English text or wrapped cause")
	}
	var actualPath *os.PathError
	if !errors.As(joined, &actualPath) || actualPath != pathCause {
		t.Fatal("join lost concrete error information")
	}
	want := "Beacon-er local root pora jayni: " + pathCause.Error() + "\n" + foreign.Error()
	if got := ErrorText("bn", joined); got != want {
		t.Fatalf("joined language/data = %q, want %q", got, want)
	}
	causes := joined.(interface{ Unwrap() []error }).Unwrap()
	causes[0] = foreign
	if !errors.Is(joined, os.ErrPermission) {
		t.Fatal("a consumer mutated the joined diagnostic")
	}
}
