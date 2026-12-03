package events

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/squares"
)

const (
	MaxSquarePosts   = 200
	MaxSquareMutes   = 256
	MaxSquareAuthors = 256
	SquareAuthorRate = 5
	SquareQueryLimit = 50
)

var ErrSquareDisabled = i18n.Errorf("squares.errorDisabled")
var ErrSquareConsent = i18n.Errorf("squares.errorConsent")
var ErrSquareRate = i18n.Errorf("squares.errorRate")

type SquareOptions struct {
	Enabled  func() bool
	Allowed  func() bool
	Peers    func() []string
	Exchange func(context.Context, string, squares.Exchange) (squares.Exchange, error)
}

type SquareSnapshot struct {
	Enabled    bool           `json:"enabled"`
	Available  bool           `json:"available"`
	Allowed    bool           `json:"allowed"`
	Peers      int            `json:"peers"`
	PublicKey  string         `json:"public_key"`
	Scopes     []string       `json:"scopes"`
	Posts      []squares.Post `json:"posts"`
	Muted      []string       `json:"muted"`
	MaxHops    int            `json:"max_hops"`
	AuthorRate int            `json:"author_rate"`
}

type squareState struct {
	mu         sync.Mutex
	joined     map[string]bool
	wake       chan struct{}
	version    uint64
	peers      map[string]*squarePeer
	membership *squareMembership
	cursor     int
	scopes     map[string]*squareMembership
}

type squareMembership struct {
	ctx      context.Context
	cancel   context.CancelFunc
	requests sync.WaitGroup
}

func newSquareMembership(ctx context.Context) *squareMembership {
	ctx, cancel := context.WithCancel(ctx)
	return &squareMembership{ctx: ctx, cancel: cancel}
}

func changeSquareMembership(a *invocation) *squareMembership {
	previous := a.squares.membership
	previous.cancel()
	a.squares.membership = newSquareMembership(a.ctx)
	a.squares.version++
	return previous
}

func squareIndex(kind, value string) string {
	hash := sha256.Sum256([]byte(squares.Domain + "/" + kind + ":" + value))
	return hex.EncodeToString(hash[:])
}
func (s *Service) squaresEnabled() bool {
	return s.options.Squares != nil && s.options.Squares.Enabled != nil && s.options.Squares.Enabled()
}
func (s *Service) squareAllowed() bool {
	return s.squaresEnabled() && s.options.Squares.Allowed != nil && s.options.Squares.Allowed()
}
func (s *Service) squareSignal(a *invocation) {
	select {
	case a.squares.wake <- struct{}{}:
	default:
	}
}

// RefreshSquares revokes every session join when the feature is disabled.
func (s *Service) RefreshSquares() {
	s.mu.Lock()
	a := s.active
	s.mu.Unlock()
	if a == nil {
		return
	}
	a.squares.mu.Lock()
	var previous *squareMembership
	enabled := s.squaresEnabled()
	if !enabled {
		for _, scope := range a.squares.scopes {
			scope.cancel()
		}
		clear(a.squares.joined)
		clear(a.squares.peers)
		previous = changeSquareMembership(a)
	}
	retired := a.squares.scopes
	if !enabled {
		a.squares.scopes = make(map[string]*squareMembership)
	} else {
		retired = nil
	}
	a.squares.mu.Unlock()
	if previous != nil {
		previous.requests.Wait()
	}
	for _, scope := range retired {
		scope.requests.Wait()
	}
	s.squareSignal(a)
}

func (s *Service) JoinSquare(ctx context.Context, scope string, confirmed bool) error {
	if !squares.ValidScope(scope) {
		return squares.ErrScope
	}
	if !confirmed {
		return ErrSquareConsent
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	a.squares.mu.Lock()
	if ctx.Err() != nil {
		a.squares.mu.Unlock()
		return ctx.Err()
	}
	if !s.squaresEnabled() {
		a.squares.mu.Unlock()
		return ErrSquareDisabled
	}
	if !a.squares.joined[scope] && len(a.squares.joined) >= squares.MaxScopes {
		a.squares.mu.Unlock()
		return ErrBusy
	}
	a.squares.joined[scope] = true
	if a.squares.scopes[scope] == nil {
		a.squares.scopes[scope] = newSquareMembership(a.ctx)
	}
	previous := changeSquareMembership(a)
	a.squares.mu.Unlock()
	previous.requests.Wait()
	s.squareSignal(a)
	return nil
}

func (s *Service) LeaveSquare(ctx context.Context, scope string) error {
	if !squares.ValidScope(scope) {
		return squares.ErrScope
	}
	a, _, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	a.squares.mu.Lock()
	delete(a.squares.joined, scope)
	retired := a.squares.scopes[scope]
	if retired != nil {
		retired.cancel()
		delete(a.squares.scopes, scope)
	}
	previous := changeSquareMembership(a)
	a.squares.mu.Unlock()
	previous.requests.Wait()
	if retired != nil {
		retired.requests.Wait()
	}
	s.squareSignal(a)
	return nil
}

func (s *Service) SquarePost(ctx context.Context, scope, body string) (squares.Post, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return squares.Post{}, err
	}
	defer release()
	frame, err := squares.New(ctx, s.options.Identity, scope, body, time.Now())
	if err != nil {
		return squares.Post{}, err
	}
	_, err = s.admitSquare(ctx, a, frame)
	if err != nil {
		return squares.Post{}, err
	}
	s.squareSignal(a)
	return frame.View(), nil
}

