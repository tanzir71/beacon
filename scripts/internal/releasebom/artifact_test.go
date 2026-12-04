package releasebom

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestArchiveReaderRejectsTraversalAndLinksBeforePayloadWritesSmoke(t *testing.T) {
	tool := "bsdtar"
	if runtime.GOOS == "windows" {
		tool = "tar.exe"
	}
	if _, err := exec.LookPath(tool); err != nil {
		t.Skip("libarchive reader is supplied by the release build environment")
	}
	for _, kind := range []string{"traversal", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			directory := t.TempDir()
			artifact := filepath.Join(directory, "beacon_0.1.0_windows_amd64.zip")
			file, err := os.Create(artifact)
			if err != nil {
				t.Fatal(err)
			}
			writer := zip.NewWriter(file)
			header := &zip.FileHeader{Name: "../../outside", Method: zip.Deflate}
			header.SetMode(0644)
			if kind == "symlink" {
				header.Name = "beacon_0.1.0_windows_amd64/beacon.exe"
				header.SetMode(os.ModeSymlink | 0777)
			}
			entry, err := writer.CreateHeader(header)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write([]byte("unselected-target")); err != nil {
				t.Fatal(err)
			}
			if err := errors.Join(writer.Close(), file.Close()); err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(directory, "result.json")
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			err = GenerateArtifact(ctx, artifact, output, "0.1.0", "unused-syft", tool)
			if err == nil || kind == "traversal" && !strings.Contains(err.Error(), "unsafe release member") || kind == "symlink" && !strings.Contains(err.Error(), "link, special entry") {
				t.Fatalf("unsafe member was not refused at reader boundary: %v", err)
			}
			if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("unsafe artifact published a BOM")
			}
			entries, err := os.ReadDir(directory)
			if err != nil || len(entries) != 1 {
				t.Fatalf("reader wrote unexpected files: %v %v", entries, err)
			}
		})
	}
}
