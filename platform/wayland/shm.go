//go:build linux

package wayland

import (
	"errors"
	"fmt"
	"image"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// memfd_create flags and fcntl sealing constants (not in package syscall).
const (
	mfdCloexec      = 0x1
	mfdAllowSealing = 0x2
	fAddSeals       = 1033
	sealShrink      = 0x2
	sealSeal        = 0x1
	oTmpfile        = 0x410000
)

// memfdSyscall returns the memfd_create syscall number (package syscall's
// tables are frozen before it was added on most architectures).
func memfdSyscall() uintptr {
	switch runtime.GOARCH {
	case "amd64":
		return 319
	case "386":
		return 356
	case "arm":
		return 385
	case "arm64", "riscv64", "loong64":
		return 279
	case "ppc64", "ppc64le":
		return 360
	case "s390x":
		return 350
	case "mips64", "mips64le":
		return 5314
	case "mips", "mipsle":
		return 4354
	}
	return 0
}

// createAnonFile returns an anonymous, close-on-exec file of the given
// size: a sealed memfd, or an O_TMPFILE in $XDG_RUNTIME_DIR on kernels
// without memfd_create.
func createAnonFile(size int) (int, error) {
	if size <= 0 {
		return -1, errors.New("wayland: bad shm size")
	}
	fd := -1
	if nr := memfdSyscall(); nr != 0 {
		name := []byte("browser-go-shm\x00")
		r, _, e := syscall.Syscall(nr, uintptr(unsafe.Pointer(&name[0])), mfdCloexec|mfdAllowSealing, 0)
		runtime.KeepAlive(name)
		if e == 0 {
			fd = int(r)
		}
	}
	if fd < 0 {
		dir := os.Getenv("XDG_RUNTIME_DIR")
		if dir == "" {
			dir = os.TempDir()
		}
		var err error
		fd, err = syscall.Open(dir, syscall.O_RDWR|oTmpfile|syscall.O_CLOEXEC, 0600)
		if err != nil {
			return -1, fmt.Errorf("wayland: cannot create shared memory: %w", err)
		}
	}
	for {
		err := syscall.Ftruncate(fd, int64(size))
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			syscall.Close(fd)
			return -1, fmt.Errorf("wayland: ftruncate: %w", err)
		}
		break
	}
	// The compositor may not shrink the file under us (best effort).
	syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), fAddSeals, sealShrink|sealSeal)
	return fd, nil
}

// Limits on buffer sizes (a hostile configure must not make us allocate
// unbounded memory).
const (
	maxBufferDim    = 16384
	maxBufferPixels = 64 << 20
)

// shmBuffer is one wl_buffer backed by its own wl_shm_pool and mapping.
type shmBuffer struct {
	obj    *object
	data   []byte
	w, h   int
	stride int
	busy   bool            // attached and committed, not yet released
	stale  bool            // wrong size: destroy on release
	damage image.Rectangle // region not yet updated from the back buffer
}

// newShmBuffer allocates a w×h buffer (shmFormatXRGB8888 or shmFormatARGB8888). onRelease runs on the
// reader goroutine when the compositor releases it.
func newShmBuffer(c *conn, shm *object, w, h int, format uint32, onRelease func(*shmBuffer)) (*shmBuffer, error) {
	if w <= 0 || h <= 0 || w > maxBufferDim || h > maxBufferDim || w*h > maxBufferPixels {
		return nil, fmt.Errorf("wayland: bad buffer size %dx%d", w, h)
	}
	stride := w * 4
	size := stride * h
	fd, err := createAnonFile(size)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(fd)
	data, err := syscall.Mmap(fd, 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return nil, fmt.Errorf("wayland: mmap: %w", err)
	}
	b := &shmBuffer{data: data, w: w, h: h, stride: stride, damage: image.Rect(0, 0, w, h)}
	pool, err := c.newObject(ifShmPool, 1, nil)
	if err != nil {
		syscall.Munmap(data)
		return nil, err
	}
	if err := c.send(newMsg(shm.id, opShmCreatePool).u32(pool.id).fd(fd).i32(int32(size))); err != nil {
		syscall.Munmap(data)
		return nil, err
	}
	b.obj, err = c.newObject(ifBuffer, 1, func(op uint16, args []arg) {
		if op == 0 && onRelease != nil {
			onRelease(b)
		}
	})
	if err != nil {
		syscall.Munmap(data)
		return nil, err
	}
	c.request(pool, opPoolCreateBuffer, func(m *msg) {
		m.u32(b.obj.id).i32(0).i32(int32(w)).i32(int32(h)).i32(int32(stride)).u32(format)
	})
	// The pool's memory lives on in the buffer; we need no more buffers
	// from it.
	c.request(pool, opPoolDestroy, nil)
	c.destroyed(pool)
	return b, nil
}

// destroy destroys the wl_buffer and unmaps the memory.
func (b *shmBuffer) destroy(c *conn) {
	if b.obj != nil {
		c.request(b.obj, opBufferDestroy, nil)
		c.destroyed(b.obj)
		b.obj = nil
	}
	if b.data != nil {
		syscall.Munmap(b.data)
		b.data = nil
	}
}

// copyFrom converts the r part of img (window coordinates) to XRGB8888.
// Pixels of r outside img are filled with white.
func (b *shmBuffer) copyFrom(img *image.RGBA, r image.Rectangle) {
	r = r.Intersect(image.Rect(0, 0, b.w, b.h))
	if r.Empty() || b.data == nil {
		return
	}
	src := r
	if img != nil {
		src = r.Intersect(img.Rect)
	} else {
		src = image.Rectangle{}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := b.data[y*b.stride : y*b.stride+b.w*4]
		x := r.Min.X
		if y >= src.Min.Y && y < src.Max.Y && !src.Empty() {
			for ; x < src.Min.X; x++ {
				putWhite(row, x)
			}
			si := img.PixOffset(src.Min.X, y)
			s := img.Pix[si : si+src.Dx()*4]
			d := row[src.Min.X*4 : src.Max.X*4]
			for i := 0; i+3 < len(s) && i+3 < len(d); i += 4 {
				d[i] = s[i+2]
				d[i+1] = s[i+1]
				d[i+2] = s[i]
				d[i+3] = 0xff
			}
			x = src.Max.X
		}
		for ; x < r.Max.X; x++ {
			putWhite(row, x)
		}
	}
}

func putWhite(row []byte, x int) {
	row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = 0xff, 0xff, 0xff, 0xff
}
