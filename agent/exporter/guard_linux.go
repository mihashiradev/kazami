//go:build amd64 || arm64 || arm

package exporter

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The agent runs as root next to the socket of Docker and the files of the whole machine. A program
// of somebody else that it starts must not get any of that, whatever is wrong with it. So the agent
// starts itself as a guard, the guard gives everything up and only then becomes the exporter:
//
//   - no capabilities, and no way to get them back;
//   - Landlock: it may open only its own file, and since Linux 6.7 connect only to the ports of its
//     databases. Files of the machine, /proc and other processes are closed;
//   - seccomp: only sockets of the internet, so the socket of Docker cannot be opened, no waiting for
//     connections of its own, no new processes, no signals to others and no tracing.
//
// If the kernel cannot do this, the exporter is not started at all.

const landlockFS = unix.LANDLOCK_ACCESS_FS_EXECUTE | unix.LANDLOCK_ACCESS_FS_WRITE_FILE | unix.LANDLOCK_ACCESS_FS_READ_FILE |
	unix.LANDLOCK_ACCESS_FS_READ_DIR | unix.LANDLOCK_ACCESS_FS_REMOVE_DIR | unix.LANDLOCK_ACCESS_FS_REMOVE_FILE | unix.LANDLOCK_ACCESS_FS_MAKE_CHAR |
	unix.LANDLOCK_ACCESS_FS_MAKE_DIR | unix.LANDLOCK_ACCESS_FS_MAKE_REG | unix.LANDLOCK_ACCESS_FS_MAKE_SOCK | unix.LANDLOCK_ACCESS_FS_MAKE_FIFO |
	unix.LANDLOCK_ACCESS_FS_MAKE_BLOCK | unix.LANDLOCK_ACCESS_FS_MAKE_SYM

// abi is the version of Landlock, 0 if the kernel has none.
func abi() int {
	n, _, err := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if err != 0 {
		return 0
	}
	return int(n)
}

// Supported tells whether this machine can hold an exporter.
func Supported() bool { return abi() > 0 }

// Guard gives up all rights and becomes the program args[2]. args[0] lists the ports it may connect
// to, args[1] is the port it may listen on, 0 if there is none. It returns only if something has failed.
func Guard(args []string) error {
	if len(args) < 3 {
		return errors.New("nothing to start")
	}
	var ports []uint16
	for _, text := range append(strings.Split(args[0], ","), args[1]) {
		n, err := strconv.ParseUint(text, 10, 16)
		if err != nil {
			return fmt.Errorf("ports: %w", err)
		}
		ports = append(ports, uint16(n))
	}
	own := ports[len(ports)-1]
	ports, args = ports[:len(ports)-1], args[2:]
	// All of this belongs to a thread. The exec below ends the others.
	runtime.LockOSThread()
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("no new privileges: %w", err)
	}
	if err := unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{}); err != nil {
		return fmt.Errorf("core: %w", err)
	}
	if err := landlock(args[0], ports, own); err != nil {
		return err
	}
	_ = unix.Prctl(unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0, 0, 0) // old kernels have none
	head := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var none [2]unix.CapUserData
	if err := unix.Capset(&head, &none[0]); err != nil {
		return fmt.Errorf("capabilities: %w", err)
	}
	if err := confine(own > 0); err != nil {
		return fmt.Errorf("seccomp: %w", err)
	}
	env := append(os.Environ(), "LISTEN_PID="+strconv.Itoa(os.Getpid()), "LISTEN_FDS=1")
	return fmt.Errorf("start: %w", syscall.Exec(args[0], args, env)) //nolint:gosec // the agent gives its own program
}

func landlock(program string, ports []uint16, own uint16) error {
	version := abi()
	if version == 0 {
		return ErrKernel
	}
	rules := unix.LandlockRulesetAttr{Handled_access_fs: landlockFS}
	if version >= 2 {
		rules.Handled_access_fs |= unix.LANDLOCK_ACCESS_FS_REFER
	}
	if version >= 3 {
		rules.Handled_access_fs |= unix.LANDLOCK_ACCESS_FS_TRUNCATE
	}
	if version >= 4 {
		rules.Handled_access_net = unix.LANDLOCK_ACCESS_NET_BIND_TCP | unix.LANDLOCK_ACCESS_NET_CONNECT_TCP
	}
	if version >= 5 {
		rules.Handled_access_fs |= unix.LANDLOCK_ACCESS_FS_IOCTL_DEV
	}
	if version >= 6 {
		rules.Scoped = unix.LANDLOCK_SCOPE_ABSTRACT_UNIX_SOCKET | unix.LANDLOCK_SCOPE_SIGNAL
	}
	// An old kernel knows a shorter structure and wants the rest to be zeros.
	fd, _, code := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&rules)), unsafe.Sizeof(rules), 0) //nolint:gosec // the call takes a pointer
	if code != 0 {
		return fmt.Errorf("landlock: %w", code)
	}
	defer func() { _ = unix.Close(int(fd)) }()
	allow := func(path string, access uint64) error {
		at, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		defer func() { _ = unix.Close(at) }()
		var st unix.Stat_t
		if err := unix.Fstat(at, &st); err != nil {
			return err
		}
		if st.Mode&unix.S_IFMT != unix.S_IFDIR {
			access &^= unix.LANDLOCK_ACCESS_FS_READ_DIR
		}
		rule := unix.LandlockPathBeneathAttr{Allowed_access: access, Parent_fd: int32(at)}                                                                    //nolint:gosec // a descriptor
		if _, _, code := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, fd, unix.LANDLOCK_RULE_PATH_BENEATH, uintptr(unsafe.Pointer(&rule)), 0, 0, 0); code != 0 { //nolint:gosec // the call takes a pointer
			return code
		}
		return nil
	}
	if err := allow(program, unix.LANDLOCK_ACCESS_FS_READ_FILE|unix.LANDLOCK_ACCESS_FS_EXECUTE); err != nil {
		return fmt.Errorf("landlock: %w", err)
	}
	if version >= 4 {
		var rules []landlockPort
		for _, port := range ports {
			rules = append(rules, landlockPort{unix.LANDLOCK_ACCESS_NET_CONNECT_TCP, uint64(port)})
		}
		if own > 0 {
			rules = append(rules, landlockPort{unix.LANDLOCK_ACCESS_NET_BIND_TCP, uint64(own)})
		}
		for _, rule := range rules {
			if _, _, code := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, fd, landlockRulePort, uintptr(unsafe.Pointer(&rule)), 0, 0, 0); code != 0 { //nolint:gosec // the call takes a pointer
				return fmt.Errorf("landlock: %w", code)
			}
		}
	}
	if _, _, code := unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, fd, 0, 0); code != 0 {
		return fmt.Errorf("landlock: %w", code)
	}
	return nil
}

