package app

import (
	"path/filepath"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/sites/scanner"
)

// BundleSourceFolders identifies configured source trees relevant to private
// state, including potential missing children of collection roots. It performs
// no directory scan or write; existing ancestors are resolved to reject aliases.
func BundleSourceFolders(directory string, options scanner.Options) ([]string, error) {
	private, err := resolvedBundlePath(directory)
	if err != nil {
		return nil, err
	}
	var folders []string
	for _, configured := range options.Registered {
		absolute, err := filepath.Abs(configured)
		if err != nil {
			return nil, err
		}
		folders = append(folders, absolute)
	}
	for _, configured := range options.Roots {
		absolute, err := filepath.Abs(configured)
		if err != nil {
			return nil, err
		}
		root, err := resolvedBundlePath(absolute)
		if err != nil {
			return nil, err
		}
		if bundlePathContains(private, root) {
			folders = append(folders, root)
			continue
		}
		if !bundlePathContains(root, private) {
			continue
		}
		relative, err := filepath.Rel(root, private)
		if err != nil {
			return nil, err
		}
		first, _, _ := strings.Cut(filepath.ToSlash(relative), "/")
		if !scanner.ExcludedSourceName(first) {
			folders = append(folders, filepath.Join(root, first))
		}
	}
	return folders, nil
}

// ValidateBundleSourceConfiguration refuses both ancestor directions before a
// configuration can expose managed private state as a source site.
func ValidateBundleSourceConfiguration(directory string, options scanner.Options) error {
	folders, err := BundleSourceFolders(directory, options)
	if err != nil {
		return err
	}
	private, err := resolvedBundlePath(directory)
	if err != nil {
		return err
	}
	for _, folder := range folders {
		source, err := resolvedBundlePath(folder)
		if err != nil {
			return err
		}
		if bundlePathContains(source, private) || bundlePathContains(private, source) {
			return i18n.Errorf("bundle.jobPrivateDirectory")
		}
	}
	return nil
}
