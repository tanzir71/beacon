package releasebom

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

type Workspace struct {
	Directory, Inputs, Output string
	parent                    string
}

func NewWorkspace(output string) (*Workspace, error) {
	parent, err := filepath.EvalSymlinks(filepath.Dir(output))
	if err != nil {
		return nil, err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return nil, err
	}
	destination := filepath.Join(parent, filepath.Base(output))
	if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("release SBOM output must be new")
	}
	stage, err := os.MkdirTemp(parent, ".release-sbom-")
	if err != nil {
		return nil, err
	}
	w := &Workspace{Directory: stage, Inputs: filepath.Join(stage, "inputs"), Output: destination, parent: parent}
	if err := os.Mkdir(w.Inputs, 0700); err != nil {
		_ = w.Close()
		return nil, err
	}
	return w, nil
}

func (w *Workspace) Close() error {
	// This is only the freshly created direct child of the resolved output
	// parent. Existing input, installation and output directories are not removed.
	if w == nil || w.Directory == "" || filepath.Dir(w.Directory) != w.parent {
		return errors.New("invalid release staging cleanup")
	}
	return os.RemoveAll(w.Directory)
}

func (w *Workspace) Catalog(ctx context.Context, syft, name, version string, inputs map[string]Digests, modules []string) ([]byte, error) {
	rawPath := filepath.Join(w.Directory, "collector.spdx.json")
	command := exec.CommandContext(ctx, syft, "dir:"+w.Inputs, "--source-name", name, "--source-version", version, "--output", "spdx-json="+rawPath) // #nosec G204 -- explicitly configured development tool, separate argv; no shell or HTTP input.
	command.Env = append(os.Environ(), "SYFT_CHECK_FOR_APP_UPDATE=false", "SYFT_FILE_METADATA_SELECTION=all")
	var log boundedLog
	command.Stdout, command.Stderr = &log, &log
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("release payload catalog failed: %w", err)
	}
	file, err := os.Open(rawPath) // #nosec G304 -- fixed collector output in the fresh owned workspace.
	if err != nil {
		return nil, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, MaxDocument+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return nil, err
	}
	return PrepareDocument(raw, w.Inputs, inputs, modules)
}

func (w *Workspace) Publish(data []byte) error {
	if len(data) > MaxDocument {
		return errors.New("release SBOM exceeds its bound")
	}
	prepared := filepath.Join(w.Directory, "verified.spdx.json")
	file, err := os.OpenFile(prepared, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return err
	}
	return os.Link(prepared, w.Output)
}
