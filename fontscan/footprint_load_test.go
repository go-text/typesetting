package fontscan

import (
	"os"
	"path/filepath"
	"testing"

	tu "github.com/go-text/typesetting/testutils"
)

func TestLoadFromDisk(t *testing.T) {
	fp := Footprint{Location: Location{File: filepath.Join("..", "font", "testdata", "Roboto-Regular.ttf")}}
	face, err := fp.loadFromDisk()
	tu.AssertNoErr(t, err)
	_, ok := face.NominalGlyph('A')
	tu.Assert(t, ok)

	// a valid file with an index past its faces
	fp.Location.Index = 1
	_, err = fp.loadFromDisk()
	tu.Assert(t, err != nil)

	invalid := filepath.Join(t.TempDir(), "invalid.ttf")
	tu.AssertNoErr(t, os.WriteFile(invalid, []byte("not a font file"), 0o644))
	fp.Location.Index = 0
	for _, file := range []string{invalid, filepath.Join(t.TempDir(), "missing.ttf")} {
		fp.Location.File = file
		_, err = fp.loadFromDisk()
		tu.AssertC(t, err != nil, file)
	}
}
