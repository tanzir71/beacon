//go:build linux || darwin

package internet

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

func TestOfflineQueryHelper(_ *testing.T) {
	separator := slices.Index(os.Args, "--")
	if separator < 0 {
		return
	}
	if len(os.Args) != separator+2 {
		os.Exit(2)
	}
	switch os.Args[separator+1] {
	case "environment":
		fmt.Printf("%s/%s/%s", os.Getenv("LC_ALL"), os.Getenv("HTTPS_PROXY"), os.Getenv("DYLD_INSERT_LIBRARIES"))
	case "flood":
		_, _ = os.Stdout.Write(make([]byte, 1025))
	case "stall":
		time.Sleep(30 * time.Second)
	default:
		os.Exit(2)
	}
	os.Exit(0)
}

func TestOfflineQueryProcessSmoke(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTPS_PROXY", "http://unowned.invalid")
	t.Setenv("DYLD_INSERT_LIBRARIES", "/unowned.dylib")
	query := func(ctx context.Context, mode string) ([]byte, error) {
		return runOfflineQuery(ctx, 1024, executable, "-test.run=^TestOfflineQueryHelper$", "--", mode)
	}
	wire, err := query(t.Context(), "environment")
	if err != nil || string(wire) != "C//" {
		t.Fatal("inherited native helper environment", string(wire), err)
	}
	if wire, err := query(t.Context(), "flood"); err == nil || len(wire) != 0 {
		t.Fatal("unbounded helper output accepted", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	if wire, err := query(ctx, "stall"); err == nil || len(wire) != 0 || time.Since(started) > time.Second {
		t.Fatal("native helper did not join cancellation", err)
	}
}
