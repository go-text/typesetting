//go:build (darwin || dragonfly || freebsd || linux || netbsd || openbsd) && !tinygo

package fontscan

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	ot "github.com/go-text/typesetting/font/opentype"
	tu "github.com/go-text/typesetting/testutils"
)

func TestOpenFontFileMapsContent(t *testing.T) {
	path := filepath.Join("..", "font", "testdata", "Roboto-Regular.ttf")
	want, err := os.ReadFile(path)
	tu.AssertNoErr(t, err)

	file, release, err := openFontFile(path)
	tu.AssertNoErr(t, err)
	defer release(true)

	slicer, ok := file.(ot.ResourceSlicer)
	tu.AssertC(t, ok, "the file is not mapped")
	got, err := slicer.Slice(0, int64(len(want)))
	tu.AssertNoErr(t, err)
	tu.Assert(t, bytes.Equal(got, want))
}

func TestOpenFontFileEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.ttf")
	tu.AssertNoErr(t, os.WriteFile(path, nil, 0o644))

	// an empty file can not be mapped: it is read as before
	file, release, err := openFontFile(path)
	tu.AssertNoErr(t, err)
	defer release(true)
	_, ok := file.(ot.ResourceSlicer)
	tu.Assert(t, !ok)
}
