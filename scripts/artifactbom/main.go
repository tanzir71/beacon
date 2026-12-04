// artifactbom creates SPDX from actual archive/package payloads and binds their
// original container bytes. It does not sign, install or publish artifacts.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/tanzir71/beacon/scripts/internal/releasebom"
)

func run(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("artifactbom", flag.ContinueOnError)
	artifact := flags.String("artifact", "", "existing release archive/package")
	output := flags.String("output", "", "new SPDX output")
	version := flags.String("version", "", "planned release version")
	syft := flags.String("syft", "syft", "pinned Syft executable")
	reader := "bsdtar"
	if runtime.GOOS == "windows" {
		reader = "tar.exe"
	}
	archiveTool := flags.String("archive-tool", reader, "libarchive bsdtar executable; stdout extraction only")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || *artifact == "" || *output == "" || *version == "" || *syft == "" || *archiveTool == "" {
		return errors.New("require --artifact, --output, --version and available Syft/libarchive tools")
	}
	return releasebom.GenerateArtifact(ctx, *artifact, *output, *version, *syft, *archiveTool)
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
