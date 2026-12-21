//go:build (darwin || dragonfly || freebsd || linux || netbsd || openbsd) && !tinygo

package fontscan

import (
	"fmt"
	"os"
	"syscall"

	ot "github.com/go-text/typesetting/font/opentype"
)

// openFontFile returns the content of the font file at [path], mapped in
// memory read-only when possible, so that the tables of a font refer to the
// mapping instead of a copy (see [ot.ResourceSlicer]). The operating system
// then loads the pages that are used, and can drop them again.
//
// The returned function must be called once the font is built, with true if
// it could not be: it closes the file, and unmaps the content if no font uses
// it. The mapping of a font is never unmapped, since the font may be in use
// until the process ends. As with any mapping, truncating the file while it
// is mapped raises SIGBUS when a page past the new end is read.
func openFontFile(path string) (ot.Resource, func(failed bool), error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	data, err := mapFile(file)
	if err != nil {
		// read the file as before
		return file, func(bool) { file.Close() }, nil
	}
	file.Close() // the mapping stays valid
	return ot.NewSlicedResource(data), func(failed bool) {
		if failed {
			syscall.Munmap(data)
		}
	}, nil
}

func mapFile(file *os.File) ([]byte, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	if size <= 0 || int64(int(size)) != size {
		return nil, fmt.Errorf("can not map %d bytes", size)
	}
	return syscall.Mmap(int(file.Fd()), 0, int(size), syscall.PROT_READ, syscall.MAP_SHARED)
}
