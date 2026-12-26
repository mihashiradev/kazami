//go:build !linux || !(amd64 || arm64 || arm)

package exporter

import "log/slog"

func start(string, kind, []Target, *slog.Logger) (*process, error) { return nil, ErrKernel }
