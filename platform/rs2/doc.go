// Package rs2 is the window backend for rs2 (OS/2): Presentation Manager
// through PMWIN.DLL's 64-bit entry points, sound through rs2's mixer.
//
// Each window has an OS thread of its own with an anchor block and a message
// queue, as platform/windows does it. PM is 32-bit code inside: what it gets
// pointers to has to be below 4 GB, where Go's heap is not (type low).
// Its text is in the process's code page (codepage.go).
//
// Not here: input methods, drags from other programs, capture of the screen.
package rs2
