package exporter

import "golang.org/x/sys/unix"

const (
	auditArch = unix.AUDIT_ARCH_ARM
	x32       = false
)

var more = []uintptr{unix.SYS_FORK, unix.SYS_VFORK}
