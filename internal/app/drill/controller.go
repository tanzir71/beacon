// Package drill owns one temporary practice restriction within the app root.
// It starts no service, opens no connection and never changes saved settings.
package drill

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/reach"
)

// A drill is deliberately short and holds only bounded observation snapshots.
const (
	MinDurationSeconds = 5
	MaxDurationSeconds = 10 * 60
	MaxReportEvidence  = policy.MaxPeers * 4
	Scope              = "internet_delivery"
)

var (
	// ErrUnavailable refuses work without a configured, live application root.
	ErrUnavailable = i18n.Errorf("drill.errorUnavailable")
	// ErrBusy retains the one operation until all of its report work joins.
	ErrBusy = i18n.Errorf("drill.errorBusy")
	// ErrNotFound refuses a stop for anything except the current operation.
	ErrNotFound = i18n.Errorf("drill.errorNotFound")
	// ErrDuration rejects values outside the shared practice-duration bounds.
	ErrDuration = i18n.Errorf("drill.errorDuration", MinDurationSeconds, MaxDurationSeconds)
	errReport   = i18n.Errorf("drill.errorReport")
	errWorker   = i18n.Errorf("drill.errorWorker")
	errUnjoined = i18n.Errorf("drill.errorUnjoined")
)

// Options supplies existing owners' bounded local reads. Reach must honor its
// context; Refresh must do no I/O. ActiveInternet includes retiring I/O owners.
type Options struct {
	ActiveInternet func() int
	// ActivePeerInternet counts direct wider-network scopes, including retiring
	// handshakes. It shares the ordinary cap, not the four-source WSS cap.
	ActivePeerInternet func() int
	// PeerConnectionLimit is the capacity still held by the actual native owner,
	// including a draining lighthouse profile. Nil preserves the ordinary limit.
	PeerConnectionLimit func() int
	Reach               func(context.Context) (reach.Snapshot, error)
	Refresh             func()
}

// Status records an actual session and observations, never inferred WAN reach.
// Answered includes only fresh positive observations made during this drill.
type Status struct {
	ID              string           `json:"id"`
	Scope           string           `json:"scope"`
	State           string           `json:"state"`
	DurationSeconds int              `json:"duration_seconds"`
	StartedAt       int64            `json:"started_at"`
	ExpiresAt       int64            `json:"expires_at"`
	EndedAt         int64            `json:"ended_at"`
	Remaining       int              `json:"remaining_seconds"`
	InternetBefore  int              `json:"internet_before"`
	Before          reach.Snapshot   `json:"before"`
	After           reach.Snapshot   `json:"after"`
	Answered        []reach.Evidence `json:"answered"`
	Error           string           `json:"error,omitempty"`
	diagnostic      error
}

// Snapshot is a private read; it performs no owner work or network probing.
type Snapshot struct {
	Scope              string  `json:"scope"`
	Available          bool    `json:"available"`
	MinDurationSeconds int     `json:"min_duration_seconds"`
	MaxDurationSeconds int     `json:"max_duration_seconds"`
	MaxReportEvidence  int     `json:"max_report_evidence"`
	Current            *Status `json:"current,omitempty"`
}

// Controller is an operation owner, not a fifth supervised service. The atomic
// deadline makes transport admission expire even if final report work is delayed.
type Controller struct {
	options  Options
	deadline atomic.Pointer[time.Time]
	mu       sync.Mutex
	ctx      context.Context
	closing  bool
	busy     bool
	last     *Status
	cancel   context.CancelFunc
	workers  sync.WaitGroup
}

// New performs no owner callbacks, filesystem/network I/O or background work.
func New(options Options) *Controller { return &Controller{options: options} }

// Start binds future operations to the app root without starting an idle worker.
func (c *Controller) Start(ctx context.Context) {
	if c != nil {
		c.mu.Lock()
		if c.ctx == nil && !c.closing {
			c.ctx = ctx
		}
		c.mu.Unlock()
	}
}

// InternetPaused is a local predicate used by both dispatch and guarded dialing.
func (c *Controller) InternetPaused() bool {
	if c == nil {
		return false
	}
	deadline := c.deadline.Load()
	return deadline != nil && time.Now().Before(*deadline)
}

