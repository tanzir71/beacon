package reach

import (
	"testing"
	"time"
)

func TestMergeOwnersNeverRenewsOrRestoresUnownedAnswers(t *testing.T) {
	now := time.Unix(1800000000, 0)
	local := Infer(now, Coverage{LAN: true}, []Observation{{Target: "local", Source: Contact, Scope: ScopeLAN, Transport: LANStream, Answered: true, At: now}})
	oldAnswer := now.Add(-59 * time.Second)
	remote := Infer(now, Coverage{Internet: true}, []Observation{{Target: "source", Source: InternetRelay, Transport: TCP443, Answered: true, At: oldAnswer}})
	combined := Merge(now, local, remote)
	if combined.State != Internet || !combined.Coverage.LAN || !combined.Coverage.Internet || combined.ValidUntil != oldAnswer.Add(FreshFor).Unix() {
		t.Fatal("combined owners changed original validity", combined)
	}
	if later := Merge(now.Add(time.Second), local, remote); later.State != LAN || later.Coverage.Internet {
		t.Fatal("polling renewed a stale Internet answer", later)
	}
	remote.State = OffGrid
	if got := Merge(now, local, remote); got.State != Internet {
		t.Fatal("merged a label instead of actual evidence", got)
	}
	// An owner with no Internet coverage cannot borrow another owner's live
	// coverage to restore its old source answer.
	remote.Coverage = Coverage{}
	liveButSilent := Infer(now, Coverage{Internet: true}, nil)
	if got := Merge(now, local, remote, liveButSilent); got.State != LAN || len(got.Evidence) != 1 {
		t.Fatal("retired source borrowed current coverage", got)
	}
	if got := Merge(now.Add(FreshFor), local, remote); got.State != Unknown || got.Coverage != (Coverage{}) || len(got.Evidence) != 0 {
		t.Fatal("expired owners became new observations", got)
	}
}
