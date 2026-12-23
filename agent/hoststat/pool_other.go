//go:build !linux

package hoststat

import "errors"

func pool(_, _ string) ([]byte, error) { return nil, errors.ErrUnsupported }
