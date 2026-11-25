//go:build windows

package bundle

import (
	"os"
	"syscall"
	"unsafe"

	"github.com/tanzir71/beacon/internal/i18n"
)

var (
	advapi          = syscall.NewLazyDLL("advapi32.dll")
	convertSD       = advapi.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	getSecurity     = advapi.NewProc("GetNamedSecurityInfoW")
	convertSDString = advapi.NewProc("ConvertSecurityDescriptorToStringSecurityDescriptorW")
)

func privateDescriptor() (string, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer func() { _ = token.Close() }()
	u, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	sid, err := u.User.Sid.String()
	if err != nil {
		return "", err
	}
	return "O:" + sid + "D:P(A;OICI;FA;;;" + sid + ")", nil
}

func createPrivateDir(name string) error {
	sddl, err := privateDescriptor()
	if err != nil {
		return err
	}
	s, err := syscall.UTF16PtrFromString(sddl)
	if err != nil {
		return err
	}
	var sd uintptr
	ok, _, callErr := convertSD.Call(uintptr(unsafe.Pointer(s)), 1, uintptr(unsafe.Pointer(&sd)), 0) // #nosec G103 -- Windows ABI call with live UTF16 input and output descriptor pointer.
	if ok == 0 {
		return callErr
	}
	defer func() { _, _ = syscall.LocalFree(syscall.Handle(sd)) }()
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	attrs := syscall.SecurityAttributes{Length: uint32(unsafe.Sizeof(syscall.SecurityAttributes{})), SecurityDescriptor: sd}
	return syscall.CreateDirectory(n, &attrs)
}

func checkPrivateDir(name string, _ os.FileInfo) error {
	want, err := privateDescriptor()
	if err != nil {
		return err
	}
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	var sd uintptr
	// SE_FILE_OBJECT, OWNER_SECURITY_INFORMATION | DACL_SECURITY_INFORMATION.
	code, _, _ := getSecurity.Call(uintptr(unsafe.Pointer(n)), 1, 5, 0, 0, 0, 0, uintptr(unsafe.Pointer(&sd))) // #nosec G103 -- Windows ABI receives live UTF16 path and returns system-allocated descriptor.
	if code != 0 {
		return syscall.Errno(code)
	}
	defer func() { _, _ = syscall.LocalFree(syscall.Handle(sd)) }()
	var text *uint16
	var size uint32
	ok, _, callErr := convertSDString.Call(sd, 1, 5, uintptr(unsafe.Pointer(&text)), uintptr(unsafe.Pointer(&size))) // #nosec G103 -- Windows ABI returns UTF16 string and its bounded length; freed below.
	if ok == 0 {
		return callErr
	}
	defer func() { _, _ = syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(text)))) }() // #nosec G103 -- Free only the UTF16 allocation returned by the successful Windows ABI call above.
	if size == 0 || size > 4096 {
		return i18n.Errorf("bundle.errorBundleInvalidDirectorySecurityDescriptor")
	}
	got := syscall.UTF16ToString(unsafe.Slice(text, int(size))) // #nosec G103 -- Windows returned this live allocation and size; size checked to be in 1..4096 above.
	if got != want {
		return i18n.Errorf("bundle.errorBundleCacheDirectoryMustHaveProtectedCurrentUserOnlyInheritableDACL")
	}
	return nil
}
