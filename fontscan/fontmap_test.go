package fontscan

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	tu "github.com/go-text/typesetting/testutils"
)

func ExampleFontMap_UseSystemFonts() {
	fontMap := NewFontMap(log.Default())
	fontMap.UseSystemFonts("cachdir") // error handling omitted

	// set the font description
	fontMap.SetQuery(Query{Families: []string{"Arial", "serif"}}) // regular Aspect
	// set the script, if known in advance
	fontMap.SetScript(language.Latin)
	// `fontMap` is now ready for text shaping, using the `ResolveFace` method
}

func ExampleFontMap_AddFont() {
	// Open an on-disk font file. Do not close it, as the fontMap will need to parse
	// it on-demand. If you need to close it, read all of the bytes into a bytes.Reader
	// first.
	fontFile, _ := os.Open("myFont.ttf") // error handling omitted

	fontMap := NewFontMap(log.Default())
	fontMap.AddFont(fontFile, "myFont.ttf", "My Font") // error handling omitted

	// set the font description
	fontMap.SetQuery(Query{Families: []string{"Arial", "serif"}}) // regular Aspect
	// set the script, if known in advance
	fontMap.SetScript(language.Latin)

	// `fontMap` is now ready for text shaping, using the `ResolveFace` method
}

func ExampleFontMap_AddFace() {
	// Open an on-disk font file.
	fontFile, _ := os.Open("myFont.ttf") // error handling omitted
	defer fontFile.Close()

	// Load it and its metadata.
	ld, _ := ot.NewLoader(fontFile) // error handling omitted
	f, _ := font.NewFont(ld)        // error handling omitted
	md := f.Describe()
	fontMap := NewFontMap(log.Default())
	fontMap.AddFace(font.NewFace(f), Location{File: fmt.Sprint(md)}, md)

	// set the font description
	fontMap.SetQuery(Query{Families: []string{"Arial", "serif"}}) // regular Aspect
	// set the script, if known in advance
	fontMap.SetScript(language.Latin)

	// `fontMap` is now ready for text shaping, using the `ResolveFace` method
}

var _ shaping.FontmapScript = (*FontMap)(nil)

func TestResolveFont(t *testing.T) {
	var logOutput bytes.Buffer
	logger := log.New(&logOutput, "", 0)
	fm := NewFontMap(logger)

	tu.AssertC(t, fm.ResolveFace(0x20) == nil, "expected no face found in an empty FontMap")
	tu.AssertC(t, fm.ResolveFaceForLang(language.LangEn) == nil, "expected no face found in an empty FontMap")

	err := fm.UseSystemFonts(t.TempDir())
	tu.AssertNoErr(t, err)

	logOutput.Reset()

	fm.SetQuery(Query{Families: []string{"helvetica"}, Aspect: font.Aspect{Weight: font.WeightBold}})
	foundFace := map[*font.Face]bool{}
	for _, r := range "Hello " + "تثذرزسشص" + "world" + "لمنهويء" {
		face := fm.ResolveFace(r)
		if face == nil {
			t.Fatalf("missing font for rune 0x%X", r)
		}
		foundFace[face] = true
	}
	fmt.Println(len(foundFace), "faces used")

	if logOutput.Len() != 0 {
		t.Fatalf("unexpected logs\n%s", logOutput.String())
	}

	logOutput.Reset()
	existingFamily := fm.database[0].Family
	fm.SetQuery(Query{Families: []string{existingFamily}})
	for _, r := range "Hello world" {
		face := fm.ResolveFace(r)
		if face == nil {
			t.Fatalf("missing font for rune 0x%X", r)
		}
	}
	if logOutput.Len() != 0 {
		t.Fatalf("unexpected logs\n%s", logOutput.String())
	}
}

func TestResolveForLang(t *testing.T) {
	fm := NewFontMap(log.New(io.Discard, "", 0))

	err := fm.UseSystemFonts(t.TempDir())
	tu.AssertNoErr(t, err)

	fm.SetQuery(Query{Families: []string{"helvetica"}})

	// all system fonts should have support for english
	face := fm.ResolveFaceForLang(language.LangEn)
	tu.AssertC(t, face != nil, "expected EN to be supported by system fonts")
}

