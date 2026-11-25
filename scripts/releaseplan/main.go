// Command releaseplan normalizes milestone and semantic tags for every builder.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var semanticTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$`)

type releasePlan struct {
	Tag            string `json:"tag"`
	Version        string `json:"version"`
	NumericVersion string `json:"numericVersion"`
	Snapshot       bool   `json:"snapshot"`
	Prerelease     bool   `json:"prerelease"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string, output io.Writer) error {
	flags := flag.NewFlagSet("releaseplan", flag.ContinueOnError)
	flags.SetOutput(output)
	tag := flags.String("tag", "", "u1-complete, b0-complete through b9-complete, or a v-prefixed semantic version")
	githubOutput := flags.String("github-output", "", "append validated values to an existing GitHub step output file")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || len(*tag) > 64 {
		return errors.New("invalid release tag")
	}
	plan := releasePlan{Tag: *tag}
	if *tag == "u1-complete" {
		plan.Version, plan.NumericVersion = "0.0.1-u1", "0.0.1.0"
		plan.Snapshot, plan.Prerelease = true, true
	} else if len(*tag) == len("b0-complete") && (*tag)[0] == 'b' && (*tag)[1] >= '0' && (*tag)[1] <= '9' && (*tag)[2:] == "-complete" {
		milestone := int((*tag)[1] - '0')
		plan.Version = fmt.Sprintf("0.%d.0-b%d", milestone+1, milestone)
		plan.NumericVersion = fmt.Sprintf("0.%d.0.0", milestone+1)
		plan.Snapshot, plan.Prerelease = true, true
	} else {
		match := semanticTag.FindStringSubmatch(*tag)
		if match == nil {
			return errors.New("release tag must identify a milestone or semantic version")
		}
		for _, number := range match[1:4] {
			if _, err := strconv.ParseUint(number, 10, 16); err != nil {
				return errors.New("version cannot be represented by the Windows installer")
			}
		}
		for _, identifier := range strings.Split(match[4], ".") {
			if len(identifier) > 1 && identifier[0] == '0' && strings.Trim(identifier, "0123456789") == "" {
				return errors.New("numeric prerelease identifiers cannot have leading zeroes")
			}
		}
		plan.Version = strings.TrimPrefix(*tag, "v")
		plan.NumericVersion = strings.Join(match[1:4], ".") + ".0"
		plan.Prerelease = match[1] == "0" || match[4] != ""
	}
	if *githubOutput != "" {
		root, err := os.OpenRoot(filepath.Dir(*githubOutput))
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		file, err := root.OpenFile(filepath.Base(*githubOutput), os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			return err
		}
		_, writeErr := fmt.Fprintf(file, "version=%s\nnumericVersion=%s\nsnapshot=%t\nprerelease=%t\n", plan.Version, plan.NumericVersion, plan.Snapshot, plan.Prerelease)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return err
		}
	}
	return json.NewEncoder(output).Encode(plan)
}
