package snapshot

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	"github.com/tanzir71/beacon/internal/squares"
)

var ErrTransferUnavailable = errors.New("saved-site transport is unavailable")

type RoundTrip func(context.Context, string, *http.Request) (*http.Response, error)
type Progress struct {
	Phase       string
	ID          string
	Done, Total int64
}

// Download owns no dial or worker. Its caller supplies a cancellable root job
// and the existing admitted native transport. Every verified byte persists.
func (s *Store) Download(ctx context.Context, peer, slug string, roundTrip RoundTrip, progress func(Progress)) (SavedSite, error) {
	return s.download(ctx, peer, peer, slug, "/_beacon/snapshots/"+slug, nil, roundTrip, progress)
}

func (s *Store) DownloadCopy(ctx context.Context, provider string, offer Offer, roundTrip RoundTrip, progress func(Progress)) (SavedSite, error) {
	if !offer.Valid() {
		return SavedSite{}, ErrInvalid
	}
	return s.download(ctx, provider, offer.Signer, offer.Slug, offer.Path(), &offer, roundTrip, progress)
}

func SquareOffer(c squares.Copy) (Offer, error) {
	o := Offer{ID: c.ID, Signer: c.Signer, Slug: c.Slug, Name: c.Name, AsOf: c.AsOf, Bytes: c.Bytes, Nonce: c.Nonce}
	if !c.Valid() || !o.Valid() {
		return Offer{}, ErrInvalid
	}
	return o, nil
}
func (s *Store) DownloadSquareCopy(ctx context.Context, provider string, c squares.Copy, roundTrip RoundTrip, progress func(Progress)) (SavedSite, error) {
	o, err := SquareOffer(c)
	if err != nil {
		return SavedSite{}, err
	}
	return s.download(ctx, provider, o.Signer, o.Slug, c.Path(), &o, roundTrip, progress)
}
func (s *Store) DownloadSquareSite(ctx context.Context, provider string, site squares.Site, roundTrip RoundTrip, progress func(Progress)) (SavedSite, error) {
	if !site.Valid() || site.Type != "static" {
		return SavedSite{}, ErrInvalid
	}
	return s.download(ctx, provider, provider, site.Slug, site.SnapshotPath(), nil, roundTrip, progress)
}

