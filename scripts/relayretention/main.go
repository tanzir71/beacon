// relayretention measures S7 gift-wrap acceptance and subsequent exact readback.
// It uses disposable identities owned by the probe, never contacts another person,
// and never edits installed defaults. Recheck cannot publish or approve sources.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"fiatjaf.com/nostr/nip59"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/platform/statelock"
)

type observation struct {
	Mode             string    `json:"mode,omitempty"`
	StartedAt        time.Time `json:"started_at"`
	FinishedAt       time.Time `json:"finished_at"`
	Verified         bool      `json:"exact_readback_verified"`
	Absent           bool      `json:"exact_query_finished_without_event"`
	RetentionSeconds int64     `json:"observed_retention_floor_seconds"`
	Failure          string    `json:"failure,omitempty"`
	Reconciled       bool      `json:"retained_set_reconciled,omitempty"`
	StoreVerified    bool      `json:"encrypted_store_message_verified,omitempty"`
	WaitedForTraffic bool      `json:"waited_for_shared_traffic,omitempty"`
}

type sample struct {
	Endpoint       string        `json:"endpoint"`
	EventID        string        `json:"event_id"`
	RumorID        string        `json:"rumor_id"`
	BodySHA256     string        `json:"body_sha256"`
	EventCreatedAt int64         `json:"randomized_event_created_at"`
	AttemptedAt    time.Time     `json:"publish_attempted_at"`
	AcceptedAt     *time.Time    `json:"positive_ok_at,omitempty"`
	PublishFailure string        `json:"publish_failure,omitempty"`
	Observations   []observation `json:"observations"`
}

type manifest struct {
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	Sender    string    `json:"disposable_sender"`
	Recipient string    `json:"disposable_recipient"`
	Samples   []sample  `json:"samples"`
}

func reportedFailure(err error) string {
	value := err.Error()
	if len(value) > 512 {
		value = value[:512] + " (truncated)"
	}
	return value
}

func decodeBounded(reader io.Reader, limit int64, value any) error {
	wire, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return err
	}
	if int64(len(wire)) > limit {
		return errors.New("research document exceeds its bound")
	}
	decoder := json.NewDecoder(bytes.NewReader(wire))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("trailing research document")
	}
	return nil
}

func candidateURLs(reader io.Reader) ([]string, error) {
	var document struct {
		Version int      `json:"version"`
		URLs    []string `json:"candidates"`
	}
	if err := decodeBounded(reader, 32768, &document); err != nil {
		return nil, err
	}
	if document.Version != 1 || len(document.URLs) < 1 || len(document.URLs) > 5 {
		return nil, errors.New("supply one to five explicit candidates")
	}
	seen := map[string]bool{}
	for _, endpoint := range document.URLs {
		u, err := url.Parse(endpoint)
		if err != nil || len(endpoint) > 2048 || u.Scheme != "wss" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || seen[endpoint] {
			return nil, errors.New("candidate must be a distinct WSS URL without credentials/query/fragment")
		}
		seen[endpoint] = true
	}
	return document.URLs, nil
}

func save(directory string, value manifest) error {
	wire, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, ".observations-*")
	if err != nil {
		return err
	}
	defer func() { _ = file.Close(); _ = os.Remove(file.Name()) }()
	if _, err := file.Write(append(wire, '\n')); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(directory, "observations.json"))
}

