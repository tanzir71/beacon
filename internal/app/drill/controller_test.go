package drill

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/reach"
)

func TestDrillUsesTheOwnedLighthouseCeilingWithoutIncreasingWSSCapacity(t *testing.T) {
	for _, test := range []struct {
		ceiling, wss, direct int
		valid                bool
	}{
		{policy.MaxConnections, 4, 33, false},
		{policy.LighthouseConnections, 4, 512, true},
		{policy.LighthouseConnections, 5, 1, false},
		{policy.LighthouseConnections, 4, 513, false},
		{1024, 0, 1, false},
	} {
		c := New(Options{ActiveInternet: func() int { return test.wss }, ActivePeerInternet: func() int { return test.direct }, PeerConnectionLimit: func() int { return test.ceiling }})
		if count, valid := c.activeInternet(); valid != test.valid || count != test.wss+test.direct {
			t.Fatal("drill lost the current native owner's ceiling", test, count, valid)
		}
	}
}

func TestDrillWaitsForBothWSSAndDirectInternetOwners(t *testing.T) {
	var direct atomic.Int32
	direct.Store(7)
	refresh := make(chan struct{}, 2)
	c := New(Options{ActiveInternet: func() int { return 0 }, ActivePeerInternet: func() int { return int(direct.Load()) },
		Refresh: func() { refresh <- struct{}{} },
		Reach: func(context.Context) (reach.Snapshot, error) {
			now := time.Now().Unix()
			return reach.Snapshot{State: reach.Unknown, ObservedAt: now, ValidUntil: now + 60}, nil
		}})
	c.Start(t.Context())
	t.Cleanup(func() { _ = c.Close() })
	job, err := c.Begin(t.Context(), MinDurationSeconds)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-refresh:
	case <-time.After(time.Second):
		t.Fatal("policy change was not signalled")
	}
	// A zero WSS count alone cannot establish that wider-network I/O joined.
	snapshot, err := c.Snapshot(t.Context(), "en")
	if err != nil || snapshot.Current.State != "preparing" || snapshot.Current.InternetBefore != 7 {
		t.Fatal("direct owners were omitted or reported as retired", snapshot, err)
	}
	direct.Store(0)
	waitDrill(t, c, "running")
	if err := c.Stop(t.Context(), job.ID); err != nil {
		t.Fatal(err)
	}
}

func TestDrillOwnerCountsPreserveEachBackendCeiling(t *testing.T) {
	for _, test := range []struct {
		wss, direct int
		valid       bool
	}{
		{4, 28, true}, {0, 32, true}, {4, 32, true},
		{5, 0, false}, {0, 33, false}, {-1, 0, false}, {0, -1, false},
	} {
		// Owner counts include attempts waiting for shared socket capacity.
		// The separate connection budget still admits at most 32 actual scopes.
		c := New(Options{ActiveInternet: func() int { return test.wss }, ActivePeerInternet: func() int { return test.direct }})
		if total, valid := c.activeInternet(); valid != test.valid || total != test.wss+test.direct {
			t.Fatal("incorrect owner bound", test, total, valid)
		}
	}
}

