package hoststat

import (
	"bytes"
	"encoding/binary"
)

// nvList is a list of names and values, the format that ZFS speaks. Values are nvList, []nvList,
// []uint64, uint64 and string, the rest is left out.
type nvList map[string]any

// Types of values, from sys/nvpair.h.
const (
	nvUint64      = 8
	nvString      = 9
	nvUint64Array = 16
	nvNested      = 19
	nvNestedArray = 20
)

const (
	nvHeader  = 4  // encoding, byte order, two reserved bytes
	nvStart   = 8  // version and flags of a list
	nvPair    = 16 // size, length of the name, reserved, number of values, type
	nvPointer = 24 // a list inside of a list: its fields mean nothing, they were pointers
	nvDepth   = 16
)

// decodeNV reads a list in the native encoding: as it lies in the memory of the kernel.
func decodeNV(raw []byte) (nvList, error) {
	if len(raw) < nvHeader+nvStart || raw[0] != 0 {
		return nil, errNV
	}
	var order binary.ByteOrder = binary.BigEndian
	if raw[1] == 1 {
		order = binary.LittleEndian
	}
	d := &nvDecoder{raw: raw[nvHeader+nvStart:], order: order}
	return d.list(0)
}

type nvDecoder struct {
	raw   []byte
	order binary.ByteOrder
}

// list reads pairs up to the zero that ends a list. Lists inside of it follow their pair.
func (d *nvDecoder) list(depth int) (nvList, error) {
	if depth > nvDepth {
		return nil, errNV
	}
	out := nvList{}
	for {
		if len(d.raw) < 4 {
			return nil, errNV
		}
		size := int(int32(d.order.Uint32(d.raw))) //nolint:gosec // a wrong size is refused below
		if size == 0 {
			d.raw = d.raw[4:]
			return out, nil
		}
		if size < nvPair || size > len(d.raw) {
			return nil, errNV
		}
		pair := d.raw[:size]
		d.raw = d.raw[size:]
		length, count, kind := int(d.order.Uint16(pair[4:])), int(int32(d.order.Uint32(pair[8:]))), d.order.Uint32(pair[12:]) //nolint:gosec // checked below
		start := align(nvPair + length)
		if length == 0 || start > size || count < 0 || count > size {
			return nil, errNV
		}
		name, value := string(bytes.TrimRight(pair[nvPair:nvPair+length], "\x00")), pair[start:]
		switch kind {
		case nvUint64, nvUint64Array:
			if len(value) < count*8 {
				return nil, errNV
			}
			list := make([]uint64, count)
			for i := range list {
				list[i] = d.order.Uint64(value[i*8:])
			}
			if kind == nvUint64Array {
				out[name] = list
			} else if count == 1 {
				out[name] = list[0]
			}
		case nvString:
			text, _, _ := bytes.Cut(value, []byte{0})
			out[name] = string(text)
		case nvNested, nvNestedArray:
			if kind == nvNestedArray && len(value) < count*(8+nvPointer) || kind == nvNested && count != 1 {
				return nil, errNV
			}
			lists := make([]nvList, count)
			for i := range lists {
				var err error
				if lists[i], err = d.list(depth + 1); err != nil {
					return nil, err
				}
			}
			if kind == nvNestedArray {
				out[name] = lists
			} else {
				out[name] = lists[0]
			}
		}
	}
}

func align(n int) int { return (n + 7) &^ 7 }
