// relayreview is a development-only, read-only S7 private-reader probe. It never
// calls Send/Publish or changes installed app state/defaults. Candidate URLs are
// explicit input data; all network I/O uses the existing signed-source guard.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/platform/statelock"
)

const candidateBytes = 32768

type candidates struct {
	Version int      `json:"version"`
	URLs    []string `json:"candidates"`
}

type result struct {
	Endpoint      string `json:"endpoint"`
	ObservedAt    string `json:"observed_at"`
	ElapsedMillis int64  `json:"elapsed_millis"`
	FreshKey      bool   `json:"fresh_key"`
	ReadOnly      bool   `json:"read_only"`
	Reconciled    bool   `json:"private_reader_reconciled"`
	Unavailable   bool   `json:"retained_set_unavailable"`
	Supported     bool   `json:"transport_supported"`
	Subscription  bool   `json:"private_subscription_sent"`
	Joined        bool   `json:"joined"`
	LocalState    string `json:"local_state_directory,omitempty"`
	Failure       string `json:"failure,omitempty"`
}

func readCandidates(reader io.Reader) ([]string, error) {
	wire, err := io.ReadAll(io.LimitReader(reader, candidateBytes+1))
	if err != nil || len(wire) > candidateBytes {
		return nil, errors.New("candidate document exceeds its bound")
	}
	var input candidates
	decoder := json.NewDecoder(bytes.NewReader(wire))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, errors.New("trailing candidate document")
	}
	if input.Version != 1 || len(input.URLs) == 0 || len(input.URLs) > 5 {
		return nil, errors.New("supply one to five explicit candidate URLs")
	}
	seen := map[string]bool{}
	for _, value := range input.URLs {
		u, err := url.Parse(value)
		if err != nil || len(value) > 2048 || u.Scheme != "wss" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || seen[value] {
			return nil, errors.New("candidate must be a distinct public WSS source without credentials/query/fragment")
		}
		seen[value] = true
	}
	return input.URLs, nil
}

func probe(ctx context.Context, endpoint string, connections *policy.ConnectionBudget, traffic *policy.TrafficBudget) (value result) {
	started := time.Now()
	value.Endpoint, value.ObservedAt, value.ReadOnly = endpoint, started.UTC().Format(time.RFC3339), true
	defer func() { value.ElapsedMillis = time.Since(started).Milliseconds() }()
	fail := func(err error) result { value.Failure = err.Error(); return value }
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	directory, err := os.MkdirTemp("", "beacon-s7-reader-")
	if err != nil {
		return fail(err)
	}
	// Keep the private, fresh research state locally for inspection/revisit. Never
	// use a person's installation or source folder, and never emit key contents.
	value.LocalState = directory
	lock, err := statelock.Acquire(directory)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = lock.Close() }()
	id, err := identity.Open(filepath.Join(directory, "identity.key"))
	if err != nil {
		return fail(err)
	}
	value.FreshKey = true
	book, err := addressbook.Open(ctx, filepath.Join(directory, "contacts.db"), id)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = book.Close() }()
	now := time.Now()
	manifest := addressbook.SeedManifest{Version: 2, ID: "s7-read-only", Name: "S7 read-only fixture", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, InternetEndpoints: []string{endpoint}}
	wire, err := addressbook.CreateSeedBundle(ctx, id, manifest, now)
	if err != nil {
		return fail(err)
	}
	review, err := addressbook.ReviewSeedBundle(wire, now)
	if err != nil {
		return fail(err)
	}
	if _, err := book.ImportSeedBundle(ctx, wire, review.Digest, now); err != nil {
		return fail(err)
	}
	transport := internet.New(book, connections, traffic, func() bool { return ctx.Err() == nil }, internet.Options{StateDirectory: directory})
	value.Supported = transport.Supported()
	// Keep the history store disconnected from every delivery backend. Only the
	// direct private-reader client gets a transport; no Internet manager exists
	// to publish even an automatically generated receipt for unexpected input.
	service := events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(directory, "messages.db")})
	storeContext, stopStore := context.WithCancel(ctx)
	storeDone := make(chan error, 1)
	storeFinished := false
	go func() { storeDone <- service.Run(storeContext) }()
	defer func() {
		stopStore()
		if !storeFinished {
			if err := <-storeDone; err != nil && value.Failure == "" {
				value.Failure = err.Error()
			}
		}
	}()
	invocation, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for !service.Ready() {
		select {
		case err := <-storeDone:
			storeFinished = true
			if err == nil {
				err = errors.New("local history store stopped before initialization")
			}
			return fail(err)
		case <-invocation.Done():
			return fail(errors.New("local history store did not initialize"))
		case <-time.After(10 * time.Millisecond):
		}
	}
	routes, err := book.InternetSeedRoutes(invocation, now)
	if err != nil || len(routes) != 1 {
		return fail(errors.New("reviewed source unavailable"))
	}
	client := events.NewInternetClient(events.InternetClientOptions{Identity: id, Transport: transport, History: service, KeepaliveAllowed: func() bool { return false }})
	done := make(chan error, 1)
	go func() { done <- client.Run(invocation, routes[0]) }()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	finish := func() {
		cancel()
		if err := <-done; err != nil {
			value.Failure = err.Error()
		}
		value.Joined = true
	}
	for {
		select {
		case err := <-done:
			value.Joined = true
			if err != nil {
				return fail(err)
			}
			return fail(errors.New("reader stopped before reconciliation"))
		case <-invocation.Done():
			value.Subscription = client.Ready()
			value.Failure = "private reader did not reconcile within the bounded observation"
			finish()
			return value
		case <-ticker.C:
			value.Subscription = client.Ready()
			value.Unavailable = client.RetainedSetUnavailable()
			if value.Unavailable && value.Subscription {
				finish()
				return value
			}
			if client.Reconciled() {
				value.Reconciled = true
				finish()
				return value
			}
		}
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("relayreview", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("candidates", "", "explicit candidate JSON document; no built-in endpoints")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *path == "" || flags.NArg() != 0 {
		return errors.New("use -candidates FILE for a read-only private-reader probe")
	}
	file, err := os.Open(*path) // #nosec G304 -- explicit development CLI input, read-only and bounded.
	if err != nil {
		return err
	}
	urls, readErr := readCandidates(file)
	if err := errors.Join(readErr, file.Close()); err != nil {
		return err
	}
	connections, traffic := policy.NewConnectionBudget(), policy.NewTrafficBudget()
	results := make([]result, len(urls))
	// One bounded candidate set shares the real global WSS/byte budgets; the
	// policy admits at most four simultaneous connections even with five inputs.
	var workers sync.WaitGroup
	slots := make(chan struct{}, policy.Internet().InternetConnections)
	for index, endpoint := range urls {
		workers.Add(1)
		go func() {
			defer workers.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				results[index] = result{Endpoint: endpoint, ReadOnly: true, Failure: ctx.Err().Error()}
				return
			}
			results[index] = probe(ctx, endpoint, connections, traffic)
		}()
	}
	workers.Wait()
	report := struct {
		Version     int                     `json:"version"`
		Results     []result                `json:"results"`
		Connections policy.ConnectionCounts `json:"connections_after_join"`
		Traffic     policy.TrafficSnapshot  `json:"traffic_after_join"`
	}{1, results, connections.Snapshot(), traffic.Snapshot()}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
