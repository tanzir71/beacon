//go:build windows

package firstrun

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/tanzir71/beacon/internal/identity"
	"golang.org/x/sys/windows"
)

func TestSetupRejectsInsecureExistingKey(t *testing.T) {
	options := testOptions(t)
	keyPath := filepath.Join(filepath.Dir(options.StatePath), "identity.key")
	if _, err := identity.Open(keyPath); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(keyPath) // #nosec G304 -- Fixed identity filename under testOptions' private t.TempDir state directory.
	if err != nil {
		t.Fatal(err)
	}
	ownerSD, err := windows.GetNamedSecurityInfo(keyPath, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	ownerACL, _, err := ownerSD.DACL()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = windows.SetNamedSecurityInfo(keyPath, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, ownerACL, nil)
	})
	publicSD, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	publicACL, _, err := publicSD.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(keyPath, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, publicACL, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := complete(context.Background(), options, "Name", "", false); err == nil {
		t.Fatal("setup accepted Everyone-readable key")
	}
	assertAbsent(t, options.StatePath)
	assertAbsent(t, options.ConfigPath)
	after, err := os.ReadFile(keyPath) // #nosec G304 -- Re-read the same private fixture to prove setup did not replace the insecure key.
	if err != nil || string(before) != string(after) {
		t.Fatalf("insecure key changed: %v", err)
	}
	if _, err := identity.Open(keyPath); err == nil {
		t.Fatal("setup silently repaired key permissions")
	}
}
