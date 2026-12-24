//go:build !darwin

package fileassoc

// OwnBundleID returns the bundle identifier of the running app, "" on
// platforms without bundles.
func OwnBundleID() string { return "" }

// DefaultHandlerID returns the bundle identifier of the application the
// system opens files of t with, which is not supported here.
func DefaultHandlerID(t Type) (string, error) { return "", ErrUnsupported }

// SetDefaultHandler makes the application with bundleID the handler the
// system opens files of t with, which is not supported here.
func SetDefaultHandler(t Type, bundleID string) error { return ErrUnsupported }
