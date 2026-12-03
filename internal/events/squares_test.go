package events

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/squares"
)

func TestSquaresServiceSmoke(t *testing.T) {
	const scope = "network:smoke"
	const body = "public square smoke content — held encrypted locally"
	ids := make([]*identity.Identity, 5)
	services := make([]*Service, 5)
	stops := make([]func(), 5)
	paths := make([]string, 5)
	for index := range ids {
		ids[index] = newIdentity(t)
		paths[index] = filepath.Join(t.TempDir(), "messages.db")
		services[index] = NewService(Options{Identity: ids[index], DatabasePath: paths[index], Squares: &SquareOptions{Enabled: func() bool { return true }, Allowed: func() bool { return true }}})
		stops[index] = start(t, services[index])
		if err := services[index].JoinSquare(t.Context(), scope, false); !errors.Is(err, ErrSquareConsent) {
			t.Fatal("join did not need explicit confirmation", err)
		}
		if err := services[index].JoinSquare(t.Context(), scope, true); err != nil {
			t.Fatal(err)
		}
	}
	post, err := services[0].SquarePost(t.Context(), scope, body)
	if err != nil {
		t.Fatal(err)
	}
	active, ctx, release, err := services[0].acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var record string
	if err := active.db.QueryRowContext(ctx, "SELECT record FROM square_posts WHERE id=?", post.ID).Scan(&record); err != nil {
		t.Fatal(err)
	}
	frame, err := services[0].decodeSquare(ctx, post.ID, record)
	release()
	if err != nil {
		t.Fatal(err)
	}
	for hop := 1; hop <= squares.MaxHops; hop++ {
		frame, err = frame.Forward(t.Context(), ids[hop-1], ids[hop].NostrPublicKey().Hex(), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request := squares.Exchange{Domain: squares.Domain, Scopes: []string{scope}, Frame: &frame}
		wire, err := squares.Encode(request)
		if err != nil {
			t.Fatal(err)
		}
		request, err = squares.Decode(wire)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			response, err := services[hop].SquareExchange(t.Context(), ids[hop-1].NostrPublicKey().Hex(), request)
			if err != nil || response.Ack != post.ID {
				t.Fatal("signed relay/replay failed", hop, err)
			}
		}
		view, err := services[hop].Squares(t.Context(), scope)
		if err != nil || len(view.Posts) != 1 || view.Posts[0].ID != post.ID || view.Posts[0].Hops != hop {
			t.Fatal("post was duplicated or hop evidence changed", hop, view, err)
		}
	}
	if _, err := frame.Forward(t.Context(), ids[3], ids[4].NostrPublicKey().Hex(), time.Now()); !errors.Is(err, squares.ErrHop) {
		t.Fatal("fourth hop was admitted", err)
	}
	tampered := frame
	tampered.Grants = append(tampered.Grants[:0:0], frame.Grants[1:]...)
	if tampered.Receive(ids[2].NostrPublicKey().Hex(), ids[3].NostrPublicKey().Hex(), time.Now()) == nil {
		t.Fatal("shortened forwarding chain was admitted")
	}
	// A genuinely shorter signed route improves the forwarding witness while
	// retaining one canonical post and its original admission/rate budget.
	// Reuse the original signed post, with no forwarding grants at its author.
	origin := squares.Frame{Post: frame.Post}
	shorter, err := origin.Forward(t.Context(), ids[0], ids[3].NostrPublicKey().Hex(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := services[3].SquareExchange(t.Context(), ids[0].NostrPublicKey().Hex(), squares.Exchange{Domain: squares.Domain, Scopes: []string{scope}, Frame: &shorter}); err != nil {
		t.Fatal(err)
	}
	shortView, err := services[3].Squares(t.Context(), scope)
	if err != nil || len(shortView.Posts) != 1 || shortView.Posts[0].Hops != 1 {
		t.Fatal("shorter authenticated route duplicated or stranded the post", shortView, err)
	}
	for count := 1; count < SquareAuthorRate; count++ {
		if _, err := services[0].SquarePost(t.Context(), scope, body+string(rune('a'+count))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := services[0].SquarePost(t.Context(), scope, "over the author limit"); !errors.Is(err, ErrSquareRate) {
		t.Fatal("author rate was not enforced", err)
	}
	if err := services[3].MuteSquareAuthor(t.Context(), ids[0].NostrPublicKey().Hex(), true); err != nil {
		t.Fatal(err)
	}
	view, err := services[3].Squares(t.Context(), scope)
	if err != nil || len(view.Posts) != 0 {
		t.Fatal("muted author was rendered", err)
	}
	stops[3]()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		wire, err := os.ReadFile(paths[3] + suffix)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if bytes.Contains(wire, []byte(body)) {
			t.Fatal("public content was not encrypted at rest")
		}
	}
	stops[3] = start(t, services[3])
	metadata, err := services[3].Squares(t.Context(), "")
	if err != nil || len(metadata.Scopes) != 0 || len(metadata.Muted) != 1 {
		t.Fatal("restart restored a session join or lost a mute", metadata, err)
	}
	if err := services[3].JoinSquare(t.Context(), scope, true); err != nil {
		t.Fatal(err)
	}
	view, err = services[3].Squares(t.Context(), scope)
	if err != nil || len(view.Posts) != 0 {
		t.Fatal("restart rendered a muted author", err)
	}
	if err := services[3].MuteSquareAuthor(t.Context(), ids[0].NostrPublicKey().Hex(), false); err != nil {
		t.Fatal(err)
	}
	view, err = services[3].Squares(t.Context(), scope)
	if err != nil || len(view.Posts) != 1 {
		t.Fatal("explicit unmute failed", err)
	}
	// A Leave must cancel and join an in-flight public exchange before it
	// acknowledges withdrawal, rather than just clearing a local checkbox.
	started, canceled, finish := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var finishOnce sync.Once
	releaseFinish := func() { finishOnce.Do(func() { close(finish) }) }
	defer releaseFinish()
	owned := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "messages.db"), Squares: &SquareOptions{
		Enabled: func() bool { return true }, Allowed: func() bool { return true }, Peers: func() []string { return []string{ids[4].NostrPublicKey().Hex()} },
		Exchange: func(ctx context.Context, _ string, value squares.Exchange) (squares.Exchange, error) {
			if value.Frame == nil {
				return squares.Exchange{Domain: squares.Domain, Scopes: []string{scope}}, nil
			}
			close(started)
			<-ctx.Done()
			close(canceled)
			<-finish
			return squares.Exchange{}, ctx.Err()
		},
	}})
	start(t, owned)
	if err := owned.JoinSquare(t.Context(), scope, true); err != nil {
		t.Fatal(err)
	}
	if _, err := owned.SquarePost(t.Context(), scope, "withdraw this pending public exchange"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("public worker did not start")
	}
	left := make(chan error, 1)
	go func() { left <- owned.LeaveSquare(t.Context(), scope) }()
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("leaving did not cancel the exchange")
	}
	select {
	case err := <-left:
		t.Fatal("leaving did not join the pending exchange", err)
	default:
	}
	releaseFinish()
	select {
	case err := <-left:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("leaving did not finish after exchange exit")
	}
}
