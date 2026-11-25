//go:build windows

package identity

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/tanzir71/beacon/internal/i18n"
)

// FILE_ALL_ACCESS from WinNT.h (not exported by x/sys/windows).
const fileAllAccess = windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | 0x1ff

func createPrivateTemp(dir string) (*os.File, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sid := user.User.Sid.String()
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;;FA;;;" + sid + ")")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, ".identity-"+rand.Text())
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	attrs := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.WRITE_DAC|windows.WRITE_OWNER,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, &attrs, windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}

// Adapted from platform/tlsca's private-file DACL pattern, using handles so the
// checked/protected object is the same file that receives the secret bytes.
func protectPrivateFile(f *os.File) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: fileAllAccess,
		AccessMode:        windows.GRANT_ACCESS,
		Trustee: windows.TRUSTEE{
			TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(user.User.Sid),
		},
	}}, nil)
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		user.User.Sid, nil, acl, nil)
}

func checkPrivateFile(f *os.File) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	return checkPrivateDescriptor(sd, user.User.Sid)
}

func checkPrivateDescriptor(sd *windows.SECURITY_DESCRIPTOR, userSID *windows.SID) error {
	defer runtime.KeepAlive(sd) // The isolated DACL descriptor below borrows this descriptor's ACL storage.
	if sd == nil || !sd.IsValid() || userSID == nil || !userSID.IsValid() {
		return i18n.Errorf("platform.errorIdentitySecurityDescriptorIsInvalid")
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	if owner == nil || !owner.IsValid() || !windows.EqualSid(owner, userSID) {
		return i18n.Errorf("platform.errorIdentityOwnerIsNotTheCurrentUser")
	}
	control, _, err := sd.Control()
	if err != nil {
		return err
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		return i18n.Errorf("platform.errorIdentityDACLInheritsPermissions")
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if acl == nil || acl.AceCount != 1 {
		return i18n.Errorf("platform.errorIdentityDACLMustContainExactlyOneOwnerGrant")
	}
	// Never reinterpret variable-length ACE/SID memory. Windows validates and
	// serializes the DACL, including ACE type, flags, mask, and complete SID.
	// Isolating it excludes unrelated owner/group fields from the comparison.
	actual, err := windows.NewSecurityDescriptor()
	if err != nil {
		return err
	}
	if err := actual.SetDACL(acl, true, false); err != nil {
		return err
	}
	expected, err := windows.SecurityDescriptorFromString("D:(A;;FA;;;" + userSID.String() + ")")
	if err != nil {
		return err
	}
	want := expected.String()
	if got := actual.String(); want == "" || got == "" || got != want {
		return i18n.Errorf("platform.errorIdentityDACLIsNotAnExclusiveCurrentUserGrant")
	}
	return nil
}
