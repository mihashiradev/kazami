// Package diskusage tells how full the disk of a directory is.
package diskusage

// Usage is the space of a disk in bytes.
type Usage struct {
	Total uint64
	Free  uint64 // for programs without special rights
}

// Percent is how much of the disk is used.
func (u Usage) Percent() float64 {
	if u.Total == 0 {
		return 0
	}
	return float64(u.Total-min(u.Free, u.Total)) / float64(u.Total) * 100
}
