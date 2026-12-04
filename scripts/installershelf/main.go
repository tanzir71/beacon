// installershelf packs actual release artifacts with the runtime's SDK shelf format.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/shelf"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	source := flag.String("source", "", "directory of finalized release installers and checksums.txt")
	output := flag.String("output", "", "new public shelf path outside the source directory")
	version := flag.String("version", "", "exact release version")
	key := flag.String("key", "", "existing private SDK publisher identity; otherwise use BEACON_SHELF_KEY_BASE64")
	initKey := flag.Bool("init-key", false, "create a new private publisher identity and print only its public key")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	if *initKey {
		if *key == "" || *source != "" || *output != "" || *version != "" {
			return errors.New("--init-key requires only --key")
		}
		if _, err := os.Lstat(*key); !errors.Is(err, os.ErrNotExist) {
			return errors.New("new publisher identity must not exist")
		}
		id, err := identity.Open(*key)
		if err != nil {
			return err
		}
		fmt.Println(id.NostrPublicKey().Hex())
		return nil
	}
	if *source == "" || *output == "" || *version == "" {
		return errors.New("require --source, --output and --version")
	}
	var id *identity.Identity
	var err error
	if *key != "" {
		id, err = identity.Load(*key)
	} else {
		encoded, decodeErr := base64.StdEncoding.DecodeString(os.Getenv("BEACON_SHELF_KEY_BASE64"))
		_ = os.Unsetenv("BEACON_SHELF_KEY_BASE64")
		defer clear(encoded)
		if decodeErr != nil || len(encoded) != 64 {
			return errors.New("require a valid private shelf publisher secret")
		}
		var secret nostr.SecretKey
		defer clear(secret[:])
		if _, err := hex.Decode(secret[:], encoded); err != nil {
			return errors.New("invalid shelf publisher secret")
		}
		id, err = identity.FromSecret(secret)
	}
	if err != nil {
		return err
	}
	src, err := filepath.Abs(*source)
	if err != nil {
		return err
	}
	dst, err := filepath.Abs(*output)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(src, dst)
	if err != nil || rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("output must be outside the installer source directory")
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		return errors.New("output must not exist")
	}
	stage, err := os.CreateTemp(filepath.Dir(dst), ".installer-shelf-")
	if err != nil {
		return err
	}
	defer func() { _ = stage.Close(); _ = os.Remove(stage.Name()) }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	hash := sha256.New()
	proof, err := shelf.Pack(ctx, src, "checksums.txt", *version, id, io.MultiWriter(stage, hash))
	if err != nil {
		return err
	}
	if err := stage.Sync(); err != nil {
		return err
	}
	if err := stage.Close(); err != nil {
		return err
	}
	// Same-directory hard-link publication is exclusive; an existing output wins.
	if err := os.Link(stage.Name(), dst); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		ID      string       `json:"id"`
		Signer  string       `json:"signer"`
		Release string       `json:"release"`
		SHA256  string       `json:"sha256"`
		Files   []shelf.File `json:"files"`
	}{proof.ID, proof.Signer, proof.Manifest.Release, hex.EncodeToString(hash.Sum(nil)), proof.Manifest.Files})
}
