// Package os2 has the few calls of OS/2's kernel the browser makes besides
// those of package os.
package os2

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	doscalls       = syscall.NewLazyDLL("DOSCALLS")
	dosAllocMem    = doscalls.NewProc("#299")
	dosFreeMem     = doscalls.NewProc("#304")
	dosOpen        = doscalls.NewProc("#273")
	dosMove        = doscalls.NewProc("#271")
	dosQueryFSInfo = doscalls.NewProc("#278")
	dosQuerySys    = doscalls.NewProc("#348")
)

// ErrShared is OpenAlone's error for a file that is open already.
var ErrShared = errors.New("os2: the file is in use")

// withPage calls fn with a page of zeros below 4 GB, which is where the
// kernel's calls want what they are pointed to.
func withPage(fn func(p uintptr, b []byte)) error {
	const readWriteCommit = 0x13
	p := new(uintptr)
	if rc, _ := dosAllocMem.Call(uintptr(unsafe.Pointer(p)), 4096, readWriteCommit); uint32(rc) != 0 {
		return syscall.ENOMEM
	}
	defer dosFreeMem.Call(*p)
	fn(*p, unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(p))), 4096))
	return nil
}

// put stores path, made absolute, as a string of the kernel's in b.
func put(b []byte, path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if len(path) >= 260 || strings.IndexByte(path, 0) >= 0 {
		return syscall.ENAMETOOLONG
	}
	b[copy(b, path)] = 0
	return nil
}

// OpenAlone opens or makes a file that nobody else can open until it is
// closed or the process has ended.
func OpenAlone(path string) (f *os.File, err error) {
	e := withPage(func(p uintptr, b []byte) {
		if err = put(b, path); err != nil {
			return
		}
		const openOrCreate, denyAllReadWriteNoInherit = 0x11, 0x92
		h, action := p+1024, p+1028
		rc, _ := dosOpen.Call(p, h, action, 0, 0, openOrCreate, denyAllReadWriteNoInherit, 0)
		switch uint32(rc) {
		case 0:
			f = os.NewFile(uintptr(*(*uint32)(unsafe.Pointer(&b[1024]))), path)
		case 32, 33: // ERROR_SHARING_VIOLATION, ERROR_LOCK_VIOLATION
			err = ErrShared
		default:
			err = &os.PathError{Op: "open", Path: path, Err: fmt.Errorf("SYS%04d", uint32(rc))}
		}
	})
	if e != nil {
		return nil, e
	}
	return f, err
}

// Move renames a file unless there is one of the new name.
func Move(from, to string) (err error) {
	e := withPage(func(p uintptr, b []byte) {
		if err = put(b, from); err != nil {
			return
		}
		if err = put(b[1024:], to); err != nil {
			return
		}
		rc, _ := dosMove.Call(p, p+1024)
		switch uint32(rc) {
		case 0:
			return
		case 5: // ERROR_ACCESS_DENIED: there is one, or the disk cannot be written
			err = syscall.EACCES
			if _, e := os.Lstat(to); e == nil {
				err = os.ErrExist
			}
		case 17: // ERROR_NOT_SAME_DEVICE
			err = syscall.EXDEV
		case 80, 183: // ERROR_FILE_EXISTS, ERROR_ALREADY_EXISTS
			err = os.ErrExist
		default:
			err = syscall.EIO
		}
		err = &os.LinkError{Op: "move", Old: from, New: to, Err: err}
	})
	if e != nil {
		return e
	}
	return err
}

// DiskSpace is the size of path's drive and what is free on it.
func DiskSpace(path string) (total, free int64, ok bool) {
	path, err := filepath.Abs(path)
	if err != nil || len(path) < 2 || path[1] != ':' {
		return 0, 0, false
	}
	drive := path[0]&^0x20 - 'A' + 1
	withPage(func(p uintptr, b []byte) {
		const fsilAlloc = 1
		// idFileSystem, cSectorUnit, cUnit, cUnitAvail, cbSector
		if rc, _ := dosQueryFSInfo.Call(uintptr(drive), fsilAlloc, p, 18); uint32(rc) != 0 {
			return
		}
		i := (*[4]uint32)(unsafe.Pointer(&b[0]))
		unit := int64(i[1]) * int64(*(*uint16)(unsafe.Pointer(&b[16])))
		total, free, ok = int64(i[2])*unit, int64(i[3])*unit, i[2] != 0
	})
	return
}

// Memory is the computer's memory in bytes, at most 4 GB of it (0:
// unknown).
func Memory() (n int64) {
	const qsvTotPhysMem = 17
	withPage(func(p uintptr, b []byte) {
		if rc, _ := dosQuerySys.Call(qsvTotPhysMem, qsvTotPhysMem, p, 4); uint32(rc) == 0 {
			n = int64(*(*uint32)(unsafe.Pointer(&b[0])))
		}
	})
	return
}
