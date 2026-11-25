package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseTagProducesConsistentVersionPlan(t *testing.T) {
	for _, tc := range []struct {
		tag, version, numeric string
		snapshot, prerelease  bool
	}{
		{"u1-complete", "0.0.1-u1", "0.0.1.0", true, true},
		{"b0-complete", "0.1.0-b0", "0.1.0.0", true, true},
		{"b9-complete", "0.10.0-b9", "0.10.0.0", true, true},
		{"v0.2.3", "0.2.3", "0.2.3.0", false, true},
		{"v1.0.0", "1.0.0", "1.0.0.0", false, false},
		{"v2.10.4-rc.2+build.7", "2.10.4-rc.2+build.7", "2.10.4.0", false, true},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			var output bytes.Buffer
			if err := run([]string{"--tag", tc.tag}, &output); err != nil {
				t.Fatal(err)
			}
			var plan struct {
				Tag, Version, NumericVersion string
				Snapshot, Prerelease         bool
			}
			if err := json.Unmarshal(output.Bytes(), &plan); err != nil {
				t.Fatal(err)
			}
			if plan.Tag != tc.tag || plan.Version != tc.version || plan.NumericVersion != tc.numeric || plan.Snapshot != tc.snapshot || plan.Prerelease != tc.prerelease {
				t.Fatalf("plan = %+v", plan)
			}
		})
	}
}

func TestReleaseTagRejectsMalformedOrUnrepresentableVersion(t *testing.T) {
	for _, tag := range []string{"", "main", "v1.2", "v01.2.3", "v1.2.3-01", "v1.2.3-rc..1", "v65536.0.0", "b10-complete", "b0-complete;echo injected", "v1.2.3\nother=value", "v1.2.3+", strings.Repeat("v", 100)} {
		var output bytes.Buffer
		if err := run([]string{"--tag", tag}, &output); err == nil || output.Len() != 0 {
			t.Fatalf("tag %q produced a usable plan: %q %v", tag, output.String(), err)
		}
	}
}

func TestReleasePlanAppendsValidatedGitHubOutputs(t *testing.T) {
	directory := t.TempDir()
	file := filepath.Join(directory, "step-output")
	if err := os.WriteFile(file, []byte("earlier=value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := run([]string{"--tag", "b0-complete", "--github-output", file}, &output); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	content, err := root.ReadFile("step-output")
	if err != nil || string(content) != "earlier=value\nversion=0.1.0-b0\nnumericVersion=0.1.0.0\nsnapshot=true\nprerelease=true\n" {
		t.Fatalf("step output = %q %v", content, err)
	}
	output.Reset()
	if err := run([]string{"--tag", "bad\nversion=injected", "--github-output", file}, &output); err == nil || output.Len() != 0 {
		t.Fatalf("invalid tag created output: %s %v", output.String(), err)
	}
	after, err := root.ReadFile("step-output")
	if err != nil || !bytes.Equal(content, after) {
		t.Fatalf("invalid tag changed step outputs: %q %v", after, err)
	}
}