func (s *Service) MuteSquareAuthor(ctx context.Context, author string, muted bool) error {
	if !squares.ValidPublic(author) {
		return squares.ErrPost
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	a.squares.mu.Lock()
	defer a.squares.mu.Unlock()
	index := squareIndex("author", author)
	if !muted {
		_, err = a.db.ExecContext(ctx, "DELETE FROM square_mutes WHERE author=?", index)
		return err
	}
	var count int
	if err = a.db.QueryRowContext(ctx, "SELECT count(*) FROM square_mutes WHERE author<>?", index).Scan(&count); err != nil {
		return err
	}
	if count >= MaxSquareMutes {
		return ErrBusy
	}
	record, err := s.options.Identity.Signer().Encrypt(ctx, squares.Domain+"/mute:"+author, s.options.Identity.NostrPublicKey())
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx, "INSERT INTO square_mutes(author,record) VALUES(?,?) ON CONFLICT(author) DO UPDATE SET record=excluded.record", index, record)
	return err
}

func (s *Service) Squares(ctx context.Context, scope string) (SquareSnapshot, error) {
	result := SquareSnapshot{Enabled: s.squaresEnabled(), Scopes: []string{}, Posts: []squares.Post{}, Muted: []string{}, MaxHops: squares.MaxHops, AuthorRate: SquareAuthorRate}
	if s.options.Identity != nil {
		result.PublicKey = s.options.Identity.NostrPublicKey().Hex()
	}
	if scope != "" && !squares.ValidScope(scope) {
		return result, squares.ErrScope
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return result, err
	}
	defer release()
	result.Available = true
	result.Allowed = s.squareAllowed()
	result.Peers = len(s.currentSquarePeers())
	a.squares.mu.Lock()
	defer a.squares.mu.Unlock()
	for name := range a.squares.joined {
		result.Scopes = append(result.Scopes, name)
	}
	sort.Strings(result.Scopes)
	if scope != "" && !a.squares.joined[scope] {
		return result, ErrSquareConsent
	}
	rows, err := a.db.QueryContext(ctx, "SELECT author,record FROM square_mutes LIMIT ?", MaxSquareMutes+1)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var index, record string
		if err = rows.Scan(&index, &record); err != nil {
			break
		}
		var author string
		author, err = s.decodeSquareMute(ctx, index, record)
		if err != nil {
			break
		}
		result.Muted = append(result.Muted, author)
	}
	err = errors.Join(err, rows.Err(), rows.Close())
	if err != nil || len(result.Muted) > MaxSquareMutes {
		return result, ErrStore
	}
	sort.Strings(result.Muted)
	if scope == "" {
		return result, nil
	}
	rows, err = a.db.QueryContext(ctx, `SELECT p.id,p.record FROM square_posts p LEFT JOIN square_mutes m ON m.author=p.author WHERE p.scope=? AND p.expires>? AND m.author IS NULL ORDER BY p.received DESC,p.id DESC LIMIT ?`, squareIndex("scope", scope), time.Now().Unix(), SquareQueryLimit)
	if err != nil {
		return result, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, record string
		if err := rows.Scan(&id, &record); err != nil {
			return result, err
		}
		frame, err := s.decodeSquare(ctx, id, record)
		if err != nil {
			return result, err
		}
		if frame.Scope() != scope {
			return result, ErrStore
		}
		muted := false
		for _, author := range result.Muted {
			if author == frame.Post.PubKey.Hex() {
				muted = true
				break
			}
		}
		if !muted {
			result.Posts = append(result.Posts, frame.View())
		}
	}
	return result, rows.Err()
}

