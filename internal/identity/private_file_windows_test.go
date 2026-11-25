//go:build windows

package identity

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestOwnerOnlyPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity.key")
	if _, err := Open(path); err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	owner, _, err := sd.Owner()
	if err != nil || !windows.EqualSid(owner, user.User.Sid) {
		t.Fatal("key owner is not current user", err)
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatal("DACL inheritance is not disabled", err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil || dacl.AceCount != 1 {
		t.Fatal("expected exactly one owner-only ACE", err)
	}
	actual, err := windows.NewSecurityDescriptor()
	if err != nil {
		t.Fatal(err)
	}
	if err := actual.SetDACL(dacl, true, false); err != nil {
		t.Fatal(err)
	}
	expected, err := windows.SecurityDescriptorFromString("D:(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := actual.String(), expected.String(); got == "" || want == "" || got != want {
		t.Fatalf("unexpected owner grant: got %q, want %q", got, want)
	}
	// An actual Everyone grant, not a mode-bit simulation, must be rejected.
	publicSD, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	publicACL, _, err := publicSD.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, publicACL, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("accepted Everyone-readable key")
	}
	// Restore protection for temporary-directory cleanup on restricted runners.
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRejectNonOwnerOnlyDACLs(t *testing.T) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sid := user.User.Sid.String()
	for name, sddl := range map[string]string{
		"null":          "D:NO_ACCESS_CONTROL",
		"empty":         "D:P",
		"wrong trustee": "D:P(A;;FA;;;WD)",
		"extra trustee": "D:P(A;;FA;;;" + sid + ")(A;;FR;;;WD)",
		"read only":     "D:P(A;;FR;;;" + sid + ")",
		"deny ace":      "D:P(D;;FW;;;" + sid + ")(A;;FA;;;" + sid + ")",
		"object ace":    "D:P(OA;;FA;00112233-4455-6677-8899-aabbccddeeff;;" + sid + ")",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "identity.key")
			if _, err := Open(path); err != nil {
				t.Fatal(err)
			}
			original, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
			if err != nil {
				t.Fatal(err)
			}
			originalDACL, _, err := original.DACL()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
					windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
					nil, nil, originalDACL, nil); err != nil {
					t.Error(err)
				}
			})
			descriptor, err := windows.SecurityDescriptorFromString(sddl)
			if err != nil || !descriptor.IsValid() {
				t.Fatalf("invalid test security descriptor: %v", err)
			}
			dacl, _, err := descriptor.DACL()
			if err != nil {
				t.Fatal(err)
			}
			if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
				windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
				nil, nil, dacl, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(path); err == nil {
				t.Fatal("accepted non-owner-only DACL")
			}
		})
	}
}

func TestRejectInvalidOrInheritableDescriptor(t *testing.T) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPrivateDescriptor(nil, user.User.Sid); err == nil {
		t.Fatal("accepted missing descriptor")
	}
	if err := checkPrivateDescriptor(&windows.SECURITY_DESCRIPTOR{}, user.User.Sid); err == nil {
		t.Fatal("accepted invalid descriptor")
	}
	sid := user.User.Sid.String()
	// SetNamedSecurityInfo strips directory-inheritance flags from a regular
	// file's ACEs. Test descriptor validation directly before that normalization.
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;OI;FA;;;" + sid + ")")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPrivateDescriptor(sd, user.User.Sid); err == nil {
		t.Fatal("accepted an inheritable grant")
	}
}
