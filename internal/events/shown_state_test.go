package events

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
)

// I11: interleave actual encrypted commits, mailbox proofs, recipient receipts
// and late callback snapshots, then render those stored facts with the shipped
// chat formatter. This is a bounded deterministic smoke, not a fuzz/soak run.
func TestShownStateMatchesStoredState(t *testing.T) {
	owner, recipient := newIdentity(t), newIdentity(t)
	path := filepath.Join(t.TempDir(), "sender.db")
	sender := NewService(Options{Identity: owner, DatabasePath: path})
	stop := start(t, sender)
	receiver := NewService(Options{Identity: recipient, DatabasePath: filepath.Join(t.TempDir(), "recipient.db")})
	start(t, receiver)
	mailbox := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "mailbox.db")})
	start(t, mailbox)
	type viewCase struct {
		Message Message `json:"message"`
		Now     int64   `json:"now"`
		Label   string  `json:"label"`
		Family  string  `json:"family"`
		Mailbox string  `json:"mailbox"`
	}
	var cases []viewCase
	var deliveryWords map[string]string
	if err := json.Unmarshal(i18n.JSONFor("en", "delivery"), &deliveryWords); err != nil {
		t.Fatal(err)
	}
	read := func(id string) (Message, string, []byte) {
		t.Helper()
		a, ctx, release, err := sender.acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		var encoded, indexed string
		var wrapped []byte
		if err := a.db.QueryRowContext(ctx, "SELECT record,status,wrapped FROM messages WHERE id=?", id).Scan(&encoded, &indexed, &wrapped); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(encoded, "state-contract") {
			t.Fatal("message evidence stored in plaintext")
		}
		stored, err := sender.decrypt(ctx, id, encoded)
		if err != nil {
			t.Fatal(err)
		}
		if indexed != stored.Status {
			t.Fatal("retry index disagrees with authenticated record", indexed, stored.Status)
		}
		return stored, indexed, wrapped
	}
	check := func(id, status, family string) {
		t.Helper()
		stored, _, _ := read(id)
		wantStored := status
		if status == "in_mailbox" {
			wantStored = "queued"
		}
		if stored.Status != wantStored {
			t.Fatal("committed state disagrees with independent transition model", stored.Status, wantStored)
		}
		values := messages(t, sender, recipient)
		index := slices.IndexFunc(values, func(m Message) bool { return m.ID == id })
		if index < 0 {
			t.Fatal("committed message missing from presentation")
		}
		view := values[index]
		if view.Status != status || view.Path != family {
			t.Fatal("shown API state disagrees with stored facts", view.Status, view.Path, status, family)
		}
		label := i18n.Text("en", status)
		if status == "in_mailbox" {
			label = deliveryWords["inMailbox"]
		}
		cases = append(cases, viewCase{view, time.Now().UnixMilli(), label, family, view.Mailbox})
		if status == "in_mailbox" {
			// A browser may retain a once-fresh API response beyond its expiry.
			// Check both the owner projection and actual UI expiry boundary.
			expired := sender.mailboxPresentation(stored, time.Unix(view.MailboxExpiresAt, 0))
			if expired.Status != "queued" || expired.Mailbox != "" || expired.Path != "" {
				t.Fatal("expired storage still claimed a current route", expired)
			}
			cases = append(cases, viewCase{view, view.MailboxExpiresAt * 1000, i18n.Text("en", "queued"), "", ""})
		}
	}
	commit := func(value Message) {
		t.Helper()
		a, ctx, release, err := sender.acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		if err := sender.savePathEvidence(ctx, a, value, 1, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	offer := func(value *Message, kind PathKind, outcome string) {
		t.Helper()
		index := slices.IndexFunc(value.Paths, func(path PathOutcome) bool { return path.Kind == kind })
		if index < 0 {
			value.Paths = append(value.Paths, PathOutcome{Kind: kind})
			index = len(value.Paths) - 1
		}
		path := &value.Paths[index]
		path.Offers++
		path.StartedAt, path.FinishedAt, path.Status = time.Now().UnixMilli(), 0, "attempting"
		path.Recent = append(path.Recent, PathAttempt{Offer: path.Offers, Status: "attempting", StartedAt: path.StartedAt})
		path.complete(outcome, time.Now().UnixMilli())
		slices.SortFunc(value.Paths, func(a, b PathOutcome) int { return strings.Compare(string(a.Kind), string(b.Kind)) })
	}
	var ids []string
	for index := range 8 {
		message, err := sender.Send(t.Context(), recipient.NostrPublicKey().Hex(), fmt.Sprintf("state-contract %d", index))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, message.ID)
		check(message.ID, "queued", "")
	}
	stages := make([]int, len(ids))
	stale := make([]Message, len(ids))
	// Fixed seed reproduces the randomized ordering while keeping this smoke
	// small: forty transitions across eight independently advancing messages.
	random := rand.New(rand.NewPCG(0x11, 0x153))
	for remaining := len(ids) * 5; remaining > 0; {
		index := random.IntN(len(ids))
		if stages[index] == 5 {
			continue
		}
		id := ids[index]
		stored, _, wrapped := read(id)
		status, family := "queued", ""
		switch stages[index] {
		case 0:
			offer(&stored, PathBeacon, "unavailable")
			commit(stored)
		case 1:
			offer(&stored, PathInternet, "accepted")
			commit(stored)
		case 2:
			if index%2 == 0 {
				acceptance, err := mailbox.StoreMailbox(t.Context(), wrapped)
				if err != nil {
					t.Fatal(err)
				}
				fact, err := sender.mailboxOfferFact(PathBeaconMailbox, recipient.NostrPublicKey().Hex(), wrapped, acceptance, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				offer(&stored, PathBeaconMailbox, "accepted")
				stored.Mailboxes = mergeMailboxFacts(stored.Mailboxes, []MailboxFact{fact})
				status, family = "in_mailbox", "beacon"
			} else {
				offer(&stored, PathBeacon, "failed")
				offer(&stored, PathInternet, "failed")
				stored.Status, status = "failed", "failed"
			}
			commit(stored)
			stale[index] = stored
		case 3:
			kind := PathInternet
			if index%2 == 0 {
				kind = PathBeacon
			}
			receipt, err := receiver.ReceiveVia(t.Context(), kind, wrapped)
			if err != nil {
				t.Fatal(err)
			}
			if err := sender.ReceiveWrapped(t.Context(), receipt); err != nil {
				t.Fatal(err)
			}
			status, family = "delivered", string(kind)
		case 4:
			commit(stale[index]) // Late transport result must not erase device proof.
			status, family = "delivered", "internet"
			if index%2 == 0 {
				family = "beacon"
			}
		}
		check(id, status, family)
		stages[index]++
		remaining--
	}
	stop()
	sender = NewService(Options{Identity: owner, DatabasePath: path})
	start(t, sender)
	for index, id := range ids {
		family := "internet"
		if index%2 == 0 {
			family = "beacon"
		}
		check(id, "delivered", family)
	}
	input := struct {
		Cases    []viewCase      `json:"cases"`
		Words    json.RawMessage `json:"words"`
		Delivery json.RawMessage `json:"delivery"`
	}{cases, i18n.JSON("en"), i18n.JSONFor("en", "delivery")}
	wire, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	// #nosec G204 -- test-only fixed checked-in formatter harness; no shell/network.
	command := exec.CommandContext(ctx, "node", "shown_state.smoke.cjs")
	command.Stdin = bytes.NewReader(wire)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("shipped label formatter disagrees with stored state: %v\n%s", err, output)
	} else {
		t.Log(strings.TrimSpace(string(output)))
	}
}
