package reach

import (
	"reflect"
	"testing"
	"time"
)

func TestEvidenceStatesFreshnessAndFailureReplacement(t *testing.T) {
	now := time.Unix(1800000000, 0)
	coverage := Coverage{true, true, true, true}
	answer := func(target string, source Source, scope Scope, path Transport) Observation {
		return Observation{target, source, scope, path, true, now}
	}
	local := answer("local", Contact, ScopeLAN, LANStream)
	domestic := answer("domestic", Lighthouse, Domestic, TCP443)
	failedTCP, failedQUIC := domestic, domestic
	failedTCP.Transport, failedTCP.Answered = TCP, false
	failedQUIC.Transport, failedQUIC.Answered = QUIC, false
	for _, test := range []struct {
		name         string
		observations []Observation
		state        State
	}{
		{"none", nil, OffGrid},
		{"lan", []Observation{local}, LAN},
		{"same bucket", []Observation{local, answer("own", Contact, OwnNetwork, QUIC)}, ISP},
		{"domestic", []Observation{local, domestic}, Country},
		{"abroad", []Observation{domestic, answer("abroad", Lighthouse, Abroad, QUIC)}, Internet},
		{"internet relay", []Observation{answer("relay", InternetRelay, "", TCP443)}, Internet},
		{"443 alone is not filtering", []Observation{domestic}, Country},
		{"partial failures are not filtering", []Observation{domestic, failedQUIC}, Country},
		{"filtered", []Observation{local, domestic, failedTCP, failedQUIC}, Filtered},
		{"other domestic path answers", []Observation{domestic, failedTCP, failedQUIC, answer("other", Lighthouse, Domestic, QUIC)}, Country},
		{"unknown scope", []Observation{local, answer("unknown", Contact, "", TCP)}, Unknown},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := append([]Observation(nil), test.observations...)
			got := Infer(now, coverage, test.observations)
			if got.State != test.state {
				t.Fatal(got)
			}
			if !reflect.DeepEqual(before, test.observations) {
				t.Fatal("inference mutated owner data")
			}
		})
	}
	old := answer("abroad", Lighthouse, Abroad, QUIC)
	old.At = now.Add(-time.Second)
	failure := old
	failure.At = now
	failure.Answered = false
	if got := Infer(now, coverage, []Observation{old, failure, domestic}); got.State != Country || len(got.Evidence) != 2 {
		t.Fatal("failed probe retained old internet answer", got)
	}
	if got := Infer(now, coverage, []Observation{failure, old, domestic}); got.State != Country {
		t.Fatal("input order changed current evidence", got)
	}
	stale := local
	stale.At = now.Add(-FreshFor)
	future := local
	future.At = now.Add(6 * time.Second)
	if got := Infer(now, coverage, []Observation{stale, future}); got.State != OffGrid || len(got.Evidence) != 0 {
		t.Fatal("stale/future answers survived", got)
	}
	if got := Infer(now, Coverage{}, []Observation{local}); got.State != Unknown || len(got.Evidence) != 0 {
		t.Fatal("stopped monitor retained evidence", got)
	}
}
