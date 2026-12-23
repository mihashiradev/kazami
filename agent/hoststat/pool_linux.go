package hoststat

import (
	"errors"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	zfsPoolStats = 0x5a05 // ZFS_IOC_POOL_STATS

	// The beginning of zfs_cmd_t is the same in all versions of OpenZFS. The kernel copies the whole
	// of it, about 13 KB, so the place is taken with a reserve.
	zfsCommand  = 64 << 10
	zfsName     = 4096          // the place for the name of a pool
	zfsAnswer   = zfsName + 2*8 // after one more pointer: where to write the answer
	zfsAnswerSz = zfsAnswer + 8

	poolSize    = 256 << 10
	poolMaxSize = 16 << 20
)

// pool asks ZFS for the state of a pool. It needs no privileges, only the device.
func pool(device, name string) ([]byte, error) {
	dev, err := os.Open(device) //nolint:gosec // the device of ZFS
	if err != nil {
		return nil, err
	}
	defer func() { _ = dev.Close() }()
	if len(name) >= zfsName {
		return nil, errNV
	}
	for size := poolSize; size <= poolMaxSize; size *= 4 {
		cmd, out := make([]byte, zfsCommand), make([]byte, size)
		copy(cmd, name)
		var pin runtime.Pinner
		pin.Pin(&cmd[0])
		pin.Pin(&out[0])
		*(*uint64)(unsafe.Pointer(&cmd[zfsAnswer])) = uint64(uintptr(unsafe.Pointer(&out[0])))               //nolint:gosec // the kernel wants an address
		*(*uint64)(unsafe.Pointer(&cmd[zfsAnswerSz])) = uint64(size)                                         //nolint:gosec // as above
		_, _, code := unix.Syscall(unix.SYS_IOCTL, dev.Fd(), zfsPoolStats, uintptr(unsafe.Pointer(&cmd[0]))) //nolint:gosec // as above
		pin.Unpin()
		switch code {
		case 0:
			return out[:min(size, int(*(*uint64)(unsafe.Pointer(&cmd[zfsAnswerSz]))))], nil //nolint:gosec // the length of the answer
		case unix.ENOMEM: // the answer is longer
		default:
			return nil, code
		}
	}
	return nil, errors.New("the answer of ZFS is too long")
}
