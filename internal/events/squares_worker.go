package events

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/squares"
)

type squarePeer struct {
	scopes  map[string]bool
	sent    map[string]bool
	version uint64
	next    time.Time
}

func (s *Service) currentSquarePeers() []string {
	if s.options.Squares == nil || s.options.Squares.Peers == nil {
		return nil
	}
	peers := []string{}
	seen := make(map[string]bool)
	for _, public := range s.options.Squares.Peers() {
		if !squares.ValidPublic(public) || public == s.options.Identity.NostrPublicKey().Hex() || seen[public] {
			continue
		}
		peers = append(peers, public)
		seen[public] = true
		if len(peers) >= policy.MaxConnections {
			break
		}
	}
	sort.Strings(peers)
	return peers
}

// Caller holds the Squares lock. This bounded map grants only already secured
// peers a scope preference, never a new dial or a membership/location proof.
func (s *Service) updateSquarePeer(a *invocation, public string, scopes []string, hello bool) {
	peer := a.squares.peers[public]
	if peer == nil {
		if len(a.squares.peers) >= policy.MaxConnections {
			return
		}
		peer = &squarePeer{scopes: make(map[string]bool), sent: make(map[string]bool)}
		a.squares.peers[public] = peer
	}
	changed := len(peer.scopes) != len(scopes)
	for _, scope := range scopes {
		if !peer.scopes[scope] {
			changed = true
		}
	}
	if changed || hello {
		clear(peer.sent)
	}
	clear(peer.scopes)
	for _, scope := range scopes {
		peer.scopes[scope] = true
	}
}

func (s *Service) runSquares(ctx context.Context, a *invocation) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var next time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		case <-a.squares.wake:
		}
		if !s.squareAllowed() || time.Now().Before(next) {
			continue
		}
		// One exchange per second, with the existing shared stream/traffic caps.
		next = time.Now().Add(time.Second)
		if err := s.squarePass(ctx, a); err != nil && ctx.Err() == nil && !errors.Is(err, context.Canceled) {
			return err
		}
	}
}

func (s *Service) squarePass(ctx context.Context, a *invocation) error {
	known := s.currentSquarePeers()
	a.squares.mu.Lock()
	membership := a.squares.membership
	ctx = membership.ctx
	if len(known) > 0 {
		offset := a.squares.cursor % len(known)
		known = append(append([]string{}, known[offset:]...), known[:offset]...)
		a.squares.cursor = (offset + 1) % len(known)
	}
	for public := range a.squares.peers {
		found := false
		for _, current := range known {
			if public == current {
				found = true
			}
		}
		if !found {
			delete(a.squares.peers, public)
		}
	}
	scopes := []string{}
	for scope := range a.squares.joined {
		scopes = append(scopes, scope)
	}
	sort.Strings(scopes)
	version := a.squares.version
	var target, id string
	for _, public := range known {
		peer := a.squares.peers[public]
		if peer == nil {
			peer = &squarePeer{scopes: make(map[string]bool), sent: make(map[string]bool)}
			a.squares.peers[public] = peer
		}
		if time.Now().Before(peer.next) {
			continue
		}
		if peer.version != version && (len(scopes) > 0 || peer.version > 0) {
			target = public
			break
		}
		if len(scopes) == 0 || len(peer.scopes) == 0 {
			continue
		}
		rows, err := a.db.QueryContext(ctx, "SELECT id,scope,hops FROM square_posts WHERE expires>? ORDER BY received DESC,id DESC LIMIT ?", time.Now().Unix(), MaxSquarePosts)
		if err != nil {
			a.squares.mu.Unlock()
			return err
		}
		for rows.Next() {
			var post, scopeHash string
			var hops int
			if err = rows.Scan(&post, &scopeHash, &hops); err != nil {
				break
			}
			if hops >= squares.MaxHops || peer.sent[post] {
				continue
			}
			for _, scope := range scopes {
				if peer.scopes[scope] && squareIndex("scope", scope) == scopeHash {
					id = post
					target = public
					break
				}
			}
			if target != "" {
				break
			}
		}
		err = errors.Join(err, rows.Err(), rows.Close())
		if err != nil {
			a.squares.mu.Unlock()
			return err
		}
		if target != "" {
			break
		}
	}
	if target != "" {
		membership.requests.Add(1)
	}
	a.squares.mu.Unlock()
	if target == "" {
		return nil
	}
	defer membership.requests.Done()
	request := squares.Exchange{Domain: squares.Domain, Scopes: scopes}
	if id != "" {
		var record string
		if err := a.db.QueryRowContext(ctx, "SELECT record FROM square_posts WHERE id=?", id).Scan(&record); err != nil {
			return nil
		}
		frame, err := s.decodeSquare(ctx, id, record)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		forwarded, err := frame.Forward(ctx, s.options.Identity, target, time.Now())
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			a.squares.mu.Lock()
			if peer := a.squares.peers[target]; peer != nil {
				peer.sent[id] = true
			}
			a.squares.mu.Unlock()
			return nil
		}
		request.Frame = &forwarded
	}
	if !s.squareAllowed() || ctx.Err() != nil {
		return nil
	}
	op, cancel := context.WithTimeout(ctx, 2*time.Second)
	response, err := s.options.Squares.Exchange(op, target, request)
	cancel()
	a.squares.mu.Lock()
	defer a.squares.mu.Unlock()
	peer := a.squares.peers[target]
	if peer == nil {
		return nil
	}
	if err != nil {
		peer.next = time.Now().Add(5 * time.Second)
		return nil
	}
	if _, err := squares.Encode(response); err != nil || response.Frame != nil {
		peer.next = time.Now().Add(5 * time.Second)
		return nil
	}
	s.updateSquarePeer(a, target, response.Scopes, false)
	peer.version = version
	peer.next = time.Now().Add(time.Second)
	if id != "" && response.Ack == id {
		peer.sent[id] = true
	}
	// Admission prunes sent IDs against the bounded retained-post inventory.
	return nil
}
