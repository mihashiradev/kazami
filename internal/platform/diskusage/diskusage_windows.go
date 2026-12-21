package diskusage

import "golang.org/x/sys/windows"

// Of measures the disk of a directory.
func Of(dir string) (u Usage, err error) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return u, err
	}
	return u, windows.GetDiskFreeSpaceEx(path, &u.Free, &u.Total, nil)
}
