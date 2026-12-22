// Package wayland is a pure-Go Wayland client (no libwayland, no cgo):
// the wire protocol over a unix socket with file-descriptor passing,
// wl_compositor/wl_shm (memfd + mmap, multi-buffered), xdg-shell
// toplevels, wl_seat pointer and keyboard (XKB text keymaps parsed in Go,
// client-side key repeat, Compose), wl_output / preferred buffer scale /
// fractional-scale-v1 + viewporter, xdg-decoration, cursor-shape-v1 (or
// drawn cursors), wl_data_device clipboard, primary selection and frame
// callback pacing.
//
// Every message from the compositor is treated as hostile: sizes,
// strings, arrays, object ids and file descriptors are validated before
// use and a protocol violation closes the connection instead of
// panicking.
package wayland
