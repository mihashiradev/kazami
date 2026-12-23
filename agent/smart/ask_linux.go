package smart

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

// timeout of one question in milliseconds. A disk that has just started may be slow.
const timeout = 15_000

func ask(root, name string) (Disk, error) {
	// The disk is opened for reading: none of these commands changes anything.
	dev, err := os.OpenFile(filepath.Join(root, "dev", name), os.O_RDONLY|unix.O_NONBLOCK, 0) //nolint:gosec // the name comes from /sys/block
	switch {
	case errors.Is(err, unix.ENOMEDIUM), errors.Is(err, unix.ENXIO):
		return Disk{}, errSilent
	case err != nil:
		return Disk{}, err
	}
	defer func() { _ = dev.Close() }()
	if !strings.HasPrefix(name, "nvme") {
		return askATA(dev)
	}
	page, err := nvmeHealth(dev)
	if err != nil {
		return Disk{}, err
	}
	d := parseNVMe(page)
	about := filepath.Join(root, "sys/block", name, "device")
	d.Model, d.Serial = line(filepath.Join(about, "model")), line(filepath.Join(about, "serial"))
	return d, nil
}

// ——— NVMe ———

// nvmeCommand is struct nvme_admin_cmd.
type nvmeCommand struct {
	opcode, flags        uint8
	_                    uint16
	namespace            uint32
	_, _                 uint32
	_                    uint64
	address              uint64
	_                    uint32
	length               uint32
	cdw10                uint32
	_, _, _, _, _        uint32
	timeoutMs, completed uint32
}

func nvmeHealth(dev *os.File) ([]byte, error) {
	const (
		adminCommand = 0xc0484e41 // NVME_IOCTL_ADMIN_CMD
		getLogPage   = 0x02
		healthPage   = 0x02
		wholeDisk    = 0xffffffff
	)
	page := make([]byte, sector)
	cmd := &nvmeCommand{opcode: getLogPage, namespace: wholeDisk, length: sector, cdw10: healthPage | (sector/4-1)<<16, timeoutMs: timeout}
	var pin runtime.Pinner
	pin.Pin(&page[0])
	defer pin.Unpin()
	cmd.address = uint64(uintptr(unsafe.Pointer(&page[0])))                                               //nolint:gosec // the kernel wants an address
	status, _, code := unix.Syscall(unix.SYS_IOCTL, dev.Fd(), adminCommand, uintptr(unsafe.Pointer(cmd))) //nolint:gosec // the kernel takes a pointer
	switch {
	case code != 0:
		return nil, code
	case status != 0:
		return nil, errSilent
	}
	return page, nil
}

// ——— SATA through SCSI ———

// scsiCommand is struct sg_io_hdr.
type scsiCommand struct {
	interfaceID, direction   int32
	cmdLen, senseMax         uint8
	_                        uint16
	dataLen                  uint32
	data, cmd, sense         unsafe.Pointer
	timeoutMs, _             uint32
	_                        int32
	_                        unsafe.Pointer
	status, _, _, senseLen   uint8
	hostStatus, driverStatus uint16
	_                        int32
	_, _                     uint32
}

const (
	scsiIO   = 0x2285 // SG_IO
	noData   = -1
	fromDisk = -3

	ataNonData = 3 << 1
	ataRead    = 4 << 1
	ataLong    = 1 // a command with addresses of 48 bits

	cmdIdentify = 0xec
	cmdSMART    = 0xb0
	cmdPower    = 0xe5
	cmdReadLog  = 0x2f

	smartData       = 0xd0
	smartThresholds = 0xd1
	smartStatus     = 0xda
)

// ata sends a command to a disk: the CDB is ATA PASS-THROUGH (16).
func ata(dev *os.File, protocol, command, feature, low, mid, high uint8) ([]byte, []byte, error) {
	cdb := &[16]byte{0: 0x85, 1: protocol, 4: feature, 8: low, 10: mid, 12: high, 14: command}
	sense := &[64]byte{}
	hdr := &scsiCommand{interfaceID: 'S', direction: noData, cmdLen: 16, senseMax: uint8(len(sense)), timeoutMs: timeout}
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(cdb)
	pin.Pin(sense)
	hdr.cmd, hdr.sense = unsafe.Pointer(cdb), unsafe.Pointer(sense) //nolint:gosec // the kernel takes pointers
	var data []byte
	if protocol&^ataLong == ataNonData {
		cdb[2] = 0x20 // the answer is in the registers
	} else {
		cdb[2], cdb[6] = 0x0e, 1 // one sector from the disk
		data = make([]byte, sector)
		pin.Pin(&data[0])
		hdr.direction, hdr.dataLen, hdr.data = fromDisk, sector, unsafe.Pointer(&data[0]) //nolint:gosec // the same
	}
	if _, _, code := unix.Syscall(unix.SYS_IOCTL, dev.Fd(), scsiIO, uintptr(unsafe.Pointer(hdr))); code != 0 { //nolint:gosec // the kernel takes a pointer
		if code == unix.ENOTTY || code == unix.EINVAL {
			return nil, nil, errSilent
		}
		return nil, nil, code
	}
	if hdr.hostStatus != 0 {
		return nil, nil, errors.New("the disk does not answer")
	}
	if data != nil && hdr.status != 0 {
		return nil, nil, errSilent
	}
	return data, sense[:hdr.senseLen], nil
}

func askATA(dev *os.File) (Disk, error) {
	const standby = 0x00
	_, sense, err := ata(dev, ataNonData, cmdPower, 0, 0, 0, 0)
	if err != nil {
		return Disk{}, err
	}
	if r, ok := parseSense(sense); ok && r.count == standby {
		return Disk{}, errAsleep
	}
	page, _, err := ata(dev, ataRead, cmdIdentify, 0, 0, 0, 0)
	if err != nil {
		return Disk{}, err
	}
	id := parseIdentity(page)
	if !id.smart {
		return Disk{}, errSilent
	}
	page, _, err = ata(dev, ataRead, cmdSMART, smartData, 0, 0x4f, 0xc2)
	if err != nil {
		return Disk{}, err
	}
	d := parseATA(id, page)
	if _, sense, err = ata(dev, ataNonData, cmdSMART, smartStatus, 0, 0x4f, 0xc2); err == nil {
		if r, ok := parseSense(sense); ok {
			d.Failing, d.Known = r.verdict()
		}
	}
	if !d.Known { // some USB adapters lose the registers
		if limits, _, err := ata(dev, ataRead, cmdSMART, smartThresholds, 0, 0x4f, 0xc2); err == nil {
			d.Failing, d.Known = failed(page, limits), true
		}
	}
	if id.ssd && id.statistics {
		const statistics, ssd = 0x04, 7
		if page, _, err := ata(dev, ataRead|ataLong, cmdReadLog, 0, statistics, ssd, 0); err == nil {
			if v, ok := parseWear(page); ok {
				d.Values["wear_percent"] = v
			}
		}
	}
	return d, nil
}
