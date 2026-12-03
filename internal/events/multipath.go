package events

import (
	"bytes"
	"context"
	"errors"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// MaxDeliveryPaths bounds logical delivery lanes, not endpoints or connections.
// Endpoint selection/admission remains owned by each policy-enforcing transport.
const MaxDeliveryPaths = 4

// MaxPathHistory retains a bounded recent tail while cumulative counters retain
// every outcome, including unavailable offers over a long offline period.
const MaxPathHistory = 16

// PathKind identifies a stable logical lane across endpoint/list changes.
type PathKind string

// Logical paths separate family and mailbox-only admission without naming an
// endpoint. Endpoint fan-out and its limits remain transport responsibilities.
const (
	PathBeacon          PathKind = "beacon"
	PathInternet        PathKind = "internet"
	PathBeaconMailbox   PathKind = "beacon-mailbox"
	PathInternetMailbox PathKind = "internet-mailbox"
	// PathBundle is explicit offline arrival evidence, never a live offer lane.
	PathBundle PathKind = "bundle"
	// PathComputer is a commit between identities held on this computer. It
	// never authorizes a peer socket or borrows an internet/Beacon path label.
	PathComputer PathKind = "computer"
)

func (kind PathKind) policy() (family string, mailbox bool) {
	switch kind {
	case PathComputer:
		return "computer", false
	case PathBeacon, PathBundle:
		return "beacon", false
	case PathInternet:
		return "internet", false
	case PathBeaconMailbox:
		return "beacon", true
	case PathInternetMailbox:
		return "internet", true
	default:
		return "", false
	}
}

// DeliveryResult distinguishes transport acceptance from recipient persistence.
// Acknowledged may be true only after the recipient validates and commits the
// event; Accepted alone never promotes a message to Delivered or In mailbox.
type DeliveryResult struct {
	Accepted, Acknowledged bool
	// Retained must come from the exact currently authorized mailbox contacted
	// by this callback. Events independently verifies its SDK-signed binding to
	// this recipient/envelope before keeping a private storage commitment.
	Retained *policy.MailboxAcceptance
	// Private proof of a matching OK from this Run's guarded WSS client. Only
	// terminal controls may retire on it; it never proves recipient delivery.
	internetAccepted bool
}

// DeliveryPath must enforce its current policy, source and budgets at actual I/O.
// The callback owns no caller bytes: each offer receives an independent copy.
type DeliveryPath struct {
	Kind    PathKind
	Deliver func(context.Context, string, []byte) (DeliveryResult, error)
}

// PathOutcome is encrypted private sender evidence, not a transport I/O counter.
// Offers counts callback offers, including an unavailable path. Times are Unix
// milliseconds; interrupted offers have no invented completion time.
type PathOutcome struct {
	Kind       PathKind      `json:"kind"`
	Status     string        `json:"status"`
	Offers     uint64        `json:"offers"`
	StartedAt  int64         `json:"started_at"`
	FinishedAt int64         `json:"finished_at,omitempty"`
	Outcomes   OutcomeCounts `json:"outcomes"`
	Recent     []PathAttempt `json:"recent"`
}

// OutcomeCounts preserves every completed result without an unbounded journal.
type OutcomeCounts struct {
	Delivered   uint64 `json:"delivered"`
	Accepted    uint64 `json:"accepted"`
	Failed      uint64 `json:"failed"`
	Unavailable uint64 `json:"unavailable"`
	Interrupted uint64 `json:"interrupted"`
}

// PathAttempt is a recent claimed offer and its independently recorded result.
type PathAttempt struct {
	Offer      uint64 `json:"offer"`
	Status     string `json:"status"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at,omitempty"`
}

func (value *PathOutcome) complete(status string, at int64) {
	value.Status = status
	if status == "interrupted" {
		value.FinishedAt = 0
		value.Outcomes.Interrupted++
	} else {
		value.FinishedAt = max(at, value.StartedAt)
	}
	switch status {
	case "delivered":
		value.Outcomes.Delivered++
	case "accepted":
		value.Outcomes.Accepted++
	case "failed":
		value.Outcomes.Failed++
	case "unavailable":
		value.Outcomes.Unavailable++
	}
	last := &value.Recent[len(value.Recent)-1]
	last.Status, last.FinishedAt = value.Status, value.FinishedAt
}

// ErrDeliveryPaths refuses a malformed/ambiguous source set before any callback.
var ErrDeliveryPaths = i18n.Errorf("message.errorDeliveryPaths")

func validPathEvidence(m Message) bool {
	if len(m.Paths) > MaxDeliveryPaths || !validReceipts(m) {
		return false
	}
	foundFirst := false
	for _, receipt := range m.Receipts {
		if receipt.Kind == m.FirstPath {
			family, _ := receipt.Kind.policy()
			foundFirst = m.Path == family
		}
	}
	for index, value := range m.Paths {
		family, _ := value.Kind.policy()
		if family == "" || index > 0 && value.Kind <= m.Paths[index-1].Kind || value.Offers == 0 || value.StartedAt <= 0 {
			return false
		}
		switch value.Status {
		case "attempting", "interrupted":
			if value.FinishedAt != 0 {
				return false
			}
		case "accepted", "delivered", "failed", "unavailable":
			if value.FinishedAt < value.StartedAt {
				return false
			}
		default:
			return false
		}
		if len(value.Recent) == 0 || len(value.Recent) > MaxPathHistory {
			return false
		}
		if uint64(len(value.Recent)) != min(value.Offers, uint64(MaxPathHistory)) {
			return false
		}
		firstOffer := value.Offers - uint64(len(value.Recent)) + 1
		recentCounts := make(map[string]uint64, 5)
		for position, attempt := range value.Recent {
			if attempt.Offer != firstOffer+uint64(position) || attempt.StartedAt <= 0 || position < len(value.Recent)-1 && attempt.Status == "attempting" {
				return false
			}
			if attempt.Status != "attempting" {
				recentCounts[attempt.Status]++
			}
			switch attempt.Status {
			case "attempting", "interrupted":
				if attempt.FinishedAt != 0 {
					return false
				}
			case "accepted", "delivered", "failed", "unavailable":
				if attempt.FinishedAt < attempt.StartedAt {
					return false
				}
			default:
				return false
			}
		}
		for status, count := range map[string]uint64{"delivered": value.Outcomes.Delivered, "accepted": value.Outcomes.Accepted, "failed": value.Outcomes.Failed, "unavailable": value.Outcomes.Unavailable, "interrupted": value.Outcomes.Interrupted} {
			if recentCounts[status] > count {
				return false
			}
		}
		last := value.Recent[len(value.Recent)-1]
		if last.Offer != value.Offers || last.Status != value.Status || last.StartedAt != value.StartedAt || last.FinishedAt != value.FinishedAt {
			return false
		}
		remaining := value.Offers
		for _, count := range []uint64{value.Outcomes.Delivered, value.Outcomes.Accepted, value.Outcomes.Failed, value.Outcomes.Unavailable, value.Outcomes.Interrupted} {
			if count > remaining {
				return false
			}
			remaining -= count
		}
		if value.Status == "attempting" && remaining != 1 || value.Status != "attempting" && remaining != 0 {
			return false
		}
		if value.Outcomes.Delivered > 0 && m.Status != "delivered" {
			return false
		}
		if value.Kind == m.FirstPath {
			foundFirst = foundFirst || value.Status == "delivered" && m.Path == family
		}
	}
	if len(m.Paths) > 0 && m.Status == "delivered" && m.FirstPath == "" {
		return false
	}
	return m.FirstPath == "" || foundFirst && m.Status == "delivered"
}

func (s *Service) deliveryPaths(ctx context.Context, peer string) ([]DeliveryPath, error) {
	if path, known, err := s.computerPath(ctx, peer); err != nil {
		return nil, err
	} else if known {
		return []DeliveryPath{path}, nil
	}
	var paths []DeliveryPath
	if s.options.Paths != nil {
		var err error
		paths, err = s.options.Paths(ctx, peer)
		if errors.Is(err, ErrNoPath) {
			paths, err = nil, nil
		}
		if err != nil {
			return nil, err
		}
	} else if s.options.Deliver != nil {
		paths = []DeliveryPath{{Kind: PathBeacon, Deliver: func(ctx context.Context, peer string, payload []byte) (DeliveryResult, error) {
			err := s.options.Deliver(ctx, peer, payload)
			return DeliveryResult{Acknowledged: err == nil}, err
		}}}
	}
	if s.internet != nil && s.internet.options.Transport.Supported() {
		paths = append([]DeliveryPath(nil), paths...)
		index := slices.IndexFunc(paths, func(path DeliveryPath) bool { return path.Kind == PathInternet })
		if index >= 0 && paths[index].Deliver != nil {
			paths[index].Deliver = combineInternetDelivery(paths[index].Deliver, s.internet.publish)
		} else {
			paths = append(paths, DeliveryPath{Kind: PathInternet, Deliver: s.internet.publish})
		}
	}
	if len(paths) > MaxDeliveryPaths {
		return nil, ErrDeliveryPaths
	}
	seen := make(map[PathKind]bool, len(paths))
	for _, path := range paths {
		family, _ := path.Kind.policy()
		if family == "" || path.Kind == PathBundle || path.Kind == PathComputer || seen[path.Kind] || path.Deliver == nil {
			return nil, ErrDeliveryPaths
		}
		seen[path.Kind] = true
	}
	policy := s.currentDeliveryPolicy()
	if !policy.Valid() {
		return nil, ErrDeliveryPaths
	}
	selected := make([]DeliveryPath, 0, len(paths))
	for _, path := range paths {
		family, mailbox := path.Kind.policy()
		if policy.Allows(family, mailbox) {
			selected = append(selected, path)
		}
	}
	slices.SortFunc(selected, func(a, b DeliveryPath) int {
		if a.Kind < b.Kind {
			return -1
		}
		if a.Kind > b.Kind {
			return 1
		}
		return 0
	})
	return selected, nil
}

func (s *Service) savePathEvidence(ctx context.Context, a *invocation, m Message, attempts int, next time.Time) error {
	a.evidence.Lock()
	defer a.evidence.Unlock()
	// A recipient control event can commit while callbacks are still in flight.
	// Merge authenticated facts into every later callback snapshot under the same
	// short lock as receiveReceipt; never hold this lock across transport I/O.
	var stored string
	if err := a.db.QueryRowContext(ctx, "SELECT record FROM messages WHERE id=?", m.ID).Scan(&stored); err != nil {
		return err
	}
	current, err := s.decrypt(ctx, m.ID, stored)
	if err != nil {
		return err
	}
	m.Receipts = current.Receipts
	m.Mailboxes = mergeMailboxFacts(current.Mailboxes, m.Mailboxes)
	if current.Status == "delivered" && (m.Status != "delivered" || current.ConfirmedAt == 0 || m.ConfirmedAt == 0 || current.ConfirmedAt <= m.ConfirmedAt) {
		m.Status, m.Path, m.FirstPath, m.ConfirmedAt = current.Status, current.Path, current.FirstPath, current.ConfirmedAt
	}
	encoded, err := s.encrypt(ctx, m)
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx, "UPDATE messages SET status=?,record=?,attempts=?,next=? WHERE id=?", m.Status, encoded, attempts, next.UnixMilli(), m.ID)
	return err
}

