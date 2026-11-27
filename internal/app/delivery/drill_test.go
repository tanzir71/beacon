package delivery

import "testing"

func TestInternetPauseOnlyRestrictsTheSavedDeliveryPolicy(t *testing.T) {
	for _, base := range []Policy{{Mode: "automatic"}, {Mode: "internet"}, {Mode: "beacon"}, {Mode: "automatic", MailboxOnly: true}, {Mode: "beacon", Cautious: true, MailboxOnly: true}} {
		paused := base
		paused.InternetPaused = true
		if !paused.Valid() {
			t.Fatal("a temporary pause invalidated the saved policy", base)
		}
		for _, mailbox := range []bool{false, true} {
			if paused.Allows("internet", mailbox) || paused.Allows("beacon", mailbox) != base.Allows("beacon", mailbox) {
				t.Fatal("the drill allowed Internet delivery or enabled another path", base, mailbox)
			}
		}
	}
	if (Policy{Mode: "invalid", InternetPaused: true}).Valid() || (Policy{Mode: "internet", Cautious: true, InternetPaused: true}).Valid() {
		t.Fatal("the pause bypassed existing policy validation")
	}
}
