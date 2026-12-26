package exporter

import "golang.org/x/sys/unix"

const (
	auditArch = unix.AUDIT_ARCH_X86_64
	x32       = true // the same kernel has a second set of numbers
)

var more = []uintptr{unix.SYS_FORK, unix.SYS_VFORK}
