// Package statepaths keeps managed Beacon state disjoint from hosted sources.
package statepaths

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/sites/scanner"
)

var ErrSource = i18n.Errorf("safety.errorStateSource")

// Resolve follows existing ancestors without creating a missing path.
func Resolve(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	var tail []string
	for {
		resolved, err := filepath.EvalSymlinks(absolute)
		if err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(absolute) == absolute {
			return "", err
		}
		tail = append(tail, filepath.Base(absolute))
		absolute = filepath.Dir(absolute)
	}
}
func Contains(directory, path string) bool {
	if runtime.GOOS == "windows" {
		directory, path = strings.ToLower(directory), strings.ToLower(path)
	}
	relative, err := filepath.Rel(directory, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// ValidateSources treats collection children as potential sites and registered
// references as exact sources. A hidden collection child stays excluded by the
// scanner; explicit registration can never bypass the managed-state boundary.
func ValidateSources(directory string, roots, registered []string) error {
	if directory == "" {
		return nil
	}
	managed, err := Resolve(directory)
	if err != nil {
		return err
	}
	for _, source := range registered {
		path, err := Resolve(source)
		if err != nil {
			return err
		}
		if Contains(managed, path) || Contains(path, managed) {
			return ErrSource
		}
	}
	for _, source := range roots {
		path, err := Resolve(source)
		if err != nil {
			return err
		}
		if Contains(managed, path) {
			return ErrSource
		}
		if Contains(path, managed) {
			relative, err := filepath.Rel(path, managed)
			if err != nil {
				return err
			}
			first, _, _ := strings.Cut(filepath.ToSlash(relative), "/")
			if !scanner.ExcludedSourceName(first) {
				return ErrSource
			}
		}
	}
	return nil
}