func drillFixture(t *testing.T) *Controller {
	t.Helper()
	c := New(Options{ActiveInternet: func() int { return 0 }, Reach: func(ctx context.Context) (reach.Snapshot, error) {
		if err := ctx.Err(); err != nil {
			return reach.Snapshot{}, err
		}
		now := time.Now().Unix()
		return reach.Snapshot{State: reach.LAN, Coverage: reach.Coverage{LAN: true}, ObservedAt: now, ValidUntil: now + 60,
			Evidence: []reach.Evidence{{Target: "public-controller-fixture", Source: reach.Contact, Scope: reach.ScopeLAN, Transport: reach.LANStream, Answered: true, At: now}}}, nil
	}})
	c.Start(t.Context())
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func waitDrill(t *testing.T, c *Controller, wanted string) Status {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		snapshot, err := c.Snapshot(t.Context(), "en")
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Current != nil && snapshot.Current.State == wanted {
			return *snapshot.Current
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("drill did not reach", wanted)
	return Status{}
}

func TestControllerConstructionIsIdleAndUnavailableWithoutItsRoot(t *testing.T) {
	var callbacks atomic.Int32
	c := New(Options{ActiveInternet: func() int { callbacks.Add(1); return 0 }, Reach: func(context.Context) (reach.Snapshot, error) { callbacks.Add(1); return reach.Snapshot{}, nil }})
	defer func() { _ = c.Close() }()
	snapshot, err := c.Snapshot(t.Context(), "en")
	if err != nil || snapshot.Available || snapshot.Current != nil || callbacks.Load() != 0 || c.InternetPaused() {
		t.Fatal("constructor/read performed owner work or enabled a drill", snapshot, err)
	}
	if _, err := c.Begin(t.Context(), MinDurationSeconds); !errors.Is(err, ErrUnavailable) {
		t.Fatal("drill began without a live root", err)
	}
}

func TestControllerExpiresWithoutTheAdmittingRequestAndRetainsActualReport(t *testing.T) {
	c := drillFixture(t)
	request, cancel := context.WithCancel(t.Context())
	job, err := c.Begin(request, MinDurationSeconds)
	if err != nil || len(job.ID) != 32 {
		t.Fatal("drill admission failed", job, err)
	}
	cancel()
	waitDrill(t, c, "running")
	if !c.InternetPaused() {
		t.Fatal("request cancellation ended the root-owned restriction")
	}
	if _, err := c.Begin(t.Context(), MinDurationSeconds); !errors.Is(err, ErrBusy) {
		t.Fatal("a second drill bypassed active admission", err)
	}
	finished := waitDrill(t, c, "completed")
	if c.InternetPaused() || finished.EndedAt < finished.ExpiresAt || finished.Before.State != reach.LAN || finished.After.State != reach.LAN || len(finished.Answered) != 1 || finished.Answered[0].At <= finished.StartedAt {
		t.Fatal("expiry lost the restriction boundary or owner report", finished)
	}
	finished.Answered[0].Target = "caller mutation"
	snapshot, err := c.Snapshot(t.Context(), "en")
	if err != nil || snapshot.Current.Answered[0].Target == "caller mutation" {
		t.Fatal("caller mutated the retained report", err)
	}
}

func TestControllerCancelAndCloseJoinPendingOwnerWork(t *testing.T) {
	entered := make(chan struct{})
	joined := make(chan struct{})
	c := New(Options{ActiveInternet: func() int { return 0 }, Reach: func(ctx context.Context) (reach.Snapshot, error) {
		close(entered)
		<-ctx.Done()
		close(joined)
		return reach.Snapshot{}, ctx.Err()
	}})
	c.Start(t.Context())
	job, err := c.Begin(t.Context(), MinDurationSeconds)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("owner work did not begin")
	}
	if err := c.Stop(t.Context(), job.ID); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-joined:
	default:
		t.Fatal("root closed before its observation owner joined")
	}
	if c.InternetPaused() {
		t.Fatal("root close retained the temporary restriction")
	}
	snapshot, err := c.Snapshot(t.Context(), "en")
	if err != nil || snapshot.Available || snapshot.Current.State != "canceled" {
		t.Fatal("root close lost truthful canceled state", snapshot, err)
	}
}

func TestControllerRefusesInvalidDurationsAndUnknownStopsWithoutOwnerWork(t *testing.T) {
	c := drillFixture(t)
	for _, seconds := range []int{-1, 0, MinDurationSeconds - 1, MaxDurationSeconds + 1} {
		if _, err := c.Begin(t.Context(), seconds); !errors.Is(err, ErrDuration) {
			t.Fatal("invalid duration admitted", seconds, err)
		}
	}
	if err := c.Stop(t.Context(), "not-an-admitted-id"); !errors.Is(err, ErrNotFound) {
		t.Fatal("unknown stop accepted", err)
	}
}