func TestResolveFallbackManual(t *testing.T) {
	logger := log.New(os.Stdout, "", 0)
	fm := NewFontMap(logger)

	file1, err := os.Open("../font/testdata/Amiri-Regular.ttf")
	tu.AssertNoErr(t, err)
	defer file1.Close()

	file2, err := os.Open("../font/testdata/Roboto-Regular.ttf")
	tu.AssertNoErr(t, err)
	defer file2.Close()

	err = fm.AddFont(file1, "user:Amiri", "")
	tu.AssertNoErr(t, err)
	err = fm.AddFont(file2, "user:Roboto", "")
	tu.AssertNoErr(t, err)

	fm.SetQuery(Query{}) // no families
	fm.SetScript(language.Latin)
	face := fm.ResolveFace('c')
	tu.Assert(t, fm.FontLocation(face.Font).File == "user:Amiri")

	face = fm.ResolveFaceForLang(language.LangEn)
	tu.Assert(t, face != nil && fm.FontLocation(face.Font).File == "user:Amiri")
}

func TestResolveLang(t *testing.T) {
	logger := log.New(os.Stdout, "", 0)
	fm := NewFontMap(logger)

	file1, err := os.Open("../font/testdata/Amiri-Regular.ttf")
	tu.AssertNoErr(t, err)
	defer file1.Close()

	file2, err := os.Open("../font/testdata/Roboto-Regular.ttf")
	tu.AssertNoErr(t, err)
	defer file2.Close()

	err = fm.AddFont(file1, "user:Amiri", "")
	tu.AssertNoErr(t, err)
	err = fm.AddFont(file2, "user:Roboto", "")
	tu.AssertNoErr(t, err)

	// with fallback
	face := fm.ResolveFaceForLang(language.LangEn)
	tu.Assert(t, face != nil && fm.FontLocation(face.Font).File == "user:Amiri")

	// exact
	fm.SetQuery(Query{Families: []string{"Roboto"}})
	face = fm.ResolveFaceForLang(language.LangEn)
	tu.Assert(t, face != nil && fm.FontLocation(face.Font).File == "user:Roboto")
}

func TestRevolveFamilyConflict(t *testing.T) {
	logger := log.New(os.Stdout, "", 0)
	fm := NewFontMap(logger)

	err := fm.UseSystemFonts(t.TempDir())
	tu.AssertNoErr(t, err)

	file1, err := os.Open("../font/testdata/Amiri-Regular.ttf")
	tu.AssertNoErr(t, err)
	defer file1.Close()

	// This test is effective on platforms with an Arimo font
	fm.AddFont(file1, "user:amiri", "Arimo")

	fm.SetQuery(Query{Families: []string{"Arimo"}})
	fm.SetScript(language.Latin)
	tu.Assert(t, fm.FontLocation(fm.ResolveFace('a').Font).File == "user:amiri")
}

func BenchmarkResolveFont(b *testing.B) {
	logger := log.New(io.Discard, "", 0)
	fm := NewFontMap(logger)

	err := fm.UseSystemFonts(b.TempDir())
	tu.AssertNoErr(b, err)

	fm.SetQuery(Query{Families: []string{"helvetica"}, Aspect: font.Aspect{Weight: font.WeightBold}})
	fm.SetScript(language.Latin)

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		for _, r := range "Hello " + "تثذرزسشص" + "world" + "لمنهويء" {
			font := fm.ResolveFace(r)
			tu.AssertC(b, font != nil, fmt.Sprintf("missing font for rune 0x%X", r))
		}
	}
}

func BenchmarkSetQuery(b *testing.B) {
	logger := log.New(io.Discard, "", 0)
	fm := NewFontMap(logger)

	err := fm.UseSystemFonts(b.TempDir())
	tu.AssertNoErr(b, err)

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		fm.SetQuery(Query{
			Families: []string{"helvetica", "DejaVu", "monospace"},
			Aspect:   font.Aspect{Style: font.StyleItalic, Weight: font.WeightBold},
		})
	}
}

// refreshFontsIndex loads the index of the fonts in [dirs], as a new process does.
func refreshFontsIndex(logger Logger, cachePath string, dirs []string) (systemFontsIndex, error) {
	var si sharedIndex
	return si.load(logger, cachePath, false, func(Logger) ([]string, error) { return dirs, nil })
}