type pathResult struct {
	kind     PathKind
	result   DeliveryResult
	err      error
	at       time.Time
	progress bool
}

// Both user and receipt dispatch share copying, panic containment and joining.
func startPathOffers(ctx context.Context, paths []DeliveryPath, peer string, payload []byte, progress ...bool) (<-chan pathResult, func()) {
	reportProgress := len(progress) > 0 && progress[0]
	capacity := len(paths)
	if reportProgress {
		capacity *= 2 // One first-proof report plus one joined final result per lane.
	}
	results := make(chan pathResult, capacity)
	start := make(chan struct{})
	var workers sync.WaitGroup
	for _, path := range paths {
		workers.Add(1)
		go func(path DeliveryPath) {
			defer workers.Done()
			value := pathResult{kind: path.Kind}
			defer func() {
				if recover() != nil {
					value.result = DeliveryResult{}
					value.err = ErrDeliveryPaths
				}
				value.at = time.Now()
				results <- value
			}()
			<-start
			offerCtx := context.WithValue(ctx, pathProgressKey{}, nil)
			if reportProgress {
				var first sync.Once
				offerCtx = context.WithValue(ctx, pathProgressKey{}, func() {
					first.Do(func() {
						results <- pathResult{kind: path.Kind, result: DeliveryResult{Acknowledged: true}, at: time.Now(), progress: true}
					})
				})
			}
			value.result, value.err = path.Deliver(offerCtx, peer, bytes.Clone(payload))
			if value.result.Retained != nil {
				owned := *value.result.Retained
				owned.Proof = bytes.Clone(owned.Proof)
				value.result.Retained = &owned
			}
		}(path)
	}
	close(start)
	return results, workers.Wait
}

