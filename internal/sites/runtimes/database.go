package runtimes

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
)

// DatabaseDataDirectory creates one engine's mutable data boundary below the
// Beacon state directory. App paths are not accepted by this API.
func DatabaseDataDirectory(stateDirectory, engine string) (string, error) {
	if strings.TrimSpace(stateDirectory) == "" {
		return "", i18n.Errorf("runtime.errorDatabaseStateDirectoryIsRequired")
	}
	switch engine {
	case "mariadb", "postgres":
	default:
		return "", i18n.Errorf("runtime.errorUnsupportedDatabaseEngine", engine)
	}
	root, err := filepath.Abs(stateDirectory)
	if err != nil {
		return "", i18n.Errorf("runtime.errorResolveDatabaseStateDirectory", err)
	}
	if root == filepath.VolumeName(root)+string(filepath.Separator) {
		return "", i18n.Errorf("runtime.errorRefuseToUseFilesystemRootAsDatabaseStateDirectory")
	}
	directory := filepath.Join(root, "databases", engine, "data")
	relative, err := filepath.Rel(root, directory)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", i18n.Errorf("runtime.errorDatabaseDataDirectoryEscapesBeaconState")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", i18n.Errorf("runtime.errorCreateDataDirectory", engine, err)
	}
	return directory, nil
}