func TestLoadSystemFontsIndex(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "fonts.cache")
	logger := log.New(io.Discard, "", 0)

	var first, second sharedIndex
	index, err := first.load(logger, cachePath, false, DefaultFontDirectories)
	tu.AssertNoErr(t, err)

	ti := time.Now()
	cached, err := second.load(logger, cachePath, false, DefaultFontDirectories)
	tu.AssertNoErr(t, err)
	tu.AssertC(t, index.sameFiles(cached), "the scans should find the same fonts")

	fmt.Printf("cache refresh in %s\n", time.Since(ti))
}

func TestUseSystemFontsNoCache(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("cache path inference requires HOME on these platforms")
	}
	// Other tests have already initialized the global index; start over
	// with no cache directory available: nothing must need one.
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	resetSystemFonts()
	t.Cleanup(resetSystemFonts)

	// run from an empty directory, to catch a file written with a relative path
	dir := t.TempDir()
	wd, err := os.Getwd()
	tu.AssertNoErr(t, err)
	tu.AssertNoErr(t, os.Chdir(dir))
	t.Cleanup(func() { os.Chdir(wd) })

	fm := NewFontMap(log.New(io.Discard, "", 0))
	tu.AssertNoErr(t, fm.UseSystemFontsNoCache())
	tu.AssertC(t, len(fm.database) != 0, "the font map should have the system fonts")
	fm.SetQuery(Query{Families: []string{"sans-serif"}})
	tu.AssertC(t, fm.ResolveFace('a') != nil, "a face should be found")

	fonts, err := SystemFontsNoCache(nil)
	tu.AssertNoErr(t, err)
	tu.AssertC(t, len(fonts) == len(fm.database), "the system fonts should be loaded once")

	tu.AssertC(t, len(cacheFiles(t, dir)) == 0, "no file should be written")
}

type countingLogger int

func (cl *countingLogger) Printf(string, ...any) { *cl++ }

// unwritableDir returns a directory which can not be created,
// as on a read-only file system.
func unwritableDir(t *testing.T) string {
	file := filepath.Join(t.TempDir(), "file")
	tu.AssertNoErr(t, os.WriteFile(file, nil, 0o600))
	return filepath.Join(file, "cache")
}

func cacheFiles(t *testing.T, dir string) []os.DirEntry {
	entries, err := os.ReadDir(dir)
	tu.AssertNoErr(t, err)
	return entries
}

func TestUseSystemFontsUnwritableCache(t *testing.T) {
	resetSystemFonts()
	t.Cleanup(resetSystemFonts)

	cacheDir := unwritableDir(t)

	// the fonts are loaded, without their index on disk
	var logger countingLogger
	fm := NewFontMap(&logger)
	err := fm.UseSystemFonts(cacheDir)
	tu.AssertC(t, errors.Is(err, ErrIndexNotWritten), "the failure should be reported")
	var cause *fs.PathError
	tu.AssertC(t, errors.As(err, &cause), "the cause should be reported")
	tu.AssertC(t, len(fm.database) != 0, "the font map should have the system fonts")
	fm.SetQuery(Query{Families: []string{"sans-serif"}})
	tu.AssertC(t, fm.ResolveFace('a') != nil, "a face should be found")

	// the failure is reported by each call, without a second scan
	logged := logger
	fonts, err := SystemFonts(&logger, cacheDir)
	tu.AssertC(t, errors.Is(err, ErrIndexNotWritten), "the failure should be reported")
	tu.AssertC(t, len(fonts) == len(fm.database), "the system fonts should be loaded once")

	// it is not one for a program that does not want the index on disk
	tu.AssertNoErr(t, NewFontMap(&logger).UseSystemFontsNoCache())

	// the same directory receives the index once it is writable
	tu.AssertNoErr(t, os.Remove(filepath.Dir(cacheDir)))
	tu.AssertNoErr(t, NewFontMap(&logger).UseSystemFonts(cacheDir))
	tu.AssertC(t, len(cacheFiles(t, cacheDir)) == 1, "the index should be written")
	tu.AssertC(t, logger == logged, "the fonts should not be scanned again")
}

