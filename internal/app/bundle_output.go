package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/sites/scanner"
)

func cloneBundleSources(options scanner.Options) scanner.Options {
	options.Roots = append([]string(nil), options.Roots...)
	options.Registered = append([]string(nil), options.Registered...)
	return options
}

func (j *bundleJobs) releaseSources() { <-j.sourceGate }

// Both admission and configuration promotion use this gate. A destination is
// protected before its worker starts and remains protected through cancellation
// until all work/cleanup joins. Status polling does not take this gate.
func (j *bundleJobs) updateSources(options scanner.Options, apply func() error) error {
	j.sourceGate <- struct{}{}
	defer j.releaseSources()
	if err := ValidateBundleSourceConfiguration(j.options.Directory, options); err != nil {
		return err
	}
	if j.destination != "" {
		if err := validateBundleFileDestination(j.destination, options); err != nil {
			return err
		}
	}
	if err := apply(); err != nil {
		return err
	}
	if j.sources != nil {
		next := cloneBundleSources(options)
		j.sources = &next
	}
	return nil
}

func (j *bundleJobs) checkDestination(path string) (string, error) {
	if j.sources == nil {
		return "", ErrBundleUnavailable
	}
	destination, err := resolvedBundlePath(path)
	if err != nil {
		return "", err
	}
	private, err := resolvedBundlePath(j.options.Directory)
	if err != nil {
		return "", err
	}
	if bundlePathContains(private, destination) || bundlePathContains(destination, private) {
		return "", bundle.ErrJobDestination
	}
	if err := validateBundleFileDestination(destination, *j.sources); err != nil {
		return "", err
	}
	if _, err := os.Lstat(destination); err == nil {
		return "", os.ErrExist
	} else if !os.IsNotExist(err) {
		return "", err
	}
	parent, err := os.Stat(filepath.Dir(destination))
	if err != nil {
		return "", err
	}
	if !parent.IsDir() {
		return "", bundle.ErrJobDestination
	}
	return destination, nil
}

// Direct non-HTML files in a collection are not sites; children of a potential
// site directory are. Temporary archive siblings use the existing hidden name.
func validateBundleFileDestination(path string, options scanner.Options) error {
	for _, configured := range options.Registered {
		absolute, err := filepath.Abs(configured)
		if err != nil {
			return err
		}
		source, err := resolvedBundlePath(absolute)
		if err != nil {
			return err
		}
		if bundlePathContains(source, path) || bundlePathContains(path, source) {
			return bundle.ErrJobDestination
		}
	}
	for _, configured := range options.Roots {
		absolute, err := filepath.Abs(configured)
		if err != nil {
			return err
		}
		root, err := resolvedBundlePath(absolute)
		if err != nil {
			return err
		}
		if bundlePathContains(path, root) {
			return bundle.ErrJobDestination
		}
		if !bundlePathContains(root, path) {
			continue
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		first, rest, child := strings.Cut(filepath.ToSlash(relative), "/")
		if scanner.ExcludedSourceName(first) {
			continue
		}
		ext := filepath.Ext(first)
		if child && rest != "" || strings.EqualFold(ext, ".html") || strings.EqualFold(ext, ".htm") {
			return bundle.ErrJobDestination
		}
	}
	return nil
}
