package traymenu

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsLoadsEveryTrayStateAtSmallAndLargeSize(t *testing.T) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	loadImage := user32.NewProc("LoadImageW")
	destroyIcon := user32.NewProc("DestroyIcon")
	for _, state := range []State{Running, Warning, Sharing, Paused} {
		path := filepath.Join(t.TempDir(), "beacon.ico")
		if err := os.WriteFile(path, Icon(state), 0600); err != nil {
			t.Fatal(err)
		}
		name, err := windows.UTF16PtrFromString(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, size := range []uintptr{16, 32} {
			// #nosec G103 -- UTF-16 points to the owned test icon for this synchronous Windows API call.
			handle, _, loadErr := loadImage.Call(0, uintptr(unsafe.Pointer(name)), 1, size, size, 0x10)
			runtime.KeepAlive(name)
			if handle == 0 {
				t.Fatalf("Windows could not load state %d at %dpx: %v", state, size, loadErr)
			}
			if released, _, releaseErr := destroyIcon.Call(handle); released == 0 {
				t.Fatalf("release native icon: %v", releaseErr)
			}
		}
	}
}