func (s *Service) encodeSquare(ctx context.Context, frame squares.Frame) (string, error) {
	wire, err := squares.Encode(squares.Exchange{Domain: squares.Domain, Scopes: []string{frame.Scope()}, Frame: &frame})
	if err != nil {
		return "", err
	}
	return s.options.Identity.Signer().Encrypt(ctx, string(wire), s.options.Identity.NostrPublicKey())
}
func (s *Service) decodeSquare(ctx context.Context, id, record string) (squares.Frame, error) {
	if len(record) > maxRecordBytes {
		return squares.Frame{}, ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, record, s.options.Identity.NostrPublicKey())
	if err != nil {
		return squares.Frame{}, ErrStore
	}
	value, err := squares.Decode([]byte(plain))
	if err != nil || value.Frame == nil || value.Frame.Post.ID.Hex() != id {
		return squares.Frame{}, ErrStore
	}
	now := time.Now()
	expires := int64(value.Frame.Post.CreatedAt) + int64(squares.Lifetime/time.Second)
	if now.Unix() >= expires {
		now = time.Unix(expires-1, 0)
	}
	if value.Frame.Validate(s.options.Identity.NostrPublicKey().Hex(), now) != nil {
		return squares.Frame{}, ErrStore
	}
	return *value.Frame, nil
}
func (s *Service) decodeSquareMute(ctx context.Context, index, record string) (string, error) {
	if len(record) > 1024 {
		return "", ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, record, s.options.Identity.NostrPublicKey())
	const prefix = squares.Domain + "/mute:"
	if err != nil || len(plain) != len(prefix)+64 || plain[:len(prefix)] != prefix {
		return "", ErrStore
	}
	author := plain[len(prefix):]
	if !squares.ValidPublic(author) || squareIndex("author", author) != index {
		return "", ErrStore
	}
	return author, nil
}

func (s *Service) admitSquare(ctx context.Context, a *invocation, frame squares.Frame) (bool, error) {
	a.squares.mu.Lock()
	defer a.squares.mu.Unlock()
	if !s.squaresEnabled() {
		return false, ErrSquareDisabled
	}
	if !a.squares.joined[frame.Scope()] {
		return false, ErrSquareConsent
	}
	now := time.Now()
	if frame.Validate(s.options.Identity.NostrPublicKey().Hex(), now) != nil {
		return false, squares.ErrPost
	}
	record, err := s.encodeSquare(ctx, frame)
	if err != nil {
		return false, err
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = pruneSquares(ctx, tx, now); err != nil {
		return false, err
	}
	var exists int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM square_seen WHERE id=?", frame.Post.ID.Hex()).Scan(&exists); err != nil {
		return false, err
	}
	if exists > 0 {
		// A shorter authenticated route can extend legitimate reach without
		// creating another visible post, renewing expiry or charging the author.
		var hops int
		err := tx.QueryRowContext(ctx, "SELECT hops FROM square_posts WHERE id=?", frame.Post.ID.Hex()).Scan(&hops)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if len(frame.Grants) < hops {
			if _, err := tx.ExecContext(ctx, "UPDATE square_posts SET hops=?,record=? WHERE id=?", len(frame.Grants), record, frame.Post.ID.Hex()); err != nil {
				return false, err
			}
			if err := tx.Commit(); err != nil {
				return false, err
			}
			for _, peer := range a.squares.peers {
				delete(peer.sent, frame.Post.ID.Hex())
			}
		}
		return false, nil
	}
	var seenCount, authorCount int
	if err = tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM square_seen),(SELECT count(*) FROM square_rates)").Scan(&seenCount, &authorCount); err != nil {
		return false, err
	}
	if seenCount >= MaxMessages {
		return false, ErrBusy
	}
	author := squareIndex("author", frame.Post.PubKey.Hex())
	var rate int
	err = tx.QueryRowContext(ctx, "SELECT count FROM square_rates WHERE author=?", author).Scan(&rate)
	if errors.Is(err, sql.ErrNoRows) {
		if authorCount >= MaxSquareAuthors {
			return false, ErrBusy
		}
		rate = 0
	} else if err != nil {
		return false, err
	}
	if rate >= SquareAuthorRate {
		return false, ErrSquareRate
	}
	expires := int64(frame.Post.CreatedAt) + int64(squares.Lifetime/time.Second)
	if _, err = tx.ExecContext(ctx, "INSERT INTO square_seen(id,expires) VALUES(?,?)", frame.Post.ID.Hex(), expires); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO square_rates(author,started,count) VALUES(?,?,1) ON CONFLICT(author) DO UPDATE SET count=count+1", author, now.Unix()); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO square_posts(id,scope,author,received,expires,hops,record) VALUES(?,?,?,?,?,?,?)", frame.Post.ID.Hex(), squareIndex("scope", frame.Scope()), author, now.Unix(), expires, len(frame.Grants), record); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM square_posts WHERE id IN (SELECT id FROM square_posts ORDER BY received DESC,id DESC LIMIT -1 OFFSET ?)", MaxSquarePosts); err != nil {
		return false, err
	}
	liveRows, err := tx.QueryContext(ctx, "SELECT id FROM square_posts")
	if err != nil {
		return false, err
	}
	live := make(map[string]bool, MaxSquarePosts)
	for liveRows.Next() {
		var id string
		if err = liveRows.Scan(&id); err != nil {
			break
		}
		live[id] = true
	}
	err = errors.Join(err, liveRows.Err(), liveRows.Close())
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	for _, peer := range a.squares.peers {
		for id := range peer.sent {
			if !live[id] {
				delete(peer.sent, id)
			}
		}
	}
	return true, nil
}

