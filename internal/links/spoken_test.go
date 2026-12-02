package links

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
)

type spokenSmokeBook struct{ *relaySmokeBook }

func (*spokenSmokeBook) IncomingAllowed(string) bool { return false }

// One real three-host WAN-class TCP smoke, with the exact signature/source
// scheduler receipts and original deadlines/quotas. No peer-to-peer invite
// socket, plaintext lighthouse body, saved contact or human trust is required.
func TestSpokenLighthouseSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	ip := localOffLinkIPv4(t).String()
	r, a, b := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	books := map[*Service]*spokenSmokeBook{}
	for _, s := range []*Service{r, a, b} {
		book, err := addressbook.Open(ctx, filepath.Join(t.TempDir(), "book.db"), s.opts.Identity)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = book.Close() })
		books[s] = &spokenSmokeBook{&relaySmokeBook{book}}
		s.opts.Records = books[s]
		s.opts.AllowWAN = func() bool { return true }
		s.opts.AllowOutbound = func() bool { return false }
		if s == r {
			s.listenForTest = []ma.Multiaddr{ma.StringCast(fmt.Sprintf("/ip4/%s/tcp/0", ip))}
		}
	}
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(ctx, lighthouse.Rendezvous, true); err != nil {
		t.Fatal(err)
	}
	r.opts.Lighthouse = permission
	for _, s := range []*Service{r, a, b} {
		startTestService(t, s)
	}
	wait := func(label string, check func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for !check() {
			if time.Now().After(deadline) {
				t.Fatal(label)
			}
			time.Sleep(time.Millisecond)
		}
	}
	var serverWire []byte
	wait("current signed rendezvous", func() bool {
		serverWire, _ = r.LocalRecord(ctx)
		record, err := addressbook.Verify(serverWire, time.Now())
		return err == nil && slices.Contains(record.Roles, lighthouse.Rendezvous)
	})
	for _, s := range []*Service{a, b} {
		if _, err := books[s].Import(ctx, serverWire, time.Now()); err != nil {
			t.Fatal(err)
		}
		info, _, _, err := recordIntroduction(serverWire, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		receipt, err := books[s].Book.ReserveDial(ctx, serverWire, time.Now())
		if err != nil || !receipt.Granted() {
			t.Fatal("real reserved source", err)
		}
		if err := s.introduceWithRecord(ctx, s.scope, info, false, serverWire, receipt); err != nil {
			t.Fatal(err)
		}
	}
	public := r.opts.Identity.NostrPublicKey().Hex()
	for _, wrong := range []bool{true, false} {
		offer, err := a.OfferSpoken(ctx, public)
		if err != nil {
			t.Fatal("offer", err)
		}
		phrase := offer.Text
		if wrong {
			parts := strings.Fields(phrase)
			if parts[2] == "abandon" {
				parts[2] = "ability"
			} else {
				parts[2] = "abandon"
			}
			phrase = strings.Join(parts, " ")
		}
		wire, err := b.JoinSpoken(ctx, public, phrase)
		if wrong {
			if err == nil || len(wire) != 0 {
				t.Fatal("wrong spoken word revealed invite")
			}
		} else {
			if err != nil {
				t.Fatal("join", err)
			}
			current, _ := a.LocalRecord(ctx)
			if !bytes.Equal(wire, current) {
				t.Fatal("not the original signed invitation")
			}
		}
		wait("one-attempt room retired", func() bool {
			a.scope.spoken.mu.Lock()
			offering := a.scope.spoken.offering
			a.scope.spoken.mu.Unlock()
			r.scope.spoken.mu.Lock()
			count := len(r.scope.spoken.rooms)
			r.scope.spoken.mu.Unlock()
			return !offering && count == 0
		})
	}
	for _, s := range []*Service{r, a, b} {
		contacts, err := books[s].Contacts(ctx)
		if err != nil || len(contacts) != 0 {
			t.Fatal("PAKE saved or verified a human", err)
		}
	}
	if len(a.scope.h.Network().ConnsToPeer(b.scope.localID)) != 0 {
		t.Fatal("invitation bypassed lighthouse")
	}
	if _, err := invite.NormalizeWords("not a valid spoken invitation"); err == nil {
		t.Fatal("invalid phrase accepted")
	}
	// A pending human wait remains part of the real Run and is joined on
	// cancellation. No detached invitation survives a local stop.
	if _, err := a.OfferSpoken(ctx, public); err != nil {
		t.Fatal("pending offer", err)
	}
	if err := a.CancelSpoken(ctx); err != nil {
		t.Fatal("joined cancellation", err)
	}
	wait("cancelled room immediately retired", func() bool {
		r.scope.spoken.mu.Lock()
		defer r.scope.spoken.mu.Unlock()
		return len(r.scope.spoken.rooms) == 0
	})
}

func TestSpokenBudgetWindowSmoke(t *testing.T) {
	var budget exchangeBudget
	id := testIdentity(t).PeerID()
	now := time.Now()
	if !budget.request(id, now) || !budget.spend(id, now, true, 128<<10, 0) {
		t.Fatal("first window")
	}
	if !budget.resume(id, now) || budget.spend(id, now, true, 1, 0) {
		t.Fatal("resume replenished spent bytes")
	}
	later := now.Add(61 * time.Second)
	if budget.spend(id, later, true, 1, 0) {
		t.Fatal("stale allowance used")
	}
	if !budget.resume(id, later) || !budget.spend(id, later, true, 1, 0) {
		t.Fatal("bounded stream could not reserve next window")
	}
	for i := 0; i < 3; i++ {
		if !budget.request(id, later) {
			t.Fatal("unchanged current window quota")
		}
	}
	if budget.request(id, later) {
		t.Fatal("resumption widened request quota")
	}
}

func TestSpokenForegroundAllowanceSmoke(t *testing.T) {
	var budget exchangeBudget
	now := time.Now()
	id := testIdentity(t).PeerID()
	for i := 0; i < 3; i++ {
		if !budget.backgroundRequest(id, now) {
			t.Fatal("background allocation")
		}
	}
	if budget.backgroundRequest(id, now) {
		t.Fatal("automatic refresh consumed explicit action slot")
	}
	if !budget.request(id, now) || budget.request(id, now) {
		t.Fatal("shared foreground ceiling changed")
	}
	for peerIndex := 0; peerIndex < 4; peerIndex++ {
		other := testIdentity(t).PeerID()
		for budget.backgroundRequest(other, now) {
		}
	}
	budget.mu.Lock()
	used := budget.global.requests
	budget.mu.Unlock()
	if used != 12 {
		t.Fatal("global background allocation", used)
	}
	for i := 0; i < 4; i++ {
		if !budget.request(testIdentity(t).PeerID(), now) {
			t.Fatal("global explicit action allowance")
		}
	}
	if budget.request(testIdentity(t).PeerID(), now) {
		t.Fatal("global ceiling widened")
	}
}
