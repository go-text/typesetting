//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd) || tinygo

package fontscan

import (
	"os"

	ot "github.com/go-text/typesetting/font/opentype"
)

// openFontFile opens the font file at [path], which is read as needed.
// The returned function must be called once the font is built: it closes
// the file.
func openFontFile(path string) (ot.Resource, func(failed bool), error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return file, func(bool) { file.Close() }, nil
}
