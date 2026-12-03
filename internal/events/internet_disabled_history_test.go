package events

import "testing"

func TestInternetDisabledHistoryNeedsExplicitCapabilityRefusal(t *testing.T) {
	for _, reason := range []string{"ERROR: bad msg: negentropy disabled", "negentropy disabled", "blocked: negentropy disabled", "unsupported: negentropy disabled"} {
		if !disabledInternetNegentropy(reason) {
			t.Fatal("explicit disabled capability not recognized", reason)
		}
	}
	for _, reason := range []string{"blocked: fixture", "auth-required: negentropy disabled", "rate-limited: retry later", "invalid filter", "unrelated negentropy disabled text"} {
		if disabledInternetNegentropy(reason) {
			t.Fatal("unrelated refusal weakened snapshot requirements", reason)
		}
	}
}
