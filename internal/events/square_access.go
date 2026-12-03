package events

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/squares"
)

type squareAccess struct {
	service     *Service
	active      *invocation
	scope, peer string
	membership  *squareMembership
}

// SquareCopyCandidates scans the bounded retained scope inventory. Copy metadata
// remains a claim until its original manifest is verified by the downloader.
func (s *Service) SquareCopyCandidates(ctx context.Context, scope, signer, slug string) ([]squares.Post, error) {
	if !squares.ValidScope(scope) || !squares.ValidPublic(signer) || !squares.ValidSlug(slug) {
		return nil, squares.ErrPost
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	a.squares.mu.Lock()
	defer a.squares.mu.Unlock()
	if !s.squareAllowed() || !a.squares.joined[scope] {
		return nil, ErrSquareConsent
	}
	muted := make(map[string]bool)
	mutes, err := a.db.QueryContext(ctx, "SELECT author,record FROM square_mutes LIMIT ?", MaxSquareMutes+1)
	if err != nil {
		return nil, err
	}
	for mutes.Next() {
		var index, record string
		if err = mutes.Scan(&index, &record); err != nil {
			break
		}
		var author string
		author, err = s.decodeSquareMute(ctx, index, record)
		if err != nil {
			break
		}
		muted[author] = true
	}
	err = errors.Join(err, mutes.Err(), mutes.Close())
	if err != nil || len(muted) > MaxSquareMutes {
		return nil, ErrStore
	}
	rows, err := a.db.QueryContext(ctx, `SELECT p.id,p.record FROM square_posts p LEFT JOIN square_mutes m ON m.author=p.author WHERE p.scope=? AND p.expires>? AND m.author IS NULL ORDER BY p.received DESC,p.id DESC LIMIT ?`, squareIndex("scope", scope), time.Now().Unix(), MaxSquarePosts+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []squares.Post{}
	count := 0
	for rows.Next() {
		count++
		if count > MaxSquarePosts {
			return nil, ErrStore
		}
		var id, record string
		if err = rows.Scan(&id, &record); err != nil {
			return nil, err
		}
		frame, err := s.decodeSquare(ctx, id, record)
		if err != nil {
			return nil, err
		}
		post := frame.View()
		if post.Scope != scope {
			return nil, ErrStore
		}
		if post.Copy != nil && post.Copy.Signer == signer && post.Copy.Slug == slug && post.Copy.ExpiresAt > time.Now().Unix() && !muted[post.Author] {
			result = append(result, post)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.Copy.AsOf != b.Copy.AsOf {
			return a.Copy.AsOf > b.Copy.AsOf
		}
		if a.CreatedAt != b.CreatedAt {
			return a.CreatedAt > b.CreatedAt
		}
		return a.ID > b.ID
	})
	return result, rows.Err()
}

func (a *squareAccess) Context() context.Context { return a.membership.ctx }
func (a *squareAccess) Scope() string            { return a.scope }
func (a *squareAccess) allowedLocked() bool {
	peer := a.active.squares.peers[a.peer]
	return a.service.squareAllowed() && a.active.ctx.Err() == nil && a.active.squares.scopes[a.scope] == a.membership && a.membership.ctx.Err() == nil && (a.peer == "" || peer != nil && peer.scopes[a.scope])
}
func (a *squareAccess) Allowed() bool {
	a.service.mu.Lock()
	current := a.service.active == a.active
	a.service.mu.Unlock()
	if !current {
		return false
	}
	a.active.squares.mu.Lock()
	defer a.active.squares.mu.Unlock()
	return a.allowedLocked()
}
func (a *squareAccess) Acquire(ctx context.Context) (context.Context, func(), error) {
	active, ctx, release, err := a.service.acquireFor(ctx, a.active)
	if err != nil {
		return nil, nil, err
	}
	active.squares.mu.Lock()
	allowed := a.allowedLocked()
	if !allowed {
		active.squares.mu.Unlock()
		release()
		return nil, nil, ErrSquareConsent
	}
	a.membership.requests.Add(1)
	active.squares.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.membership.ctx, cancel)
	done := sync.OnceFunc(func() { stop(); cancel(); a.membership.requests.Done(); release() })
	if ctx.Err() != nil {
		done()
		return nil, nil, ErrSquareConsent
	}
	return ctx, done, nil
}

func (s *Service) SquareAccess(ctx context.Context, scope, peer string) (squares.Access, error) {
	if !squares.ValidScope(scope) || peer != "" && !squares.ValidPublic(peer) {
		return nil, squares.ErrScope
	}
	a, _, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	a.squares.mu.Lock()
	defer a.squares.mu.Unlock()
	membership := a.squares.scopes[scope]
	known := a.squares.peers[peer]
	if !s.squareAllowed() || membership == nil || membership.ctx.Err() != nil || peer != "" && (known == nil || !known.scopes[scope]) {
		return nil, ErrSquareConsent
	}
	return &squareAccess{s, a, scope, peer, membership}, nil
}
func (s *Service) SquareCopyAccess(ctx context.Context, scope, provider string) (squares.Access, error) {
	if !squares.ValidPublic(provider) {
		return nil, squares.ErrPost
	}
	access, err := s.SquareAccess(ctx, scope, "")
	if err != nil {
		return nil, err
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	a.squares.mu.Lock()
	defer a.squares.mu.Unlock()
	var muted int
	if err = a.db.QueryRowContext(ctx, "SELECT count(*) FROM square_mutes WHERE author=?", squareIndex("author", provider)).Scan(&muted); err != nil {
		return nil, err
	}
	if muted != 0 {
		return nil, ErrSquareConsent
	}
	return access, nil
}

// ResolveSquareSite reads the authenticated retained post, not caller-supplied
// URLs/paths. Muting and the exact current scope gate this deliberate open.
func (s *Service) ResolveSquareSite(ctx context.Context, id string) (string, squares.Site, squares.Access, error) {
	post, access, err := s.ResolveSquareListing(ctx, id)
	if err != nil {
		return "", squares.Site{}, nil, err
	}
	if post.Site == nil {
		return "", squares.Site{}, nil, squares.ErrPost
	}
	return post.Author, *post.Site, access, nil
}
func (s *Service) ResolveSquareListing(ctx context.Context, id string) (squares.Post, squares.Access, error) {
	if len(id) != 64 {
		return squares.Post{}, nil, squares.ErrPost
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return squares.Post{}, nil, err
	}
	defer release()
	a.squares.mu.Lock()
	var record string
	err = a.db.QueryRowContext(ctx, `SELECT p.record FROM square_posts p LEFT JOIN square_mutes m ON m.author=p.author WHERE p.id=? AND p.expires>? AND m.author IS NULL`, id, time.Now().Unix()).Scan(&record)
	if err != nil {
		a.squares.mu.Unlock()
		return squares.Post{}, nil, squares.ErrPost
	}
	frame, err := s.decodeSquare(ctx, id, record)
	if err != nil {
		a.squares.mu.Unlock()
		return squares.Post{}, nil, err
	}
	post := frame.View()
	membership := a.squares.scopes[post.Scope]
	var muted int
	err = a.db.QueryRowContext(ctx, "SELECT count(*) FROM square_mutes WHERE author=?", squareIndex("author", post.Author)).Scan(&muted)
	live := post.Site != nil && post.Site.ExpiresAt > time.Now().Unix() || post.Copy != nil && post.Copy.ExpiresAt > time.Now().Unix()
	if err != nil || muted != 0 || !s.squareAllowed() || membership == nil || membership.ctx.Err() != nil || !live {
		a.squares.mu.Unlock()
		return squares.Post{}, nil, ErrSquareConsent
	}
	access := &squareAccess{s, a, post.Scope, "", membership}
	a.squares.mu.Unlock()
	return post, access, nil
}