func (c *Controller) available() bool {
	return c.ctx != nil && c.ctx.Err() == nil && !c.closing && c.options.ActiveInternet != nil && c.options.Reach != nil
}

func (c *Controller) activeInternet() (int, bool) {
	wss, direct := c.options.ActiveInternet(), 0
	if c.options.ActivePeerInternet != nil {
		direct = c.options.ActivePeerInternet()
	}
	limits := policy.Internet()
	ceiling := limits.OrdinaryConnections
	if c.options.PeerConnectionLimit != nil {
		ceiling = c.options.PeerConnectionLimit()
	}
	// A backend can own a pending attempt before it acquires shared socket
	// capacity. Validate each owner ceiling; ConnectionBudget separately caps
	// actual admitted sockets across both families at OrdinaryConnections.
	return wss + direct, (ceiling == policy.MaxConnections || ceiling == policy.LighthouseConnections) && wss >= 0 && wss <= limits.InternetConnections && direct >= 0 && direct <= ceiling
}

// Begin admits detached root work. The caller's cancellation cannot end a drill
// already admitted; Stop, automatic expiry and root shutdown own its lifetime.
func (c *Controller) Begin(ctx context.Context, seconds int) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	if seconds < MinDurationSeconds || seconds > MaxDurationSeconds {
		return Status{}, ErrDuration
	}
	if c == nil {
		return Status{}, ErrUnavailable
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.available() {
		return Status{}, ErrUnavailable
	}
	if c.busy {
		return Status{}, ErrBusy
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return Status{}, err
	}
	job := Status{ID: hex.EncodeToString(token[:]), Scope: Scope, State: "preparing", DurationSeconds: seconds, Answered: []reach.Evidence{}}
	jobCtx, cancel := context.WithCancel(c.ctx)
	c.last, c.busy, c.cancel = &job, true, cancel
	c.workers.Add(1)
	go c.run(jobCtx, cancel)
	return cloneStatus(job), nil
}