func TestControllerDoesNotCountAnAnswerFirstObservedAfterExpiry(t *testing.T) {
	var c *Controller
	c = New(Options{ActiveInternet: func() int { return 0 }, Reach: func(context.Context) (reach.Snapshot, error) {
		now := time.Now().Unix()
		value := reach.Snapshot{State: reach.Unknown, Coverage: reach.Coverage{LAN: true}, ObservedAt: now, ValidUntil: now + 60}
		if !c.InternetPaused() {
			value.Evidence = []reach.Evidence{{Target: "post-expiry-answer", Source: reach.Contact, Scope: reach.ScopeLAN, Transport: reach.LANStream, Answered: true, At: now}}
		}
		return value, nil
	}})
	c.Start(t.Context())
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.Begin(t.Context(), MinDurationSeconds); err != nil {
		t.Fatal(err)
	}
	finished := waitDrill(t, c, "completed")
	if len(finished.After.Evidence) != 1 || len(finished.Answered) != 0 {
		t.Fatal("an answer after expiry was reported as observed during the restriction", finished)
	}
}

func TestExpiryReleasesPolicyWhileDelayedFinalReportStillOwnsAdmission(t *testing.T) {
	var c *Controller
	var calls atomic.Int32
	finalEntered, finalJoined := make(chan struct{}), make(chan struct{})
	c = New(Options{ActiveInternet: func() int { return 0 }, Reach: func(ctx context.Context) (reach.Snapshot, error) {
		if calls.Add(1) > 1 && !c.InternetPaused() {
			close(finalEntered)
			<-ctx.Done()
			close(finalJoined)
			return reach.Snapshot{}, ctx.Err()
		}
		now := time.Now().Unix()
		return reach.Snapshot{State: reach.Unknown, ObservedAt: now, ValidUntil: now + 60}, nil
	}})
	c.Start(t.Context())
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.Begin(t.Context(), MinDurationSeconds); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finalEntered:
	case <-time.After(8 * time.Second):
		t.Fatal("final report did not begin after expiry")
	}
	if c.InternetPaused() {
		t.Fatal("delayed report prolonged the policy restriction")
	}
	if _, err := c.Begin(t.Context(), MinDurationSeconds); !errors.Is(err, ErrBusy) {
		t.Fatal("new work bypassed an unjoined report owner", err)
	}
	if snapshot, err := c.Snapshot(t.Context(), "en"); err != nil || snapshot.Current.State != "stopping" {
		t.Fatal("delayed final work was presented as joined", snapshot, err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finalJoined:
	default:
		t.Fatal("close did not join delayed report work")
	}
}

func TestWorkerPanicClearsItsRestrictionAndRetainsSelectedCopy(t *testing.T) {
	var panicOnce atomic.Bool
	panicOnce.Store(true)
	c := New(Options{ActiveInternet: func() int { return 0 }, Refresh: func() {
		if panicOnce.Swap(false) {
			panic("private drill failure 70193")
		}
	}, Reach: func(context.Context) (reach.Snapshot, error) {
		now := time.Now().Unix()
		return reach.Snapshot{State: reach.Unknown, ObservedAt: now, ValidUntil: now + 60}, nil
	}})
	c.Start(t.Context())
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.Begin(t.Context(), MinDurationSeconds); err != nil {
		t.Fatal(err)
	}
	failed := waitDrill(t, c, "failed")
	localized, err := c.Snapshot(t.Context(), "bn")
	if err != nil || c.InternetPaused() || strings.Contains(failed.Error, "70193") || failed.Error == localized.Current.Error {
		t.Fatal("panic leaked data, retained policy or lost locale binding", failed, err)
	}
	job, err := c.Begin(t.Context(), MinDurationSeconds)
	if err != nil {
		t.Fatal("panic kept admission busy", err)
	}
	if err := c.Stop(t.Context(), job.ID); err != nil {
		t.Fatal(err)
	}
}
