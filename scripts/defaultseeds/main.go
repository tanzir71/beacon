// Command defaultseeds prepares compiled SDK-signed public internet seed data.
// It performs no network I/O, product signing, release or publication.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func main() {
	flags := flag.NewFlagSet("defaultseeds", flag.ContinueOnError)
	manifest := flags.String("manifest", "", "exact reviewed unsigned internet manifest JSON")
	key := flags.String("key", "", "dedicated curator key file in trusted private local storage")
	newKey := flags.Bool("new-key", false, "create a new dedicated key; refuses an existing key file")
	output := flags.String("output", "", "new public compiled-document path; existing files are never replaced")
	if err := flags.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if flags.NArg() != 0 || *manifest == "" || *key == "" || *output == "" {
		flags.Usage()
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := publish(ctx, *manifest, *key, *output, *newKey, time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func publish(ctx context.Context, manifestPath, keyPath, outputPath string, newKey bool, now time.Time) error {
	if _, err := os.Lstat(outputPath); !errors.Is(err, os.ErrNotExist) {
		return errors.New("public output path must not exist")
	}
	f, err := os.Open(manifestPath)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return errors.New("manifest must be a regular file")
	}
	wire, err := io.ReadAll(io.LimitReader(f, addressbook.MaxSeedBundleBytes+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	var m addressbook.SeedManifest
	if len(wire) > addressbook.MaxSeedBundleBytes || json.Unmarshal(wire, &m) != nil || m.Version != 2 || m.ID != "beacon-default-internet" || len(m.Entries) != 0 || len(m.Resources) != 0 || len(m.ReachFrom) != 0 || len(m.InternetEndpoints) < 3 || len(m.InternetEndpoints) > 5 {
		return errors.New("manifest must be the reviewed three-to-five address internet-only default list")
	}
	var curator *identity.Identity
	if newKey {
		if _, err := os.Lstat(keyPath); !errors.Is(err, os.ErrNotExist) {
			return errors.New("new curator key path must not exist")
		}
		curator, err = identity.Open(keyPath)
	} else {
		curator, err = identity.Load(keyPath)
	}
	if err != nil {
		return err
	}
	// The existing strict parser rejects duplicate/aliased fields and all invalid
	// dates, profiles, endpoints and canonical structures before SDK signing.
	bundle, err := addressbook.SignSeedManifest(ctx, curator, wire, now)
	if err != nil {
		return err
	}
	document, err := json.MarshalIndent(struct {
		Version int             `json:"version"`
		Signers []string        `json:"signers"`
		Bundle  json.RawMessage `json:"bundle"`
	}{1, []string{curator.NostrPublicKey().Hex()}, bundle}, "", "  ")
	if err != nil {
		return err
	}
	document = append(document, '\n')
	if _, review, err := addressbook.ReviewBundledInternetSeeds(document, now); err != nil || !review.Valid {
		return errors.New("compiled SDK seed document verification failed")
	}
	out, err := os.OpenFile(outputPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		_ = out.Close()
		if !keep {
			_ = os.Remove(outputPath)
		}
	}()
	if _, err := out.Write(document); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	keep = true
	return nil
}
