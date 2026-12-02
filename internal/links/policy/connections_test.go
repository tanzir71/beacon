package policy

import "testing"

func TestInternetConnectionsFitInsideOrdinaryConnectionLimit(t *testing.T) {
	budget := NewConnectionBudget()
	var release []func()
	defer func() {
		for _, done := range release {
			done()
		}
	}()
	for range 4 {
		done, ok := budget.Acquire(InternetConnection)
		if !ok {
			t.Fatal("four Internet slots unavailable")
		}
		release = append(release, done)
	}
	if done, ok := budget.Acquire(InternetConnection); ok {
		done()
		t.Fatal("fifth Internet connection admitted")
	}
	for range 28 {
		done, ok := budget.Acquire(LANConnection)
		if !ok {
			t.Fatal("ordinary connection capacity shrank")
		}
		release = append(release, done)
	}
	if done, ok := budget.Acquire(AuxiliaryConnection); ok {
		done()
		t.Fatal("33rd ordinary connection admitted")
	}
	release[0]()
	release[0]()
	if got := budget.Snapshot(); got.Total != 31 || got.Internet != 3 {
		t.Fatal("double release corrupted accounting", got)
	}
	done, ok := budget.Acquire(InternetConnection)
	if !ok {
		t.Fatal("retired Internet slot unavailable")
	}
	defer done()
}

func TestPeerInternetConnectionsShareOrdinaryCapacityWithoutTakingWSSSlots(t *testing.T) {
	budget := NewConnectionBudget()
	var releases []func()
	t.Cleanup(func() {
		for _, done := range releases {
			done()
		}
	})
	for range 4 {
		done, ok := budget.Acquire(InternetConnection)
		if !ok {
			t.Fatal("WSS capacity unavailable")
		}
		releases = append(releases, done)
	}
	for range 28 {
		done, ok := budget.Acquire(PeerInternetConnection)
		if !ok {
			t.Fatal("direct peers consumed the separate four-source WSS cap")
		}
		releases = append(releases, done)
	}
	if got := budget.Snapshot(); got.Total != 32 || got.Internet != 4 || got.PeerInternet != 28 {
		t.Fatal("shared backend counts disagree", got)
	}
	if done, ok := budget.Acquire(PeerInternetConnection); ok {
		done()
		t.Fatal("direct peer bypassed ordinary cap")
	}
	releases[4]()
	releases[4]()
	if got := budget.Snapshot(); got.Total != 31 || got.Internet != 4 || got.PeerInternet != 27 {
		t.Fatal("peer cleanup lost or duplicated its ownership", got)
	}
	if done, ok := budget.Acquire(InternetConnection); ok {
		done()
		t.Fatal("direct cleanup created a fifth WSS slot")
	}
}