func (s *Service) offerPaths(ctx context.Context, a *invocation, m Message, peer string, payload []byte, attempts int) error {
	attemptCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	attemptCtx = context.WithValue(attemptCtx, internetOriginalOfferKey{}, true)
	attemptCtx = context.WithValue(attemptCtx, originalOfferIDKey{}, m.ID)
	paths, err := s.deliveryPaths(attemptCtx, peer)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	now := time.Now()
	// An outstanding signed commitment has already funded this mailbox lane.
	// Keep trying other lanes without reoffering the same retained copy every
	// four seconds and exhausting the server's unchanged request allowance.
	paths = slices.DeleteFunc(paths, func(path DeliveryPath) bool { return hasLiveMailbox(m, path.Kind, now) })
	if len(paths) == 0 || attemptCtx.Err() != nil {
		return s.savePathEvidence(ctx, a, m, attempts, now.Add(4*time.Second))
	}
	for _, path := range paths {
		index := slices.IndexFunc(m.Paths, func(value PathOutcome) bool { return value.Kind == path.Kind })
		if index < 0 {
			m.Paths = append(m.Paths, PathOutcome{Kind: path.Kind})
			index = len(m.Paths) - 1
		}
		value := &m.Paths[index]
		if value.Offers == math.MaxUint64 {
			return ErrStore
		}
		value.Offers++
		value.StartedAt = max(now.UnixMilli(), value.StartedAt)
		value.FinishedAt = 0
		value.Status = "attempting"
		value.Recent = append(value.Recent, PathAttempt{Offer: value.Offers, StartedAt: value.StartedAt, Status: "attempting"})
		if len(value.Recent) > MaxPathHistory {
			value.Recent = slices.Clone(value.Recent[len(value.Recent)-MaxPathHistory:])
		}
	}
	slices.SortFunc(m.Paths, func(a, b PathOutcome) int {
		if a.Kind < b.Kind {
			return -1
		}
		if a.Kind > b.Kind {
			return 1
		}
		return 0
	})
	// Commit every selected offer before releasing any callback. A crash can
	// leave an interrupted offer, never an unrecorded send or fabricated ACK.
	if err := s.savePathEvidence(ctx, a, m, attempts, now.Add(4*time.Second)); err != nil {
		return err
	}
	results, join := startPathOffers(attemptCtx, paths, peer, payload, true)
	defer join()
	var first time.Time
	allHardFailures := !hasLiveMailbox(m, "", now)
	var saveErr error
	completed := 0
	confirmed := make(map[PathKind]bool, len(paths))
	for completed < len(paths) {
		value := <-results
		if !value.progress {
			completed++
		}
		if confirmed[value.kind] {
			continue // One logical outcome; its slower sub-backend still joined.
		}
		index := slices.IndexFunc(m.Paths, func(path PathOutcome) bool { return path.Kind == value.kind })
		outcome := &m.Paths[index]
		if value.err == nil && value.result.Retained != nil {
			fact, err := s.mailboxOfferFact(value.kind, peer, payload, *value.result.Retained, value.at)
			if err != nil {
				value.err = err
				value.result = DeliveryResult{}
			} else {
				m.Mailboxes = mergeMailboxFacts(m.Mailboxes, []MailboxFact{fact})
				value.result.Accepted = true
			}
		}
		var status string
		switch {
		case value.err == nil && value.result.Acknowledged:
			status = "delivered"
			confirmed[value.kind] = true
			allHardFailures = false
			if first.IsZero() || value.at.Before(first) {
				first = value.at
				m.Status = "delivered"
				m.FirstPath = value.kind
				m.Path, _ = value.kind.policy()
				m.ConfirmedAt = max(value.at.UnixMilli(), int64(1))
			}
		case value.result.Accepted:
			status = "accepted"
			allHardFailures = false
		case errors.Is(value.err, ErrNoPath) || value.err == nil:
			status = "unavailable"
			allHardFailures = false
		default:
			status = "failed"
		}
		outcome.complete(status, value.at.UnixMilli())
		// First confirmed arrival becomes visible while slower offers continue.
		// Reads/writes never hold a SQLite transaction over network waits.
		if ctx.Err() == nil && saveErr == nil {
			saveErr = s.savePathEvidence(ctx, a, m, attempts, now.Add(4*time.Second))
			if saveErr != nil {
				cancel()
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if saveErr != nil {
		return saveErr
	}
	delay := 4 * time.Second
	if m.Status == "delivered" || allHardFailures {
		attempts = min(attempts+1, 16)
		if allHardFailures && attempts >= 16 {
			m.Status = "failed"
		}
		delay = 250 * time.Millisecond << min(attempts-1, 4)
	}
	return s.savePathEvidence(ctx, a, m, attempts, time.Now().Add(delay))
}
