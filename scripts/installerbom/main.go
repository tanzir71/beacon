// installerbom inventories the exact Windows installer inputs without signing,
// publishing, installing or reading signing credentials.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/tanzir71/beacon/scripts/internal/releasebom"
)

func run(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("installerbom", flag.ContinueOnError)
	installer := flags.String("installer", "", "compiled installer, read only")
	payload := flags.String("payload", "", "exact Inno SourceDir containing the two signed payload executables")
	output := flags.String("output", "", "new SPDX document beside release artifacts")
	version := flags.String("version", "", "planned installer version")
	syft := flags.String("syft", "syft", "pinned Syft executable")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || *installer == "" || *payload == "" || *output == "" || *version == "" || len(*version) > 64 || *syft == "" {
		return errors.New("require --installer, --payload, --output, --version and --syft")
	}
	name := filepath.Base(*installer)
	if name != "beacon-"+*version+"-windows-amd64-setup.exe" {
		return errors.New("installer name does not match planned version/platform")
	}
	work, err := releasebom.NewWorkspace(*output)
	if err != nil {
		return err
	}
	defer func() { _ = work.Close() }()
	sources := map[string]string{"beacon.exe": filepath.Join(*payload, "beacon.exe"), "beacon-cli.exe": filepath.Join(*payload, "beacon-cli.exe"), "README.md": "README.md", "LICENSE": "LICENSE", name: *installer}
	inputs := map[string]releasebom.Digests{}
	for base, source := range sources {
		digest, err := releasebom.CopyInput(source, filepath.Join(work.Inputs, base))
		if err != nil {
			return err
		}
		inputs[base] = digest
	}
	var modules []string
	for _, base := range []string{"beacon.exe", "beacon-cli.exe"} {
		values, err := releasebom.PayloadModules(filepath.Join(work.Inputs, base), "windows", "amd64")
		if err != nil {
			return err
		}
		modules = append(modules, values...)
	}
	data, err := work.Catalog(ctx, *syft, name, *version, inputs, modules)
	if err != nil {
		return err
	}
	return work.Publish(data)
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
