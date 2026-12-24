//go:build darwin

package fileassoc

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	// kCFStringEncodingUTF8 is kCFStringEncodingUTF8.
	cfStringEncodingUTF8 = 0x08000100
	// kLSRolesAll is kLSRolesAll: every role of Launch Services.
	lsRolesAll = 0xFFFFFFFF
)

var (
	darwinOnce sync.Once
	darwinErr  error

	cfStringCreateWithCString func(alloc uintptr, s *byte, encoding uint32) uintptr
	cfStringGetCString        func(s uintptr, buf *byte, size int64, encoding uint32) bool
	cfRelease                 func(s uintptr)
	cfBundleGetMainBundle     func() uintptr
	cfBundleGetIdentifier     func(bundle uintptr) uintptr

	utTypeCreatePreferredIdentifierForTag  func(tagClass, tag, conformingTo uintptr) uintptr
	lsCopyDefaultRoleHandlerForContentType func(uti uintptr, role uint32) uintptr
	lsSetDefaultRoleHandlerForContentType  func(uti uintptr, role uint32, bundleID uintptr) int32

	// kUTTagClassFilenameExtension is the extension tag class.
	utTagClassFilenameExtension uintptr
)

// loadDarwin binds the Launch Services and Core Foundation functions, once.
func loadDarwin() error {
	darwinOnce.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			darwinErr = fmt.Errorf("godiff: CoreFoundation: %w", err)
			return
		}
		ls, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/LaunchServices", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			darwinErr = fmt.Errorf("godiff: LaunchServices: %w", err)
			return
		}
		purego.RegisterLibFunc(&cfStringCreateWithCString, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfStringGetCString, cf, "CFStringGetCString")
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&cfBundleGetMainBundle, cf, "CFBundleGetMainBundle")
		purego.RegisterLibFunc(&cfBundleGetIdentifier, cf, "CFBundleGetIdentifier")
		purego.RegisterLibFunc(&utTypeCreatePreferredIdentifierForTag, ls, "UTTypeCreatePreferredIdentifierForTag")
		purego.RegisterLibFunc(&lsCopyDefaultRoleHandlerForContentType, ls, "LSCopyDefaultRoleHandlerForContentType")
		purego.RegisterLibFunc(&lsSetDefaultRoleHandlerForContentType, ls, "LSSetDefaultRoleHandlerForContentType")
		p, err := purego.Dlsym(ls, "kUTTagClassFilenameExtension")
		if err != nil {
			darwinErr = fmt.Errorf("godiff: kUTTagClassFilenameExtension: %w", err)
			return
		}
		utTagClassFilenameExtension = **(**uintptr)(unsafe.Pointer(&p))
	})
	return darwinErr
}

// cfString makes a CFString of s, to release with cfRelease.
func cfString(s string) (uintptr, error) {
	if err := loadDarwin(); err != nil {
		return 0, err
	}
	b := append([]byte(s), 0)
	cf := cfStringCreateWithCString(0, &b[0], cfStringEncodingUTF8)
	if cf == 0 {
		return 0, fmt.Errorf("godiff: cannot make a CFString of %q", s)
	}
	return cf, nil
}

// goString copies the text of a CFString.
func goString(cf uintptr) string {
	if cf == 0 {
		return ""
	}
	if err := loadDarwin(); err != nil {
		return ""
	}
	buf := make([]byte, 1024)
	if !cfStringGetCString(cf, &buf[0], int64(len(buf)), cfStringEncodingUTF8) {
		return ""
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return string(buf[:n])
}

// utiOf returns the UTI of an extension, to release with cfRelease.
func utiOf(ext string) (uintptr, error) {
	if err := loadDarwin(); err != nil {
		return 0, err
	}
	e, err := cfString(ext)
	if err != nil {
		return 0, err
	}
	defer cfRelease(e)
	uti := utTypeCreatePreferredIdentifierForTag(utTagClassFilenameExtension, e, 0)
	if uti == 0 {
		return 0, fmt.Errorf("godiff: no type for the extension %q", ext)
	}
	return uti, nil
}

// OwnBundleID returns the bundle identifier of the running app, "" when
// it does not run from a bundle.
func OwnBundleID() string {
	if err := loadDarwin(); err != nil {
		return ""
	}
	bundle := cfBundleGetMainBundle()
	if bundle == 0 {
		return ""
	}
	return goString(cfBundleGetIdentifier(bundle))
}

// DefaultHandlerID returns the bundle identifier of the application the
// system opens files of t with, "" when it has none.
func DefaultHandlerID(t Type) (string, error) {
	if err := loadDarwin(); err != nil {
		return "", err
	}
	uti, err := utiOf(t.Ext[0])
	if err != nil {
		return "", err
	}
	defer cfRelease(uti)
	handler := lsCopyDefaultRoleHandlerForContentType(uti, lsRolesAll)
	if handler == 0 {
		return "", nil
	}
	defer cfRelease(handler)
	return goString(handler), nil
}

// SetDefaultHandler makes the application with bundleID the handler the
// system opens files of t with.
func SetDefaultHandler(t Type, bundleID string) error {
	if err := loadDarwin(); err != nil {
		return err
	}
	uti, err := utiOf(t.Ext[0])
	if err != nil {
		return err
	}
	defer cfRelease(uti)
	id, err := cfString(bundleID)
	if err != nil {
		return err
	}
	defer cfRelease(id)
	if status := lsSetDefaultRoleHandlerForContentType(uti, lsRolesAll, id); status != 0 {
		return fmt.Errorf("godiff: cannot set the default application for .%s (Launch Services error %d)", t.Ext[0], status)
	}
	return nil
}