func TestUseSystemFontsAfterNoCache(t *testing.T) {
	resetSystemFonts()
	t.Cleanup(resetSystemFonts)

	var logger countingLogger
	fm := NewFontMap(&logger)
	tu.AssertNoErr(t, fm.UseSystemFontsNoCache())

	// the index in memory is written, without a second scan
	logged := logger
	dir := t.TempDir()
	fm2 := NewFontMap(&logger)
	tu.AssertNoErr(t, fm2.UseSystemFonts(dir))
	tu.AssertC(t, logger == logged, "the fonts should not be scanned again")
	tu.AssertC(t, len(fm2.database) == len(fm.database), "the system fonts should be loaded once")
	tu.AssertC(t, len(cacheFiles(t, dir)) == 1, "the index should be written")

	// and it is the one a later start reads
	index, err := deserializeIndexFile(filepath.Join(dir, cacheFiles(t, dir)[0].Name()))
	tu.AssertNoErr(t, err)
	tu.AssertC(t, len(index.flatten()) == len(fm.database), "the index on disk should have the system fonts")

	// once on disk, it is not written elsewhere
	other := t.TempDir()
	tu.AssertNoErr(t, NewFontMap(&logger).UseSystemFonts(other))
	tu.AssertC(t, len(cacheFiles(t, other)) == 0, "the index should be written once")
}

func TestSystemFonts(t *testing.T) {
	fonts, err := SystemFonts(nil, t.TempDir())
	tu.AssertNoErr(t, err)

	tu.AssertC(t, len(fonts) != 0, "systemFonts should not be empty")
}

func TestFontMap_AddFont_FaceLocation(t *testing.T) {
	file1, err := os.Open("../font/testdata/Amiri-Regular.ttf")
	tu.AssertNoErr(t, err)
	defer file1.Close()

	file2, err := os.Open("../font/testdata/Roboto-Regular.ttf")
	tu.AssertNoErr(t, err)
	defer file2.Close()

	logger := log.New(io.Discard, "", 0)
	fm := NewFontMap(logger)

	if err = fm.AddFont(file1, "Amiri", ""); err != nil {
		t.Fatal(err)
	}
	tu.AssertC(t, len(fm.faceCache) == 1, fmt.Sprintf("unexpected face cache %d", len(fm.faceCache)))

	if err = fm.AddFont(file2, "Roboto", ""); err != nil {
		t.Fatal(err)
	}
	tu.AssertC(t, len(fm.faceCache) == 2, fmt.Sprintf("unexpected face cache %d", len(fm.faceCache)))

	loc1, loc2 := Location{File: "Amiri"}, Location{File: "Roboto"}
	face1, face2 := fm.faceCache[loc1], fm.faceCache[loc2]
	tu.Assert(t, fm.FontLocation(face1.Font) == loc1)
	tu.Assert(t, fm.FontLocation(face2.Font) == loc2)

	// try with an "invalid" face
	tu.Assert(t, fm.FontLocation(nil) == Location{})

	err = fm.AddFont(file1, "Roboto2", "MyRoboto")
	tu.AssertNoErr(t, err)

	fm.SetQuery(Query{Families: []string{"MyRoboto"}})
	fm.SetScript(language.Latin)
	face := fm.ResolveFace(' ')
	tu.Assert(t, fm.FontLocation(face.Font).File == "Roboto2")
}

func TestQueryHelveticaLinux(t *testing.T) {
	// This is a regression test which asserts that
	// our behavior is similar than fontconfig

	file1, err := os.Open("../font/testdata/Amiri-Regular.ttf")
	tu.AssertNoErr(t, err)
	defer file1.Close()

	fm := NewFontMap(nil)
	err = fm.AddFont(file1, "file1", "Nimbus Sans")
	tu.AssertNoErr(t, err)

	err = fm.AddFont(file1, "file2", "Bitstream Vera Sans")
	tu.AssertNoErr(t, err)

	fm.SetQuery(Query{Families: []string{
		"BlinkMacSystemFont", // 'unknown' family
		"Helvetica",
	}})
	fm.SetScript(language.Latin)
	family, _ := fm.FontMetadata(fm.ResolveFace('x').Font)
	tu.Assert(t, family == font.NormalizeFamily("Nimbus Sans")) // prefered Helvetica replacement
}

