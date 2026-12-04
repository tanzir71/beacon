//go:build windows

// Package installstop owns the Windows uninstaller's path-scoped process stop.
package installstop

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/tanzir71/beacon/internal/i18n"
	"golang.org/x/sys/windows"
)

// Stop stops other Beacon executables in this diagnostics binary's installation.
// It takes no target path or PID from arguments, reads no app state and cannot
// stop another installation merely because its executable has the same name.
func Stop(ctx context.Context) error {
	image, err := imagePath(windows.CurrentProcess())
	if err != nil {
		return i18n.Errorf("platform.errorStopInstalledProcesses", err)
	}
	if !strings.EqualFold(filepath.Base(image), "beacon-cli.exe") || !filepath.IsAbs(image) || strings.HasPrefix(image, `\\`) {
		return i18n.Errorf("platform.errorStopInstallationImage")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := stopInstallation(ctx, image, windows.GetCurrentProcessId()); err != nil {
		return i18n.Errorf("platform.errorStopInstalledProcesses", err)
	}
	return nil
}

// Keys are lexical Win32 image paths from the same native query for caller and
// candidate. Do not resolve a foreign executable path through filesystem/UNC I/O.
func imageKey(path string) string { return filepath.Clean(strings.TrimPrefix(path, `\\?\`)) }

func imagePath(handle windows.Handle) (string, error) {
	var buffer [32768]uint16
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return "", err
	}
	return imageKey(windows.UTF16ToString(buffer[:size])), nil
}

func stopInstallation(ctx context.Context, executable string, ownPID uint32) error {
	directory := filepath.Dir(imageKey(executable))
	owned := []string{filepath.Join(directory, "beacon.exe"), filepath.Join(directory, "beacon-cli.exe")}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := windows.UTF16ToString(entry.ExeFile[:])
		if entry.ProcessID == ownPID || !strings.EqualFold(name, "beacon.exe") && !strings.EqualFold(name, "beacon-cli.exe") {
			continue
		}
		if err := stopCandidate(ctx, entry.ProcessID, owned); err != nil {
			return err
		}
	}
	if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil
	}
	return err
}

func ownedImage(path string, owned []string) bool {
	for _, candidate := range owned {
		if strings.EqualFold(path, candidate) {
			return true
		}
	}
	return false
}

func stopCandidate(ctx context.Context, pid uint32, owned []string) error {
	query, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		// An inaccessible or already exited foreign process supplies no authority
		// to stop it. Never fall back to its image name or a shell taskkill.
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return nil
		}
		return err
	}
	defer func() { _ = windows.CloseHandle(query) }()
	path, err := imagePath(query)
	if err != nil {
		if state, _ := windows.WaitForSingleObject(query, 0); state == windows.WAIT_OBJECT_0 {
			return nil
		}
		return err
	}
	if !ownedImage(path, owned) {
		return nil
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		if state, _ := windows.WaitForSingleObject(query, 0); state == windows.WAIT_OBJECT_0 {
			return nil
		}
		return err
	}
	defer func() { _ = windows.CloseHandle(process) }()
	// Bind authorization and termination to one held process handle, rather than
	// trusting a PID/name after it could have been reused for another executable.
	path, err = imagePath(process)
	if err != nil {
		return err
	}
	if !ownedImage(path, owned) {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := windows.TerminateProcess(process, 0); err != nil {
		if state, _ := windows.WaitForSingleObject(process, 0); state == windows.WAIT_OBJECT_0 {
			return nil
		}
		return err
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		state, err := windows.WaitForSingleObject(process, 25)
		if err != nil {
			return err
		}
		if state == windows.WAIT_OBJECT_0 {
			return nil
		}
		if state != uint32(windows.WAIT_TIMEOUT) {
			return windows.ERROR_INVALID_DATA
		}
	}
}
