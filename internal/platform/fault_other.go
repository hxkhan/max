//go:build !((windows || linux || darwin) && (amd64 || arm64)) || tinygo

package platform

func installFaultHandler() error { return ErrUnsupported }