func TestFindSytemFont(t *testing.T) {
	fm := NewFontMap(log.New(io.Discard, "", 0))
	_, ok := fm.FindSystemFont("Nimbus")
	tu.Assert(t, !ok) // no match on an empty fontmap

	// simulate system fonts
	fm.appendFootprints(Footprint{
		Family:   font.NormalizeFamily("Nimbus"),
		Location: Location{File: "nimbus.ttf"},
	},
		Footprint{
			Family:         font.NormalizeFamily("Noto Sans"),
			Location:       Location{File: "noto.ttf"},
			isUserProvided: true,
		},
	)

	nimbus, ok := fm.FindSystemFont("Nimbus")
	tu.Assert(t, ok && nimbus.File == "nimbus.ttf")

	_, ok = fm.FindSystemFont("nimbus ")
	tu.Assert(t, ok)

	_, ok = fm.FindSystemFont("Arial")
	tu.Assert(t, !ok)

	_, ok = fm.FindSystemFont("Noto Sans")
	tu.Assert(t, !ok) // user provided font are ignored
}

// the following tests use a "linux" font configuration
func newSampleFontmap() *FontMap {
	fm := NewFontMap(log.New(io.Discard, "", 0))
	fm.appendFootprints(linuxSampleFontSet...)
	for _, fp := range linuxSampleFontSet {
		fm.cache(fp, font.NewFace(new(font.Font))) // we need a new pointer for each file
	}
	return fm
}

func TestDumpSystemFonts(t *testing.T) {
	t.Skip()
	fontset, err := SystemFonts(nil, os.TempDir())
	tu.AssertNoErr(t, err)

	var trimmed fontSet
	for _, fp := range fontset {
		switch fp.Family {
		case "nimbussans", "lohitbengali", "lohitdevanagari", "lohitodia",
			"notoloopedthai", "notosanskhmer", "khmeros", "khmerossystem",
			"freeserif", "freesans", "freemono", "dejavu", "dejavusans":
			trimmed = append(trimmed, fp)
		}
	}
	code := fmt.Sprintf(`
	package fontscan
	import "github.com/go-text/typesetting/font"

	// extracted from a linux system
	var linuxSampleFontSet = 
	%#v`, trimmed)
	code = strings.ReplaceAll(code, "fontscan.", "")
	code = strings.ReplaceAll(code, "Footprint{", "\n{")
	code = strings.ReplaceAll(code, ", Index:0x0, Instance:0x0", "")
	code = strings.ReplaceAll(code, ", isUserProvided:false", "")
	code = strings.ReplaceAll(code, "Location:", "\nLocation:")
	code = strings.ReplaceAll(code, "Runes:", "\nRunes:")
	code = strings.ReplaceAll(code, "Langs:", "\nLangs:")
	code = strings.ReplaceAll(code, "Aspect:", "\nAspect:")

	err = os.WriteFile("fontmap_sample_test.go", []byte(code), os.ModePerm)
	tu.AssertNoErr(t, err)

	err = exec.Command("goimports", "-w", "fontmap_sample_test.go").Run()
	tu.AssertNoErr(t, err)
}

func TestResolve_ScriptBengali(t *testing.T) {
	fm := newSampleFontmap()

	// make sure the same font is selected for a given script, when possible
	text := []rune("হয় না।")
	fm.SetQuery(Query{Families: []string{"Nimbus Sans"}})
	runs := (&shaping.Segmenter{}).Split(shaping.Input{Text: text, RunEnd: len(text)}, fm)
	tu.Assert(t, len(runs) == 1)
	family, _ := fm.FontMetadata(runs[0].Face.Font)
	tu.Assert(t, family == "lohitbengali")
}

func TestResolve_ScriptThaana(t *testing.T) {
	fm := newSampleFontmap()

	// make sure the same font is selected for a given script, when possible
	text := []rune("އުފަންވަނީ، ދަރަޖަ")
	fm.SetQuery(Query{Families: []string{"Nimbus Sans"}})
	runs := (&shaping.Segmenter{}).Split(shaping.Input{Text: text, RunEnd: len(text)}, fm)
	tu.Assert(t, len(runs) == 1)
	family, _ := fm.FontMetadata(runs[0].Face.Font)
	tu.Assert(t, family == "freeserif")
	tu.Assert(t, strings.HasSuffix(fm.FontLocation(runs[0].Face.Font).File, "FreeSerif.ttf"))
}

