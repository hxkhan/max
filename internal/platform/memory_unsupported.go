//go:build (!windows && !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris) || tinygo

package platform

func reserveMemory(size int) ([]byte, error) { return nil, ErrUnsupported }
func commitMemory(region []byte) error       { return ErrUnsupported }
func decommitMemory(region []byte) error     { return ErrUnsupported }
func releaseMemory(reservation []byte) error { return ErrUnsupported }
