package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/reach"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestNetworkReachCommandUsesObservedFactsWithoutProbing(t *testing.T) {
	want := reach.Infer(time.Unix(1800000000, 0), reach.Coverage{LAN: true}, nil)
	calls := 0
	h, err := dashboard.NewWithOptions(nil, dashboard.Options{NetworkReach: func(context.Context) (reach.Snapshot, error) { calls++; return want, nil }})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h)
	defer server.Close()
	var stdout, stderr bytes.Buffer
	if code := areaCommand("network", []string{"reach", "--state", areaTestState(t, server)}, &stdout, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	var got reach.Snapshot
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil || got.State != reach.OffGrid || got.Coverage != want.Coverage || calls != 1 {
		t.Fatal("reach CLI changed facts or requested extra probes", got, calls, err)
	}
}