func TestResolve_SciptGujarati(t *testing.T) {
	fm := newSampleFontmap()

	text := []rune("ମୁଁ କାଚ ଖାଇପାରେ ଏବଂ ତାହା ମୋର କ୍ଷତି କରିନଥାଏ।")
	fm.SetQuery(Query{Families: []string{"Nimbus Sans"}})
	runs := (&shaping.Segmenter{}).Split(shaping.Input{Text: text, RunEnd: len(text)}, fm)
	tu.Assert(t, len(runs) == 1)
	family, _ := fm.FontMetadata(runs[0].Face.Font)
	tu.Assert(t, family == "lohitodia")
}

func TestResolve_SciptArabic(t *testing.T) {
	fm := newSampleFontmap()

	text := []rune("میں کانچ کھا سکتا ہوں اور مجھے تکلیف نہیں ہوتی ۔")
	fm.SetQuery(Query{Families: []string{"Nimbus Sans"}})
	runs := (&shaping.Segmenter{}).Split(shaping.Input{Text: text, RunEnd: len(text)}, fm)
	tu.Assert(t, len(runs) == 10)
	family0, _ := fm.FontMetadata(runs[0].Face.Font)
	family1, _ := fm.FontMetadata(runs[1].Face.Font)
	tu.Assert(t, family0 == "dejavusans")
	tu.Assert(t, family1 == "freeserif")
}

func TestResolve_SciptKhmer(t *testing.T) {
	fm := newSampleFontmap()

	text := []rune("ខ្ញុំអាចញុំកញ្ចក់បាន ដោយគ្មានបញ្ហារ")
	fm.SetQuery(Query{Families: []string{"Nimbus Sans"}})
	runs := (&shaping.Segmenter{}).Split(shaping.Input{Text: text, RunEnd: len(text)}, fm)
	tu.Assert(t, len(runs) == 1)
	family, _ := fm.FontMetadata(runs[0].Face.Font)
	tu.Assert(t, family == "khmeros")
}

func TestUseSystemFontsTwice(t *testing.T) {
	fm := NewFontMap(nil)
	fonts := systemFontsIndex{{path: "stub", footprints: []Footprint{{Family: "stub", Scripts: ScriptSet{language.Latin}}}}}
	fm.setSystemFonts(fonts)
	fm.setSystemFonts(fonts)
	tu.Assert(t, len(fm.database) == 1)
	tu.Assert(t, len(fm.scriptMap[language.Latin]) == 1)
}

func TestSetScriptUnchanged(t *testing.T) {
	fm := NewFontMap(nil)
	fm.SetScript(language.Latin)
	fm.built = true
	fm.SetScript(language.Latin)
	tu.Assert(t, fm.built)
	fm.SetScript(language.Arabic)
	tu.Assert(t, !fm.built)
}

func resetSystemFonts() {
	systemFonts.mu.Lock()
	defer systemFonts.mu.Unlock()
	systemFonts.index, systemFonts.onDisk = nil, false
}

func TestSystemFontsInitializationError(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("cache path inference requires HOME on these platforms")
	}
	// Other tests have already initialized the global index; start over
	// with no cache directory available.
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	resetSystemFonts()
	t.Cleanup(resetSystemFonts)

	// the same error is returned each time, and the fonts are usable
	for range 2 {
		fonts, err := SystemFonts(nil, "")
		tu.AssertC(t, errors.Is(err, ErrIndexNotWritten), "expected cache path error")
		tu.AssertC(t, len(fonts) != 0, "the system fonts should be loaded")
	}
	fm := NewFontMap(nil)
	tu.AssertC(t, errors.Is(fm.UseSystemFonts(""), ErrIndexNotWritten), "expected cache path error")
	tu.AssertC(t, len(fm.database) != 0, "the font map should have the system fonts")

	// there is no error when a directory is given, and the index is then on disk
	tu.AssertNoErr(t, fm.UseSystemFonts(t.TempDir()))
	tu.AssertNoErr(t, fm.UseSystemFonts(""))
}

func TestLoadSystemFontsError(t *testing.T) {
	var si sharedIndex
	logger := log.New(io.Discard, "", 0)
	noFont := func(Logger) ([]string, error) { return []string{t.TempDir()}, nil }

	// failing to load the fonts is an error each time
	for range 2 {
		index, err := si.load(logger, "", false, noFont)
		tu.AssertC(t, index == nil && err != nil, "expected an error without fonts")
		tu.AssertC(t, !errors.Is(err, ErrIndexNotWritten), "the fonts are not usable")
	}
}