// Stop is idempotent for this exact job, including after its terminal result.
func (c *Controller) Stop(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c == nil {
		return ErrUnavailable
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil || id != c.last.ID {
		return ErrNotFound
	}
	if c.busy {
		c.last.State = "stopping"
		c.cancel()
	}
	return nil
}

// Snapshot returns independent copies and selects diagnostic copy at read time.
func (c *Controller) Snapshot(ctx context.Context, language string) (Snapshot, error) {
	result := Snapshot{Scope: Scope, MinDurationSeconds: MinDurationSeconds, MaxDurationSeconds: MaxDurationSeconds, MaxReportEvidence: MaxReportEvidence}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if c == nil {
		return result, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	result.Available = c.available()
	if c.last != nil {
		current := cloneStatus(*c.last)
		if deadline := c.deadline.Load(); deadline != nil && c.busy {
			remaining := time.Until(*deadline)
			if remaining > 0 {
				current.Remaining = int((remaining + time.Second - 1) / time.Second)
			} else {
				current.State = "stopping"
			}
		}
		if current.diagnostic != nil {
			if errors.Is(current.diagnostic, context.Canceled) {
				current.Error = i18n.Text(language, "drill.canceled")
			} else {
				current.Error = i18n.ErrorText(language, current.diagnostic)
			}
		}
		result.Current = &current
	}
	return result, nil
}

// Close retains admission until all callbacks and report work have joined.
func (c *Controller) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	c.closing = true
	if c.cancel != nil {
		c.last.State = "stopping"
		c.cancel()
	}
	c.mu.Unlock()
	c.workers.Wait()
	return nil
}

func cloneReach(value reach.Snapshot) reach.Snapshot {
	value.Evidence = append([]reach.Evidence{}, value.Evidence...)
	return value
}

func cloneStatus(value Status) Status {
	value.Before, value.After = cloneReach(value.Before), cloneReach(value.After)
	value.Answered = append([]reach.Evidence{}, value.Answered...)
	return value
}

func (c *Controller) capture(ctx context.Context) (reach.Snapshot, error) {
	value, err := c.options.Reach(ctx)
	if err != nil {
		return reach.Snapshot{}, err
	}
	if len(value.Evidence) > MaxReportEvidence || value.ObservedAt <= 0 || value.ValidUntil < value.ObservedAt || value.ValidUntil-value.ObservedAt > int64(reach.FreshFor/time.Second) || value.ValidUntil < time.Now().Unix() {
		return reach.Snapshot{}, errReport
	}
	return cloneReach(value), nil
}

func (c *Controller) refresh() {
	if c.options.Refresh != nil {
		c.options.Refresh()
	}
}

func (c *Controller) run(ctx context.Context, cancel context.CancelFunc) {
	defer c.workers.Done()
	defer cancel()
	var runErr error
	defer func() {
		if recover() != nil {
			runErr = errWorker
		}
		c.deadline.Store(nil)
		func() {
			defer func() {
				if recover() != nil {
					runErr = errWorker
				}
			}()
			c.refresh()
		}()
		c.mu.Lock()
		defer c.mu.Unlock()
		c.last.State, c.last.EndedAt = "completed", time.Now().Unix()
		if runErr != nil {
			c.last.State = "failed"
		}
		if ctx.Err() != nil || errors.Is(runErr, context.Canceled) {
			c.last.State = "canceled"
		}
		c.last.diagnostic, c.cancel, c.busy = runErr, nil, false
	}()
	before, err := c.capture(ctx)
	if err != nil {
		runErr = err
		return
	}
	active, valid := c.activeInternet()
	if !valid {
		runErr = errReport
		return
	}
	started := time.Now()
	c.mu.Lock()
	deadline := started.Add(time.Duration(c.last.DurationSeconds) * time.Second)
	c.last.Before, c.last.InternetBefore = before, active
	c.last.StartedAt, c.last.ExpiresAt = started.Unix(), deadline.Unix()
	c.mu.Unlock()
	c.deadline.Store(&deadline)
	c.refresh()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	joined := false
	var during []reach.Evidence
	sampleAt := started.Add(time.Second)
	for {
		if ctx.Err() != nil {
			runErr = ctx.Err()
			return
		}
		if !time.Now().Before(deadline) {
			break
		}
		active, valid := c.activeInternet()
		if !valid {
			runErr = errReport
			return
		}
		if !joined && active == 0 {
			joined = true
			c.mu.Lock()
			if c.last.State != "stopping" {
				c.last.State = "running"
			}
			c.mu.Unlock()
		}
		if joined && !time.Now().Before(sampleAt) {
			sampleContext, stop := context.WithDeadline(ctx, deadline)
			sample, sampleErr := c.capture(sampleContext)
			stop()
			observed := time.Now()
			if !observed.Before(deadline) {
				break
			}
			if sampleErr != nil {
				runErr = sampleErr
				return
			}
			// Keep one bounded, actual in-drill frame, not an accumulating
			// history. A later response after expiry cannot enter this set.
			during = sample.Evidence
			sampleAt = observed.Add(time.Second)
		}
		select {
		case <-ctx.Done():
			runErr = ctx.Err()
			return
		case <-timer.C:
		case <-tick.C:
		}
	}
	if !joined {
		runErr = errUnjoined
		return
	}
	after, err := c.capture(ctx)
	if err != nil {
		runErr = err
		return
	}
	var answered []reach.Evidence
	ended := time.Now().Unix()
	type evidenceKey struct {
		target    string
		source    reach.Source
		scope     reach.Scope
		transport reach.Transport
	}
	key := func(evidence reach.Evidence) evidenceKey {
		return evidenceKey{evidence.Target, evidence.Source, evidence.Scope, evidence.Transport}
	}
	stillAnswered := make(map[evidenceKey]bool, len(after.Evidence))
	for _, evidence := range after.Evidence {
		stillAnswered[key(evidence)] = evidence.Answered && evidence.At <= ended && ended-evidence.At <= int64(reach.FreshFor/time.Second)
	}
	for _, evidence := range during {
		if evidence.Answered && evidence.At > started.Unix() && evidence.At <= ended && ended-evidence.At <= int64(reach.FreshFor/time.Second) && stillAnswered[key(evidence)] {
			answered = append(answered, evidence)
		}
	}
	c.mu.Lock()
	c.last.After, c.last.Answered = after, answered
	c.mu.Unlock()
}