// confine installs a filter of system calls. Landlock says nothing about sockets of the machine such
// as /var/run/docker.sock, and older versions of it say nothing about signals.
func confine(listens bool) error {
	const (
		offNr, offArch, offArgs = 0, 4, 16 // of struct seccomp_data; the machines are little endian
		load                    = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
		equal                   = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
		above                   = unix.BPF_JMP | unix.BPF_JGE | unix.BPF_K
		bits                    = unix.BPF_JMP | unix.BPF_JSET | unix.BPF_K
		answer                  = unix.BPF_RET | unix.BPF_K
	)
	refuse := func(e unix.Errno) unix.SockFilter {
		return unix.SockFilter{Code: answer, K: unix.SECCOMP_RET_ERRNO | uint32(e)} //nolint:gosec // error numbers are small
	}
	allow := unix.SockFilter{Code: answer, K: unix.SECCOMP_RET_ALLOW}
	number := unix.SockFilter{Code: load, K: offNr}
	prog := []unix.SockFilter{
		{Code: load, K: offArch},
		{Code: equal, K: auditArch, Jt: 1},
		{Code: answer, K: unix.SECCOMP_RET_KILL_PROCESS},
		number,
	}
	if x32 {
		prog = append(prog, unix.SockFilter{Code: above, K: 0x40000000, Jf: 1}, unix.SockFilter{Code: answer, K: unix.SECCOMP_RET_KILL_PROCESS})
	}
	no := denied
	if !listens {
		no = append(slices.Clone(no), unix.SYS_BIND, unix.SYS_LISTEN)
	}
	for _, nr := range no {
		prog = append(prog, unix.SockFilter{Code: equal, K: uint32(nr), Jf: 1}, refuse(unix.EPERM)) //nolint:gosec // numbers of calls are small
	}
	// The runtime of Go goes back to clone, whose flags can be read here.
	prog = append(prog, unix.SockFilter{Code: equal, K: unix.SYS_CLONE3, Jf: 1}, refuse(unix.ENOSYS))
	argument := func(nr uintptr, rest ...unix.SockFilter) {
		prog = append(prog, unix.SockFilter{Code: equal, K: uint32(nr), Jf: uint8(len(rest) + 1)}, unix.SockFilter{Code: load, K: offArgs}) //nolint:gosec // both are small
		prog = append(prog, rest...)
	}
	argument(unix.SYS_SOCKET,
		unix.SockFilter{Code: equal, K: unix.AF_INET, Jt: 2},
		unix.SockFilter{Code: equal, K: unix.AF_INET6, Jt: 1},
		refuse(unix.EAFNOSUPPORT), allow)
	argument(unix.SYS_CLONE, unix.SockFilter{Code: bits, K: unix.CLONE_THREAD, Jt: 1}, refuse(unix.EPERM), allow)
	argument(unix.SYS_TGKILL, unix.SockFilter{Code: equal, K: uint32(os.Getpid()), Jt: 1}, refuse(unix.EPERM), allow) //nolint:gosec // exec keeps the number
	prog = append(prog, allow)
	filter := unix.SockFprog{Len: uint16(len(prog)), Filter: &prog[0]}                                                        //nolint:gosec // about 60
	if err := unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&filter)), 0, 0); err != nil { //nolint:gosec // the call takes a pointer
		return err
	}
	runtime.KeepAlive(prog)
	return nil
}

// denied are calls that an exporter has no use for.
var denied = append([]uintptr{
	unix.SYS_SOCKETPAIR, unix.SYS_PTRACE, unix.SYS_PROCESS_VM_READV, unix.SYS_PROCESS_VM_WRITEV, unix.SYS_PIDFD_OPEN, unix.SYS_PIDFD_GETFD,
	unix.SYS_PIDFD_SEND_SIGNAL, unix.SYS_KILL, unix.SYS_TKILL, unix.SYS_RT_SIGQUEUEINFO, unix.SYS_RT_TGSIGQUEUEINFO, unix.SYS_IO_URING_SETUP, unix.SYS_BPF,
	unix.SYS_PERF_EVENT_OPEN, unix.SYS_USERFAULTFD, unix.SYS_KEYCTL, unix.SYS_ADD_KEY, unix.SYS_REQUEST_KEY, unix.SYS_UNSHARE, unix.SYS_SETNS, unix.SYS_MOUNT,
	unix.SYS_UMOUNT2, unix.SYS_PIVOT_ROOT, unix.SYS_CHROOT, unix.SYS_OPEN_BY_HANDLE_AT,
}, more...)

// landlockPort is struct landlock_net_port_attr, golang.org/x/sys has it not.
type landlockPort struct{ access, port uint64 }

const landlockRulePort = 2 // LANDLOCK_RULE_NET_PORT
