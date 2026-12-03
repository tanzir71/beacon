package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestReadOnlyCandidateBoundarySmoke(t *testing.T) {
	urls, err := readCandidates(strings.NewReader(`{"version":1,"candidates":["wss://reader.example/"]}`))
	if err != nil || len(urls) != 1 {
		t.Fatal(urls, err)
	}
	for _, input := range []string{`{}`, `{"version":1,"candidates":["https://reader.example/"]}`, `{"version":1,"candidates":["wss://reader.example/?token=secret"]}`, `{"version":1,"candidates":["wss://reader.example/","wss://reader.example/"]}`, `{"version":1,"candidates":["wss://reader.example/"],"publish":true}`, strings.Repeat(" ", candidateBytes+1)} {
		if _, err := readCandidates(strings.NewReader(input)); err == nil {
			t.Fatal("invalid input gained a source", input[:min(len(input), 80)])
		}
	}
	var stdout, stderr bytes.Buffer
	if err := run(context.Background(), nil, &stdout, &stderr); err == nil || stdout.Len() != 0 {
		t.Fatal("implicit/default candidate run admitted")
	}
}
