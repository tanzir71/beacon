package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestDraftGuardCreatesOnlyAfterProvedAbsenceAndRechecks(t *testing.T) {
	var calls []string
	command := func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if len(calls) == 1 {
			return []byte(`[[{"tag_name":"v0.0.1","draft":false,"prerelease":true}],[]]`), nil
		}
		if len(calls) == 2 {
			return nil, nil
		}
		return []byte(`[[{"tag_name":"b0-complete","draft":true,"prerelease":true}]]`), nil
	}
	if err := guard(context.Background(), "owner/beacon", "b0-complete", true, true, command); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 || !strings.Contains(calls[0], "--paginate --slurp") || !strings.Contains(calls[1], "--draft --prerelease=true --latest=false --verify-tag --generate-notes") || calls[0] != calls[2] {
		t.Fatalf("incorrect guarded creation: %v", calls)
	}
}

func TestDraftGuardRefusesUnprovedOrPublishedState(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		create     bool
		fail       bool
	}{
		{"existing draft", `[[{"tag_name":"b0-complete","draft":true,"prerelease":true}]]`, true, false},
		{"draft on later page", `[[{"tag_name":"v0.0.1","draft":false}],[{"tag_name":"b0-complete","draft":true,"prerelease":true}]]`, false, false},
		{"published", `[[{"tag_name":"b0-complete","draft":false,"prerelease":true}]]`, true, true},
		{"unknown draft", `[[{"tag_name":"b0-complete","prerelease":true}]]`, true, true},
		{"unknown prerelease", `[[{"tag_name":"b0-complete","draft":true}]]`, true, true},
		{"wrong prerelease", `[[{"tag_name":"b0-complete","draft":true,"prerelease":false}]]`, true, true},
		{"missing without create", `[[]]`, false, true},
		{"unknown pages", `null`, true, true},
		{"absent page", `[]`, true, true},
		{"null page", `[null]`, true, true},
		{"unknown tag", `[[{"draft":true}]]`, true, true},
		{"duplicate target", `[[{"tag_name":"b0-complete","draft":true,"prerelease":true}],[{"tag_name":"b0-complete","draft":true,"prerelease":true}]]`, true, true},
		{"malformed", `not JSON`, true, true},
		{"trailing record", `[[]] {}`, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			command := func(_ context.Context, _ string, args ...string) ([]byte, error) {
				calls++
				if args[0] != "api" {
					t.Fatal("unproved state reached mutation")
				}
				return []byte(tc.data), nil
			}
			err := guard(context.Background(), "owner/beacon", "b0-complete", tc.create, true, command)
			if (err != nil) != tc.fail || calls != 1 {
				t.Fatalf("guard error %v, calls %d", err, calls)
			}
		})
	}
}

func TestDraftGuardNeverTreatsCommandFailureAsAbsence(t *testing.T) {
	for _, phase := range []string{"list", "create", "recheck"} {
		t.Run(phase, func(t *testing.T) {
			calls := 0
			command := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
				calls++
				if (phase == "list" && calls == 1) || (phase == "create" && calls == 2) || (phase == "recheck" && calls == 3) {
					return nil, errors.New("fixture authentication/network failure")
				}
				return []byte(`[[]]`), nil
			}
			if err := guard(context.Background(), "owner/beacon", "b0-complete", true, true, command); err == nil {
				t.Fatal("failed release request accepted")
			}
			want := map[string]int{"list": 1, "create": 2, "recheck": 3}[phase]
			if calls != want {
				t.Fatalf("failed %s made %d calls, want %d", phase, calls, want)
			}
		})
	}
}

func TestDraftGuardRequiresCreationPostcondition(t *testing.T) {
	for _, state := range []string{`[[]]`, `[[{"tag_name":"b0-complete","draft":false,"prerelease":true}]]`} {
		calls := 0
		command := func(context.Context, string, ...string) ([]byte, error) {
			calls++
			if calls == 3 {
				return []byte(state), nil
			}
			return []byte(`[[]]`), nil
		}
		if err := guard(context.Background(), "owner/beacon", "b0-complete", true, true, command); err == nil {
			t.Fatal("creation accepted without a matching draft")
		}
	}
}

func TestDraftGuardBoundsAPIAndCommandOutput(t *testing.T) {
	data := strings.Repeat(" ", maximumListBytes+1)
	command := func(context.Context, string, ...string) ([]byte, error) { return []byte(data), nil }
	if err := guard(context.Background(), "owner/beacon", "b0-complete", true, true, command); err == nil {
		t.Fatal("oversized API list accepted")
	}
	var output boundedOutput
	reader := struct{ io.Reader }{strings.NewReader(data)}
	if _, err := io.Copy(&output, reader); err == nil || output.buffer.Len() > maximumListBytes {
		t.Fatal("command output bound bypassed")
	}
}

func TestDraftGuardValidatesArgumentsBeforeAnyCommand(t *testing.T) {
	for _, tc := range [][2]string{{"../other", "b0-complete"}, {"owner/beacon", "--draft=false"}, {"owner/beacon", "v1.0.0\ninjected"}} {
		command := func(context.Context, string, ...string) ([]byte, error) {
			t.Fatal("invalid input reached command")
			return nil, nil
		}
		if err := guard(context.Background(), tc[0], tc[1], true, true, command); err == nil {
			t.Fatal("invalid guard input accepted")
		}
	}
}
