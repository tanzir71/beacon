package delivery

import "testing"

func TestPolicySelectsFamiliesAndFailsClosed(t *testing.T) {
	for _, test := range []struct {
		policy                 Policy
		lan, internet, mailbox bool
	}{
		{Policy{Mode: "automatic"}, true, true, true},
		{Policy{Mode: "internet"}, false, true, false},
		{Policy{Mode: "beacon"}, true, false, true},
		{Policy{Mode: "automatic", MailboxOnly: true}, false, true, true},
		{Policy{Mode: "beacon", Cautious: true, MailboxOnly: true}, false, false, true},
		{Policy{Mode: "automatic", Cautious: true}, false, false, false},
		{Policy{Mode: "unknown"}, false, false, false},
	} {
		if test.policy.Allows("beacon", false) != test.lan || test.policy.Allows("internet", true) != test.internet || test.policy.Allows("beacon", true) != test.mailbox || test.policy.Allows("unknown", true) {
			t.Fatalf("incorrect path-family admission: %+v", test.policy)
		}
	}
}
