package indexer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/tanzir71/beacon/internal/i18n"
)

const cacheVersion = 1

type cacheFile struct {
	Version int          `json:"version"`
	Entries []cacheEntry `json:"entries"`
}

type cacheEntry struct {
	Entry
	FileNames     []string  `json:"file_names,omitempty"`
	DetectionCopy i18n.Copy `json:"detection_copy,omitzero"`
}

// Save atomically persists the complete in-memory search index.
func Save(path string, entries []Entry) error {
	cachedEntries := make([]cacheEntry, len(entries))
	for index, entry := range entries {
		cachedEntries[index] = cacheEntry{Entry: entry, FileNames: append([]string(nil), entry.fileNames...), DetectionCopy: entry.DetectionCopy.Clone()}
	}
	content, err := json.MarshalIndent(cacheFile{Version: cacheVersion, Entries: cachedEntries}, "", "  ")
	if err != nil {
		return i18n.Errorf("service.errorEncodeIndexCache", err)
	}
	content = append(content, '\n')
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return i18n.Errorf("service.errorCreateIndexCacheDirectory", err)
	}
	temporary, err := os.CreateTemp(directory, "index-*.tmp")
	if err != nil {
		return i18n.Errorf("service.errorCreateTemporaryIndexCache", err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = os.Remove(temporaryPath)
	}()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("service.errorProtectTemporaryIndexCache", err)
	}
	if _, err := temporary.Write(content); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("service.errorWriteTemporaryIndexCache", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("service.errorSyncTemporaryIndexCache", err)
	}
	if err := temporary.Close(); err != nil {
		return i18n.Errorf("service.errorCloseTemporaryIndexCache", err)
	}
	if err := replaceCacheFile(temporaryPath, path); err != nil {
		return i18n.Errorf("service.errorReplaceIndexCache", err)
	}
	return nil
}

// Load reads a previously persisted index, returning an empty slice when absent.
func Load(path string) ([]Entry, error) {
	// #nosec G304 -- path is Beacon's configured state cache, not request data.
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, i18n.Errorf("service.errorReadIndexCache", err)
	}
	var cached cacheFile
	if err := json.Unmarshal(content, &cached); err != nil {
		return nil, i18n.Errorf("service.errorParseIndexCache", err)
	}
	if cached.Version != cacheVersion {
		return nil, i18n.Errorf("service.errorIndexCacheVersionIsUnsupported", cached.Version)
	}
	entries := make([]Entry, len(cached.Entries))
	for index, cachedEntry := range cached.Entries {
		entries[index] = cachedEntry.Entry
		entries[index].DetectionCopy = cachedEntry.DetectionCopy.Clone()
		entries[index].fileNames = append([]string(nil), cachedEntry.FileNames...)
	}
	return entries, nil
}

func replaceCacheFile(source, destination string) error {
	if err := os.Rename(source, destination); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrExist) && runtime.GOOS != "windows" {
		return err
	}
	backup := destination + ".bak"
	_ = os.Remove(backup)
	if err := os.Rename(destination, backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(source, destination); err != nil {
		_ = os.Rename(backup, destination)
		return err
	}
	_ = os.Remove(backup)
	return nil
}
