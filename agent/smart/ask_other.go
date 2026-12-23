//go:build !linux

package smart

import "errors"

func ask(_, _ string) (Disk, error) { return Disk{}, errors.ErrUnsupported }
