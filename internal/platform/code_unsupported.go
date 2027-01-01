//go:build (!windows && !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris) || tinygo

package platform

func allocCode(size int) ([]byte, error) {
	return nil, ErrUnsupported
}

func makeExecutable(code []byte) error {
	return ErrUnsupported
}

func freeCode(code []byte) error {
	return ErrUnsupported
}