func pruneSquares(ctx context.Context, tx *sql.Tx, now time.Time) error {
	for _, query := range []struct {
		sql    string
		cutoff int64
	}{{"DELETE FROM square_posts WHERE expires<=?", now.Unix()}, {"DELETE FROM square_seen WHERE expires<=?", now.Unix()}, {"DELETE FROM square_rates WHERE started<=?", now.Add(-time.Minute).Unix()}} {
		if _, err := tx.ExecContext(ctx, query.sql, query.cutoff); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) validateSquareStore(ctx context.Context, tx *sql.Tx) error {
	if err := pruneSquares(ctx, tx, time.Now()); err != nil {
		return err
	}
	var posts, seen, authors, mutes int
	if err := tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM square_posts),(SELECT count(*) FROM square_seen),(SELECT count(*) FROM square_rates),(SELECT count(*) FROM square_mutes)").Scan(&posts, &seen, &authors, &mutes); err != nil {
		return err
	}
	if posts > MaxSquarePosts || seen > MaxMessages || authors > MaxSquareAuthors || mutes > MaxSquareMutes {
		return ErrStore
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,scope,author,expires,hops,record FROM square_posts")
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, scope, author, record string
		var expires int64
		var hops int
		if err = rows.Scan(&id, &scope, &author, &expires, &hops, &record); err != nil {
			break
		}
		var frame squares.Frame
		frame, err = s.decodeSquare(ctx, id, record)
		if err != nil {
			break
		}
		if squareIndex("scope", frame.Scope()) != scope || squareIndex("author", frame.Post.PubKey.Hex()) != author || expires != int64(frame.Post.CreatedAt)+int64(squares.Lifetime/time.Second) || hops != len(frame.Grants) {
			err = ErrStore
			break
		}
	}
	err = errors.Join(err, rows.Err(), rows.Close())
	if err != nil {
		return err
	}
	rows, err = tx.QueryContext(ctx, "SELECT author,record FROM square_mutes")
	if err != nil {
		return err
	}
	for rows.Next() {
		var index, record string
		if err = rows.Scan(&index, &record); err != nil {
			break
		}
		if _, err = s.decodeSquareMute(ctx, index, record); err != nil {
			break
		}
	}
	return errors.Join(err, rows.Err(), rows.Close())
}

// SquareExchange is called only with the secured native peer's event key.
func (s *Service) SquareExchange(ctx context.Context, sender string, value squares.Exchange) (squares.Exchange, error) {
	result := squares.Exchange{Domain: squares.Domain, Scopes: []string{}}
	if _, err := squares.Encode(value); err != nil || value.Domain != squares.Domain || value.Ack != "" || !squares.ValidPublic(sender) {
		return result, squares.ErrPost
	}
	if !s.squareAllowed() {
		return result, ErrSquareDisabled
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return result, err
	}
	defer release()
	a.squares.mu.Lock()
	for scope := range a.squares.joined {
		result.Scopes = append(result.Scopes, scope)
	}
	s.updateSquarePeer(a, sender, value.Scopes, value.Frame == nil)
	a.squares.mu.Unlock()
	sort.Strings(result.Scopes)
	if value.Frame != nil {
		found := false
		for _, scope := range value.Scopes {
			if scope == value.Frame.Scope() {
				found = true
			}
		}
		if !found {
			return result, ErrSquareConsent
		}
		if value.Frame.Receive(sender, s.options.Identity.NostrPublicKey().Hex(), time.Now()) != nil {
			return result, squares.ErrHop
		}
		if _, err = s.admitSquare(ctx, a, *value.Frame); err != nil {
			if errors.Is(err, ErrSquareConsent) {
				return result, nil
			}
			return result, err
		}
		result.Ack = value.Frame.Post.ID.Hex()
		s.squareSignal(a)
	}
	s.squareSignal(a)
	return result, nil
}