func approveResearch(ctx context.Context, book *addressbook.Book, id *identity.Identity, endpoints []string, now time.Time) error {
	// This signer is a disposable research identity, never a product default issuer.
	seed := addressbook.SeedManifest{Version: 2, ID: "s7-retention-research", Name: "S7 disposable retention research", IssuedAt: now.Unix(), ExpiresAt: now.Add(30 * 24 * time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, InternetEndpoints: endpoints}
	wire, err := addressbook.CreateSeedBundle(ctx, id, seed, now)
	if err != nil {
		return err
	}
	review, err := addressbook.ReviewSeedBundle(wire, now)
	if err != nil {
		return err
	}
	_, err = book.ImportSeedBundle(ctx, wire, review.Digest, now)
	return err
}

func createSamples(ctx context.Context, sender, recipient *identity.Identity, endpoints []string) (manifest, []nostr.Event, error) {
	value := manifest{Version: 1, CreatedAt: time.Now().UTC(), Sender: sender.NostrPublicKey().Hex(), Recipient: recipient.NostrPublicKey().Hex()}
	packets := make([]nostr.Event, 0, len(endpoints))
	for _, endpoint := range endpoints {
		var random [32]byte
		if _, err := rand.Read(random[:]); err != nil {
			return manifest{}, nil, err
		}
		// No person, installation identifier or local file content is transmitted.
		body := "Beacon S7 disposable retention observation " + hex.EncodeToString(random[:])
		_, event, err := nip17.PrepareMessage(ctx, body, nil, sender.Signer(), recipient.NostrPublicKey(), nil)
		if err != nil {
			return manifest{}, nil, err
		}
		rumor, err := unwrap(ctx, recipient, event)
		if err != nil {
			return manifest{}, nil, err
		}
		digest := sha256.Sum256([]byte(body))
		value.Samples = append(value.Samples, sample{Endpoint: endpoint, EventID: event.ID.Hex(), RumorID: rumor.ID.Hex(), BodySHA256: hex.EncodeToString(digest[:]), EventCreatedAt: int64(event.CreatedAt), Observations: []observation{}})
		packets = append(packets, event)
	}
	return value, packets, nil
}

func unwrap(ctx context.Context, recipient *identity.Identity, event nostr.Event) (nostr.Event, error) {
	return nip59.GiftUnwrap(event, func(other nostr.PubKey, ciphertext string) (string, error) {
		return recipient.Signer().Decrypt(ctx, ciphertext, other)
	})
}

func verifyReadback(ctx context.Context, recipient *identity.Identity, sender string, expected sample, event nostr.Event) error {
	if event.Kind != nostr.KindGiftWrap || event.ID.Hex() != expected.EventID || event.ID != event.GetID() || !event.VerifySignature() || len(event.Tags) != 1 || len(event.Tags[0]) != 2 || event.Tags[0][0] != "p" || event.Tags[0][1] != recipient.NostrPublicKey().Hex() {
		return errors.New("readback is not the exact signed recipient gift wrap")
	}
	rumor, err := unwrap(ctx, recipient, event)
	if err != nil {
		return errors.New("readback could not authenticate/decrypt its seal and rumor")
	}
	digest := sha256.Sum256([]byte(rumor.Content))
	if rumor.Kind != nostr.KindDirectMessage || rumor.PubKey.Hex() != sender || rumor.ID.Hex() != expected.RumorID || hex.EncodeToString(digest[:]) != expected.BodySHA256 {
		return errors.New("readback decrypted to a different message")
	}
	return nil
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("relayretention", flag.ContinueOnError)
	flags.SetOutput(stderr)
	mode := flags.String("mode", "", "publish once, recheck an exact ID, or recover through a fresh encrypted Events store")
	state := flags.String("state", "", "dedicated research directory; publish requires a new directory")
	candidateFile := flags.String("candidates", "", "explicit candidate JSON; publish only")
	selected := flags.String("endpoint", "", "recheck/recover only this exact endpoint already present in research state")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || len(*selected) > 2048 || *state == "" || (*mode != "publish" && *mode != "recheck" && *mode != "recover") || (*mode == "publish" && (*candidateFile == "" || *selected != "")) || (*mode != "publish" && *candidateFile != "") {
		return errors.New("use -mode publish -candidates FILE -state NEW_DIRECTORY, or -mode recheck|recover -state DIRECTORY [-endpoint EXISTING_ENDPOINT]")
	}
	directory, err := filepath.Abs(*state)
	if err != nil {
		return err
	}
	var endpoints []string
	if *mode == "publish" {
		file, err := os.Open(*candidateFile)
		if err != nil {
			return err
		}
		endpoints, err = candidateURLs(file)
		if err := errors.Join(err, file.Close()); err != nil {
			return err
		}
		if err := os.Mkdir(directory, 0700); err != nil {
			return fmt.Errorf("publish requires a fresh research directory: %w", err)
		}
	} else if _, err := os.Stat(filepath.Join(directory, "observations.json")); err != nil {
		return err
	}
	lock, err := statelock.Acquire(directory)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	load := identity.Load
	if *mode == "publish" {
		load = identity.Open
	}
	sender, err := load(filepath.Join(directory, "sender.key"))
	if err != nil {
		return err
	}
	recipient, err := load(filepath.Join(directory, "recipient.key"))
	if err != nil {
		return err
	}
	var value manifest
	var packets []nostr.Event
	if *mode == "publish" {
		value, packets, err = createSamples(ctx, sender, recipient, endpoints)
		if err != nil {
			return err
		}
	} else {
		file, err := os.Open(filepath.Join(directory, "observations.json"))
		if err != nil {
			return err
		}
		err = decodeBounded(file, 1<<20, &value)
		if err := errors.Join(err, file.Close()); err != nil {
			return err
		}
		if value.Version != 1 || value.Sender != sender.NostrPublicKey().Hex() || value.Recipient != recipient.NostrPublicKey().Hex() || len(value.Samples) < 1 || len(value.Samples) > 5 {
			return errors.New("research manifest does not match its disposable identities")
		}
		matched := *selected == ""
		for _, item := range value.Samples {
			target := *selected == "" || item.Endpoint == *selected
			if item.Endpoint == *selected {
				matched = true
				if item.AcceptedAt == nil {
					return errors.New("selected endpoint has no accepted research event")
				}
			}
			if len(item.Observations) > 32 || target && len(item.Observations) >= 32 {
				return errors.New("research revisit bound reached")
			}
		}
		if !matched {
			return errors.New("selected endpoint is not present in existing research state")
		}
	}
	// Each simulated installation retains its signed approvals and durable retry
	// ledger. Recheck never turns editable observations back into source grants.
	books := make([]*addressbook.Book, 2)
	for index, id := range []*identity.Identity{sender, recipient} {
		books[index], err = addressbook.Open(ctx, filepath.Join(directory, fmt.Sprintf("sources-%d.db", index)), id)
		if err != nil {
			return err
		}
		defer func(book *addressbook.Book) { _ = book.Close() }(books[index])
		if *mode == "publish" {
			if err := approveResearch(ctx, books[index], id, endpoints, value.CreatedAt); err != nil {
				return err
			}
		}
	}
	connections, traffic := policy.NewConnectionBudget(), policy.NewTrafficBudget()
	index, id := 0, sender
	if *mode != "publish" {
		index, id = 1, recipient
	}
	transport := internet.New(books[index], connections, traffic, func() bool { return ctx.Err() == nil }, internet.Options{StateDirectory: directory})
	routes, err := books[index].InternetSeedRoutes(ctx, time.Now())
	if err != nil {
		return err
	}
	if *mode == "publish" {
		if len(routes) != len(value.Samples) {
			return errors.New("reviewed research candidates did not produce one route per sample")
		}
		// A fresh book contains only this explicitly approved candidate set. Bind
		// samples to its SDK-canonical URLs before any network attempt, including
		// normalization of root slashes, host case and the default WSS port.
		for n := range value.Samples {
			value.Samples[n].Endpoint = routes[n].URL
		}
	}
	for n := range value.Samples {
		item := &value.Samples[n]
		if *selected != "" && item.Endpoint != *selected {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		var route *addressbook.InternetSeedRoute
		for r := range routes {
			if routes[r].URL == item.Endpoint {
				route = &routes[r]
				break
			}
		}
		if route == nil {
			return errors.New("research endpoint has no current signed source approval")
		}
		if *mode == "publish" {
			// Persist the attempted boundary before network I/O. A crashed publish
			// cannot be replayed by rerunning this command against the same state.
			item.AttemptedAt = time.Now().UTC()
			if err := save(directory, value); err != nil {
				return err
			}
			accepted, err := observe(ctx, transport, *route, id, &packets[n], item.EventID, nil)
			if err == nil && !accepted {
				err = errors.New("publication finished without a matching positive OK")
			}
			if err != nil {
				item.PublishFailure = reportedFailure(err)
			} else {
				now := time.Now().UTC()
				item.AcceptedAt = &now
			}
		} else {
			if item.AcceptedAt == nil {
				continue
			}
			observation := observation{Mode: *mode, StartedAt: time.Now().UTC()}
			var verified bool
			var err error
			if *mode == "recover" {
				var result recoveryResult
				result, err = recoverStored(ctx, directory, transport, *route, recipient, value.Sender, *item, traffic)
				verified, observation.Reconciled, observation.WaitedForTraffic = result.verified, result.reconciled, result.waitedForTraffic
				observation.StoreVerified = verified && err == nil
			} else {
				verified, err = observe(ctx, transport, *route, id, nil, item.EventID, func(ctx context.Context, event nostr.Event) error {
					return verifyReadback(ctx, recipient, value.Sender, *item, event)
				})
			}
			observation.FinishedAt = time.Now().UTC()
			observation.Verified = verified && err == nil
			observation.Absent = *mode == "recheck" && !verified && err == nil
			if err != nil {
				observation.Failure = reportedFailure(err)
			}
			if observation.Verified && !observation.StartedAt.Before(*item.AcceptedAt) {
				observation.RetentionSeconds = int64(observation.StartedAt.Sub(*item.AcceptedAt) / time.Second)
			}
			item.Observations = append(item.Observations, observation)
		}
		if err := save(directory, value); err != nil {
			return err
		}
	}
	report := struct {
		Selected    string                  `json:"selected_endpoint,omitempty"`
		Manifest    manifest                `json:"observation"`
		Connections policy.ConnectionCounts `json:"connections_after_join"`
		Traffic     policy.TrafficSnapshot  `json:"traffic_after_join"`
	}{*selected, value, connections.Snapshot(), traffic.Snapshot()}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