func TestRescanSystemFonts(t *testing.T) {
	dir := t.TempDir()
	amiri, roboto := filepath.Join(dir, "amiri.ttf"), filepath.Join(dir, "roboto.ttf")
	copyFile(t, "../font/testdata/Amiri-Regular.ttf", amiri)
	fontDirs := func(Logger) ([]string, error) { return []string{dir}, nil }
	cachePath := filepath.Join(t.TempDir(), "index.cache")
	logger := log.New(io.Discard, "", 0)

	stored := func() int {
		index, err := deserializeIndexFile(cachePath)
		tu.AssertNoErr(t, err)
		return len(index)
	}

	var si sharedIndex
	_, err := si.load(logger, cachePath, false, fontDirs)
	tu.AssertNoErr(t, err)

	// a new font is only found by a rescan, which updates the index on disk
	copyFile(t, "../font/testdata/Roboto-Regular.ttf", roboto)
	index, err := si.load(logger, cachePath, false, fontDirs)
	tu.AssertNoErr(t, err)
	tu.Assert(t, len(index) == 1 && stored() == 1)
	index, err = si.load(logger, cachePath, true, fontDirs)
	tu.AssertNoErr(t, err)
	tu.Assert(t, len(index) == 2 && stored() == 2)

	// nothing is written when nothing has changed
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	tu.AssertNoErr(t, os.Chtimes(cachePath, old, old))
	_, err = si.load(logger, cachePath, true, fontDirs)
	tu.AssertNoErr(t, err)
	info, err := os.Stat(cachePath)
	tu.AssertNoErr(t, err)
	tu.Assert(t, info.ModTime().Equal(old))

	// when the write fails, the index in memory is ahead of the one on disk :
	// it is reported until a write succeeds, even if the fonts do not change
	tu.AssertNoErr(t, os.Remove(roboto))
	unwritable := filepath.Join(unwritableDir(t), "index.cache")
	for range 2 {
		index, err = si.load(logger, unwritable, true, fontDirs)
		tu.Assert(t, errors.Is(err, ErrIndexNotWritten))
		tu.Assert(t, len(index) == 1 && stored() == 2)
	}
	_, err = si.load(logger, cachePath, false, fontDirs)
	tu.AssertNoErr(t, err)
	tu.Assert(t, stored() == 1)

	// the same goes for a rescan without cache
	copyFile(t, "../font/testdata/Roboto-Regular.ttf", roboto)
	index, err = si.load(logger, "", true, fontDirs)
	tu.AssertNoErr(t, err)
	tu.Assert(t, len(index) == 2 && stored() == 1)
	_, err = si.load(logger, cachePath, false, fontDirs)
	tu.AssertNoErr(t, err)
	tu.Assert(t, stored() == 2)

	// a failed rescan keeps the fonts
	tu.AssertNoErr(t, os.Remove(amiri))
	tu.AssertNoErr(t, os.Remove(roboto))
	_, err = si.load(logger, cachePath, true, fontDirs)
	tu.Assert(t, err != nil && !errors.Is(err, ErrIndexNotWritten))
	index, err = si.load(logger, cachePath, false, fontDirs)
	tu.AssertNoErr(t, err)
	tu.Assert(t, len(index) == 2 && stored() == 2)
}

