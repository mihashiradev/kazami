//go:build !linux

package hoststat

import "errors"

// The agent runs only on Linux. Elsewhere it is built for tests.
func usage(_, _ string) (Usage, error) { return Usage{}, errors.ErrUnsupported }
