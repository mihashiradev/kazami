//go:build !linux || !(amd64 || arm64 || arm)

package exporter

// Supported tells whether this machine can hold an exporter.
func Supported() bool { return false }

// Guard works only on Linux.
func Guard([]string) error { return ErrKernel }