func TestFontMapUpdateSystemFonts(t *testing.T) {
	dir := t.TempDir()
	amiri, roboto := filepath.Join(dir, "amiri.ttf"), filepath.Join(dir, "roboto.ttf")
	copyFile(t, "../font/testdata/Amiri-Regular.ttf", amiri)
	logger := log.New(io.Discard, "", 0)

	fm := NewFontMap(logger)
	addUserFont := func(fileID string) {
		file, err := os.Open("../font/testdata/Roboto-Regular.ttf")
		tu.AssertNoErr(t, err)
		defer file.Close()
		tu.AssertNoErr(t, fm.AddFont(file, fileID, fileID))
	}
	// update rescans the fonts and checks the content of the font map
	update := func(expected ...string) {
		t.Helper()
		index, err := refreshFontsIndex(logger, "", []string{dir})
		tu.AssertNoErr(t, err)
		fm.setSystemFonts(index)

		var got []string
		for _, fp := range fm.database {
			got = append(got, fp.Location.File)
		}
		tu.AssertC(t, slices.Equal(got, expected), fmt.Sprintf("unexpected fonts %q", got))
		for script, indices := range fm.scriptMap {
			for _, index := range indices {
				tu.Assert(t, fm.database[index].Scripts.contains(script))
			}
		}
	}
	resolve := func(family string) *font.Face {
		fm.SetQuery(Query{Families: []string{family}})
		return fm.ResolveFace('a')
	}

	// the user fonts and their order are kept
	addUserFont("user1")
	update("user1", amiri)
	addUserFont("user2")
	user1, face := resolve("user1"), resolve("amiri")
	tu.Assert(t, fm.FontLocation(face.Font).File == amiri)

	// a font is installed
	copyFile(t, "../font/testdata/Roboto-Regular.ttf", roboto)
	update("user1", amiri, roboto, "user2")
	tu.Assert(t, fm.FontLocation(resolve("roboto").Font).File == roboto)
	tu.AssertC(t, resolve("amiri") == face && resolve("user1") == user1, "the other faces should not be loaded again")

	// a font is modified
	later := time.Now().Add(time.Minute)
	tu.AssertNoErr(t, os.Chtimes(amiri, later, later))
	update("user1", amiri, roboto, "user2")
	newFace := resolve("amiri")
	tu.AssertC(t, newFace != face, "the modified font should be loaded again")
	tu.Assert(t, fm.FontLocation(newFace.Font).File == amiri)
	tu.AssertC(t, fm.FontLocation(face.Font).File == amiri, "the previous face should still be known")

	// a font is removed
	tu.AssertNoErr(t, os.Remove(amiri))
	update("user1", roboto, "user2")
	_, has := fm.FindSystemFont("amiri")
	tu.Assert(t, !has)
	tu.Assert(t, fm.FontLocation(resolve("amiri").Font).File != amiri)
}

func TestFontMapUpdateFirstFace(t *testing.T) {
	dir := t.TempDir()
	amiri := filepath.Join(dir, "amiri.ttf")
	copyFile(t, "../font/testdata/Amiri-Regular.ttf", amiri)
	copyFile(t, "../font/testdata/Roboto-Regular.ttf", filepath.Join(dir, "roboto.ttf"))
	logger := log.New(io.Discard, "", 0)

	index, err := refreshFontsIndex(logger, "", []string{dir})
	tu.AssertNoErr(t, err)
	fm := NewFontMap(logger)
	fm.setSystemFonts(index)
	fm.SetQuery(Query{})
	const unsupported = '\U0010FFFD'
	tu.Assert(t, fm.FontLocation(fm.ResolveFace(unsupported).Font).File == amiri)

	// the arbitrary face is not the one of a removed font
	tu.AssertNoErr(t, os.Remove(amiri))
	index, err = refreshFontsIndex(logger, "", []string{dir})
	tu.AssertNoErr(t, err)
	fm.setSystemFonts(index)
	tu.Assert(t, fm.FontLocation(fm.ResolveFace(unsupported).Font).File != amiri)
}

func TestRefreshSystemFonts(t *testing.T) {
	resetSystemFonts()
	t.Cleanup(resetSystemFonts)
	logger := log.New(io.Discard, "", 0)

	// the fonts are loaded if needed
	tu.AssertNoErr(t, RefreshSystemFontsNoCache(logger))
	dir := t.TempDir()
	tu.AssertNoErr(t, RefreshSystemFonts(logger, dir))
	tu.AssertC(t, len(cacheFiles(t, dir)) == 1, "the index should be written")

	// font maps may be used during a refresh
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := RefreshSystemFonts(logger, dir); err != nil {
				t.Error(err)
			}
		}()
		go func() {
			defer wg.Done()
			fm := NewFontMap(logger)
			if err := fm.UseSystemFonts(dir); err != nil {
				t.Error(err)
			}
			fm.SetQuery(Query{Families: []string{"sans-serif"}})
			if fm.ResolveFace('a') == nil {
				t.Error("a face should be found")
			}
		}()
	}
	wg.Wait()
}