func (s *Store) download(ctx context.Context, provider, peer, slug, root string, expected *Offer, roundTrip RoundTrip, progress func(Progress)) (SavedSite, error) {
	if roundTrip == nil || !ValidHash(provider) || !ValidHash(peer) || slug == "" || len(slug) > 512 || scanner.Slug(slug) != slug {
		return SavedSite{}, ErrInvalid
	}
	report := func(p Progress) {
		if progress != nil {
			progress(p)
		}
	}
	request := func(method, path string, limit int, object bool) (*http.Response, []byte, error) {
		requestContext := ctx
		if object {
			requestContext = peerhttp.FileContext(ctx, int64(limit))
		}
		r, err := http.NewRequestWithContext(requestContext, method, "http://"+provider+path, nil)
		if err != nil {
			return nil, nil, err
		}
		response, err := roundTrip(ctx, provider, r)
		if err != nil {
			return nil, nil, errors.Join(ErrTransferUnavailable, err)
		}
		if response == nil || response.Body == nil {
			return nil, nil, ErrInvalid
		}
		defer func() { _ = response.Body.Close() }()
		data, err := io.ReadAll(io.LimitReader(response.Body, int64(limit)+1))
		if err != nil || len(data) > limit {
			return nil, nil, ErrInvalid
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			if response.StatusCode == http.StatusServiceUnavailable || response.StatusCode == http.StatusTooManyRequests {
				return nil, nil, ErrTransferUnavailable
			}
			return nil, nil, ErrInvalid
		}
		return response, data, nil
	}
	report(Progress{Phase: "capture"})
	_, wire, err := request(http.MethodPost, root, 4096, false)
	if err != nil {
		return SavedSite{}, err
	}
	var publication Publication
	decode := func(data []byte) error {
		if json.Unmarshal(data, &publication) != nil {
			return ErrInvalid
		}
		job, err := hex.DecodeString(publication.Job)
		if err != nil || len(job) != 16 || hex.EncodeToString(job) != publication.Job {
			return ErrInvalid
		}
		return nil
	}
	if err := decode(wire); err != nil {
		return SavedSite{}, err
	}
	job := publication.Job
	for publication.State == "running" {
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return SavedSite{}, ctx.Err()
		case <-timer.C:
		}
		_, wire, err = request(http.MethodGet, root+"/"+job, 4096, false)
		if err != nil {
			return SavedSite{}, err
		}
		if err := decode(wire); err != nil || publication.Job != job {
			return SavedSite{}, ErrInvalid
		}
	}
	if publication.State != "ready" || !ValidHash(publication.ID) || publication.ManifestBytes < 1 || publication.ManifestBytes > MaxManifestBytes || publication.ContentBytes < 0 || publication.ContentBytes > MaxTotalBytes {
		return SavedSite{}, ErrInvalid
	}
	if expected != nil && (publication.ID != expected.ID || publication.Job != expected.Nonce) {
		return SavedSite{}, ErrInvalid
	}
	proof, localErr := s.transferProof(ctx, publication.ID)
	if localErr != nil && !errors.Is(localErr, ErrMissing) {
		return SavedSite{}, localErr
	}
	if localErr == nil && (proof.Signer != peer || proof.Manifest.Slug != slug || len(proof.Wire) != publication.ManifestBytes || proof.Total != publication.ContentBytes) {
		return SavedSite{}, ErrInvalid
	}
	var copy SavedSite
	if errors.Is(localErr, ErrMissing) {
		staged, err := s.StartIncoming(ctx, peer, slug, publication.ID, publication.ManifestBytes)
		if err != nil {
			return SavedSite{}, err
		}
		for len(staged.Data) < staged.Total {
			report(Progress{"manifest", publication.ID, int64(len(staged.Data)), int64(staged.Total)})
			size := min(ChunkBytes, staged.Total-len(staged.Data))
			response, data, err := request(http.MethodGet, root+"/"+job+"/manifest?offset="+strconv.Itoa(len(staged.Data))+"&size="+strconv.Itoa(size), size, true)
			if err != nil {
				return SavedSite{}, err
			}
			if len(data) != size || response.Header.Get("X-Beacon-Snapshot-ID") != publication.ID || response.Header.Get("X-Beacon-Snapshot-Bytes") != strconv.Itoa(staged.Total) {
				return SavedSite{}, ErrInvalid
			}
			staged, err = s.AppendIncoming(ctx, peer, slug, publication.ID, len(staged.Data), data)
			if err != nil {
				return SavedSite{}, err
			}
		}
		copy, err = s.PromoteIncoming(ctx, peer, slug)
		if err != nil {
			// Unverified manifest bytes must not poison a later attempt from a
			// different keeper offering the same signed ID. Verified chunks stay.
			if errors.Is(err, ErrInvalid) && ctx.Err() == nil {
				if discardErr := s.DiscardIncoming(ctx, peer, slug); discardErr != nil {
					return SavedSite{}, errors.Join(err, discardErr)
				}
			}
			return SavedSite{}, err
		}
	} else {
		copy = savedSite(proof, false)
	}
	if copy.Bytes != publication.ContentBytes {
		return SavedSite{}, ErrInvalid
	}
	if expected != nil && (copy.Peer != expected.Signer || copy.Slug != expected.Slug || copy.Name != expected.Name || copy.AsOf != expected.AsOf || copy.Bytes != expected.Bytes) {
		return SavedSite{}, ErrInvalid
	}
	missing, err := s.Missing(ctx, copy.ID)
	if err != nil {
		return SavedSite{}, err
	}
	proof, err = s.transferProof(ctx, copy.ID)
	if err != nil {
		return SavedSite{}, err
	}
	// Deduplicated repeated chunks make physical transfer bytes differ from file
	// bytes. Progress uses unique signed chunk bytes for a truthful denominator.
	var total int64
	for _, size := range proof.Chunks {
		total += int64(size)
	}
	done := total
	for _, hash := range missing {
		done -= int64(proof.Chunks[hash])
	}
	for _, hash := range missing {
		report(Progress{"files", copy.ID, done, total})
		_, data, err := request(http.MethodGet, root+"/"+job+"/chunk?hash="+hash, proof.Chunks[hash], true)
		if err != nil {
			return SavedSite{}, err
		}
		if err := s.PutChunk(ctx, copy.ID, hash, data); err != nil {
			return SavedSite{}, err
		}
		done += int64(len(data))
	}
	report(Progress{"verifying", copy.ID, done, total})
	return s.Finish(ctx, copy.ID)
}

func (s *Store) transferProof(ctx context.Context, id string) (Verified, error) {
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return Verified{}, err
	}
	defer release()
	_, proof, err := s.manifest(ctx, s.db, id)
	return proof, err
}
