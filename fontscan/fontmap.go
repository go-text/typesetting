package fontscan

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"slices"
	"sync"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
)

type cacheEntry struct {
	Location

	Family string
	font.Aspect
}

// Logger is a type that can log warnings.
type Logger interface {
	Printf(format string, args ...any)
}

// The family substitution algorithm is copied from fontconfig
// and the match algorithm is inspired from Rust font-kit library

// ErrIndexNotWritten is returned when the system fonts are loaded, but their
// index could not be written on disk, for instance on a read-only file system.
//
// The fonts are usable nonetheless, so that a program may ignore this error: the
// only consequence is that its next start will scan the fonts again.
//
// The returned error also wraps the cause of the failure: use [errors.Is] to check for it.
var ErrIndexNotWritten = errors.New("system fonts index not written")

// SystemFonts loads the system fonts, using an index stored in [cacheDir].
// See [FontMap.UseSystemFonts] for more details.
//
// The fonts are also returned with an [ErrIndexNotWritten] error.
//
// If [logger] is nil, log.Default() is used.
func SystemFonts(logger Logger, cacheDir string) ([]Footprint, error) {
	index, err := loadSystemFonts(logger, cacheDir, false)
	return index.flatten(), err
}

// SystemFontsNoCache is the same as [SystemFonts], without the index on disk.
// See [FontMap.UseSystemFontsNoCache] for more details.
//
// If [logger] is nil, log.Default() is used.
func SystemFontsNoCache(logger Logger) ([]Footprint, error) {
	index, err := loadSystemFontsNoCache(logger, false)
	return index.flatten(), err
}

// RefreshSystemFonts scans the system fonts again, to find the ones installed,
// modified or removed since they were loaded, and updates the index stored in
// [cacheDir]. Only the new and modified files are read.
//
// [SystemFonts] and the new font maps then use the updated fonts. An existing
// font map is not modified, so that this function may be called from any
// goroutine: call [FontMap.UseSystemFonts] again to update it.
//
// [cacheDir] and [ErrIndexNotWritten] have the same meaning as in
// [FontMap.UseSystemFonts]. With any other error, the fonts already loaded are kept.
//
// If [logger] is nil, log.Default() is used.
func RefreshSystemFonts(logger Logger, cacheDir string) error {
	_, err := loadSystemFonts(logger, cacheDir, true)
	return err
}

// RefreshSystemFontsNoCache is the same as [RefreshSystemFonts], without the
// index on disk: if there is one, it is left as it is.
//
// If [logger] is nil, log.Default() is used.
func RefreshSystemFontsNoCache(logger Logger) error {
	_, err := loadSystemFontsNoCache(logger, true)
	return err
}

// FontMap provides a mechanism to select a [font.Face] from a font description.
// It supports system and user-provided fonts, and implements the CSS font substitutions
// rules.
//
// Note that [FontMap] is NOT safe for concurrent use, but several font maps may coexist
// in an application.
//
// [FontMap] is mainly designed to work with an index built by scanning the system fonts :
// see [UseSystemFonts] for more details.
type FontMap struct {
	logger Logger
	// caches of already loaded faceCache : the two maps are updated conjointly
	firstFace *font.Face
	faceCache map[Location]*font.Face
	metaCache map[*font.Font]cacheEntry

	// the database to query, either loaded from an index
	// or populated with the [UseSystemFonts], [AddFont], and/or [AddFace] method.
	database  fontSet
	scriptMap map[language.Script][]int
	lru       runeLRU

	// built holds whether the candidates are populated.
	built bool
	// systemFonts is the index of the system fonts added to the database,
	// or nil if [UseSystemFonts] has not been called.
	systemFonts systemFontsIndex
	// the candidates for the current query, which influences ResolveFace output
	candidates candidates

	// internal buffers used in [buildCandidates]

	footprintsBuffer scoredFootprints
	cribleBuffer     familyCrible

	query  Query           // current query
	script language.Script // current script
}

// NewFontMap return a new font map, which should be filled with the `UseSystemFonts`
// or `AddFont` methods. The provided logger will be used to record non-fatal errors
// encountered during font loading. If logger is nil, log.Default() is used.
func NewFontMap(logger Logger) *FontMap {
	if logger == nil {
		logger = log.New(log.Writer(), "fontscan", log.Flags())
	}
	fm := &FontMap{
		logger:       logger,
		faceCache:    make(map[Location]*font.Face),
		metaCache:    make(map[*font.Font]cacheEntry),
		cribleBuffer: make(familyCrible, 150),
		scriptMap:    make(map[language.Script][]int),
	}
	fm.lru.maxSize = 4096
	return fm
}

// SetRuneCacheSize configures the size of the cache powering [FontMap.ResolveFace].
// Applications displaying large quantities of text should tune this value to be greater
// than the number of unique glyphs they expect to display at one time in order to achieve
// optimal performance when segmenting text by face rune coverage.
func (fm *FontMap) SetRuneCacheSize(size int) {
	fm.lru.maxSize = size
}

// UseSystemFonts loads the system fonts and adds them to the font map.
//
// The first call of this method trigger a rather long scan.
// A per-application on-disk cache is used to speed up subsequent initialisations.
// Callers can provide an appropriate directory path within which this cache may be
// stored. If the empty string is provided, the FontMap will attempt to infer a correct,
// platform-dependent cache path.
//
// NOTE: On Android, callers *must* provide a writable path manually, as it cannot
// be inferred without access to the Java runtime environment of the application.
//
// The cache only speeds up the scan: if it can not be written, for instance on
// a read-only file system, or if no cache directory is given nor inferred, the
// fonts are added nonetheless and [ErrIndexNotWritten] is returned. With any
// other error, no font is added. Errors are not retained: a later call tries again.
//
// The index is written once: it is not duplicated by a later call with an other directory.
//
// Calling this method again has no effect on the font map, unless the fonts have
// changed after a call to [RefreshSystemFonts]. In this case, its system fonts are
// replaced by the updated ones, and the fonts added with [AddFont] and [AddFace] are kept.
// The faces already returned by the font map are still valid.
//
// Multiple font maps may call this method concurrently, without duplicating
// the work of finding the system fonts.
func (fm *FontMap) UseSystemFonts(cacheDir string) error {
	index, err := loadSystemFonts(fm.logger, cacheDir, false)
	if index != nil {
		fm.setSystemFonts(index)
	}
	return err
}

// UseSystemFontsNoCache is the same as [FontMap.UseSystemFonts], without the
// index on disk: nothing is read from the file system besides the fonts, and
// nothing is written to it.
//
// It is meant for programs that must not write outside of the locations they
// were given, or that run where no location is writable, such as a read-only
// container. The price is the scan of the system fonts, which is done again
// each time the program starts.
//
// The system fonts are loaded once per process: after a call to
// [FontMap.UseSystemFonts] or [SystemFonts], the fonts they found are used and
// their index stays on disk. Conversely, a call to [FontMap.UseSystemFonts]
// after this method does not scan the fonts again, and writes their index in
// its cache directory, to be used the next time the program starts.
func (fm *FontMap) UseSystemFontsNoCache() error {
	index, err := loadSystemFontsNoCache(fm.logger, false)
	if err != nil {
		return err
	}
	fm.setSystemFonts(index)
	return nil
}

// setSystemFonts adds the system fonts to the database, replacing the ones of
// a previous call if they have changed.
func (fm *FontMap) setSystemFonts(index systemFontsIndex) {
	if fm.systemFonts.sameFiles(index) {
		return
	}

	fm.dropOutdatedFaces(index)
	fm.systemFonts = index

	// the system fonts keep their place among the user provided ones
	database := fm.database
	start := slices.IndexFunc(database, func(fp Footprint) bool { return !fp.isUserProvided })
	if start == -1 {
		start = len(database)
	}
	after := slices.DeleteFunc(slices.Clone(database[start:]), func(fp Footprint) bool { return !fp.isUserProvided })

	fm.database = nil
	clear(fm.scriptMap)
	fm.appendFootprints(database[:start]...)
	fm.appendFootprints(index.flatten()...)
	fm.appendFootprints(after...)

	fm.built = false

	fm.lru.Clear()
}

// dropOutdatedFaces removes from the cache the faces of the system fonts which
// are modified or missing in [updated].
// [metaCache] is not changed, since the user may still use these faces.
func (fm *FontMap) dropOutdatedFaces(updated systemFontsIndex) {
	modTimes := make(map[string]timeStamp, len(updated))
	for _, file := range updated {
		modTimes[file.path] = file.modTime
	}

	// a user provided font may have the location of a system one
	userProvided := make(map[Location]bool)
	for _, fp := range fm.database {
		if fp.isUserProvided {
			userProvided[fp.Location] = true
		}
	}

	for _, file := range fm.systemFonts {
		if modTime, has := modTimes[file.path]; has && modTime == file.modTime {
			continue
		}
		for _, fp := range file.footprints {
			face, isLoaded := fm.faceCache[fp.Location]
			if !isLoaded || userProvided[fp.Location] {
				continue
			}
			delete(fm.faceCache, fp.Location)
			if fm.firstFace == face {
				fm.firstFace = nil
			}
		}
	}
}

// appendFootprints adds the provided footprints to the database and maps their script
// coverage.
func (fm *FontMap) appendFootprints(footprints ...Footprint) {
	startIdx := len(fm.database)
	fm.database = append(fm.database, footprints...)
	// Insert entries into scriptMap for each footprint's covered scripts.
	for i, fp := range footprints {
		dbIdx := startIdx + i
		for _, script := range fp.Scripts {
			fm.scriptMap[script] = append(fm.scriptMap[script], dbIdx)
		}
	}
}

// systemFonts is the index shared by all the font maps of the process.
var systemFonts sharedIndex

// sharedIndex is an index of the system fonts, loaded on first use.
type sharedIndex struct {
	mu sync.Mutex

	// index is nil until the fonts are loaded. Its content is never modified,
	// so that it may be used without holding [mu] once returned by [load].
	index systemFontsIndex

	// onDisk is true if [index] is the same as the one in the cache file.
	onDisk bool
}

// systemFontsCachePath returns the path of the index, in the given directory
// or in the one of the platform if it is empty.
func systemFontsCachePath(userCacheDir string) (string, error) {
	const cacheFilePattern = "font_index_v%d.cache"

	dir := userCacheDir
	if dir == "" {
		var err error
		dir, err = platformCacheDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, fmt.Sprintf(cacheFilePattern, cacheFormatVersion)), nil
}

// loadSystemFonts returns the index of the system fonts, which is scanned once
// unless [rescan] is true, and makes sure it is on disk.
//
// If the returned index is not nil, it contains at least one valid font.Face,
// and the error is either nil or [ErrIndexNotWritten].
//
// It is safe to use by multiple goroutines.
func loadSystemFonts(logger Logger, userCacheDir string, rescan bool) (systemFontsIndex, error) {
	systemFonts.mu.Lock()
	defer systemFonts.mu.Unlock()

	cachePath, pathErr := systemFontsCachePath(userCacheDir)
	index, err := systemFonts.load(logger, cachePath, rescan, DefaultFontDirectories)
	if err == nil && pathErr != nil && !systemFonts.onDisk {
		err = fmt.Errorf("%w: %w", ErrIndexNotWritten, pathErr)
	}
	return index, err
}

// loadSystemFontsNoCache is the same as [loadSystemFonts], but the index is
// neither read from nor written to the disk.
func loadSystemFontsNoCache(logger Logger, rescan bool) (systemFontsIndex, error) {
	systemFonts.mu.Lock()
	defer systemFonts.mu.Unlock()

	return systemFonts.load(logger, "", rescan, DefaultFontDirectories)
}

// load scans the fonts in [fontDirs] if it is not already done or if [rescan] is
// true. The files that have not changed are not read again: they are found in the index
// already loaded, or in the one stored in [cachePath].
// The index is then written in [cachePath], if it is not already on disk.
//
// If [cachePath] is empty, the index is neither read from nor written to the disk.
//
// If the scan fails, the index already loaded is kept.
//
// [si.mu] must be held.
func (si *sharedIndex) load(logger Logger, cachePath string, rescan bool, fontDirs func(Logger) ([]string, error)) (systemFontsIndex, error) {
	if logger == nil {
		logger = log.New(log.Writer(), "fontscan", log.Flags())
	}

	if si.index == nil || rescan {
		current, onDisk := si.index, si.onDisk
		if current == nil && cachePath != "" {
			var err error
			current, err = deserializeIndexFile(cachePath)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				// The cache file is missing on first run. Any other error means the
				// cache is corrupt, and the scan starts from scratch.
				logger.Printf("ignoring invalid font index cache %q: %v", cachePath, err)
			}
			onDisk = err == nil
		}

		updated, upToDate, err := updateFontsIndex(logger, current, fontDirs)
		if err != nil {
			return nil, err
		}
		si.index, si.onDisk = updated, onDisk && upToDate
	}

	if si.onDisk || cachePath == "" {
		return si.index, nil
	}

	if err := si.index.serializeToFile(cachePath); err != nil {
		return si.index, fmt.Errorf("%w: %w", ErrIndexNotWritten, err)
	}
	si.onDisk = true

	return si.index, nil
}

// updateFontsIndex scans the fonts in [fontDirs], reusing the entries of
// [current] for the files that have not changed.
// [upToDate] is true if [current] already describes these fonts.
func updateFontsIndex(logger Logger, current systemFontsIndex, fontDirs func(Logger) ([]string, error)) (updated systemFontsIndex, upToDate bool, err error) {
	dirs, err := fontDirs(logger)
	if err != nil {
		return nil, false, fmt.Errorf("searching font directories: %s", err)
	}
	logger.Printf("using system font dirs %q", dirs)

	updated, err = scanFontFootprints(logger, current, dirs...)
	if err != nil {
		return nil, false, fmt.Errorf("scanning system fonts: %s", err)
	}

	if len(current) != 0 && updated.sameFiles(current) {
		// The index is up to date: it was validated before being stored.
		// Validating loads a whole font (the first one, which may be a 20 MB
		// CJK font) and writing serializes the whole index, which would
		// cost every process that uses the system fonts time and memory.
		return updated, true, nil
	}

	// since ResolveFace must always return a valid face, we make sure
	// at least one font exists and is valid.
	// Otherwise, the font map is useless; this is an extreme case anyway.
	err = updated.assertValid()
	if err != nil {
		return nil, false, fmt.Errorf("loading system fonts: %s", err)
	}

	return updated, false, nil
}

// [AddFont] loads the faces contained in [fontFile] and add them to
// the font map.
// [fileID] is used as the [Location.File] entry returned by [FontLocation].
//
// If `familyName` is not empty, it is used as the family name for `fontFile`
// instead of the one found in the font file.
//
// An error is returned if the font resource is not supported.
//
// The order of calls to [AddFont] and [AddFace] determines relative priority
// of manually loaded fonts. See [ResolveFace] for details about when this matters.
func (fm *FontMap) AddFont(fontFile font.Resource, fileID, familyName string) error {
	loaders, err := ot.NewLoaders(fontFile)
	if err != nil {
		return fmt.Errorf("unsupported font resource: %s", err)
	}

	// eagerly load the faces
	faces, err := font.ParseTTC(fontFile)
	if err != nil {
		return fmt.Errorf("unsupported font resource: %s", err)
	}

	// by construction of fonts.Loader and fonts.FontDescriptor,
	// fontDescriptors and face have the same length
	if len(faces) != len(loaders) {
		panic("internal error: inconsistent font descriptors and loader")
	}

	var addedFonts []Footprint
	for i, fontDesc := range loaders {
		fp, _, err := newFootprintFromLoader(fontDesc, true, scanBuffer{})
		// the font won't be usable, just ignore it
		if err != nil {
			continue
		}

		fp.Location.File = fileID
		fp.Location.Index = uint16(i)
		// TODO: for now, we do not handle variable fonts

		if familyName != "" {
			// give priority to the user provided family
			fp.Family = font.NormalizeFamily(familyName)
		}

		addedFonts = append(addedFonts, fp)
		fm.cache(fp, faces[i])
	}

	if len(addedFonts) == 0 {
		return fmt.Errorf("empty font resource %s", fileID)
	}

	fm.appendFootprints(addedFonts...)

	fm.built = false

	fm.lru.Clear()
	return nil
}

// [AddFace] inserts an already-loaded font.Face into the FontMap. The caller
// is responsible for ensuring that [md] is accurate for the face.
//
// The order of calls to [AddFont] and [AddFace] determines relative priority
// of manually loaded fonts. See [ResolveFace] for details about when this matters.
func (fm *FontMap) AddFace(face *font.Face, location Location, md font.Description) {
	fp := newFootprintFromFont(face.Font, location, md)
	fm.cache(fp, face)

	fm.appendFootprints(fp)

	fm.built = false
	fm.lru.Clear()
}

func (fm *FontMap) cache(fp Footprint, face *font.Face) {
	if fm.firstFace == nil {
		fm.firstFace = face
	}
	fm.faceCache[fp.Location] = face
	fm.metaCache[face.Font] = cacheEntry{fp.Location, fp.Family, fp.Aspect}
}

// FontLocation returns the origin of the provided font. If the font was not
// previously returned from this FontMap by a call to ResolveFace, the zero
// value will be returned instead.
func (fm *FontMap) FontLocation(ft *font.Font) Location {
	return fm.metaCache[ft].Location
}

// FontMetadata returns a description of the provided font. If the font was not
// previously returned from this FontMap by a call to ResolveFace, the zero
// value will be returned instead.
//
// Note that, for fonts added with [AddFace], it is the user provided description
// that is returned, not the one returned by [Font.Describe]
func (fm *FontMap) FontMetadata(ft *font.Font) (family string, aspect font.Aspect) {
	item := fm.metaCache[ft]
	return item.Family, item.Aspect
}

// FindSystemFont looks for a system font with the given [family],
// returning the first match, or false is no one is found.
//
// User added fonts are ignored, and the [FontMap] must have been
// initialized with [UseSystemFonts] or this method will always return false.
//
// Family names are compared through [font.Normalize].
func (fm *FontMap) FindSystemFont(family string) (Location, bool) {
	family = font.NormalizeFamily(family)
	for _, footprint := range fm.database {
		if footprint.isUserProvided {
			continue
		}
		if footprint.Family == family {
			return footprint.Location, true
		}
	}
	return Location{}, false
}

// FindSystemFonts is the same as FindSystemFont, but returns all matched fonts.
func (fm *FontMap) FindSystemFonts(family string) []Location {
	var locations []Location
	family = font.NormalizeFamily(family)
	for _, footprint := range fm.database {
		if footprint.isUserProvided {
			continue
		}
		if footprint.Family == family {
			locations = append(locations, footprint.Location)
		}
	}

	return locations
}

// SetQuery set the families and aspect required, influencing subsequent
// [ResolveFace] calls. See also [SetScript].
func (fm *FontMap) SetQuery(query Query) {
	if len(query.Families) == 0 {
		query.Families = []string{""}
	}
	fm.query = query
	fm.built = false
}

// SetScript set the script to which the (next) runes passed to [ResolveFace]
// belongs, influencing the choice of fallback fonts.
func (fm *FontMap) SetScript(s language.Script) {
	if s == fm.script {
		return
	}
	fm.script = s
	fm.built = false
}

// candidates is a cache storing the indices into FontMap.database of footprints matching a Query
// families
type candidates struct {
	// footprints with exact match :
	// for each queried family, at most one footprint is selected
	withoutFallback []int

	// footprints matching the expanded query (where subsitutions have been applied)
	withFallback []int

	manual []int // manually inserted faces to be tried if the other candidates fail.
}

// reset slices, setting the capacity of withoutFallback to nbFamilies
func (cd *candidates) resetWithSize(nbFamilies int) {
	if cap(cd.withoutFallback) < nbFamilies { // reallocate
		cd.withoutFallback = make([]int, nbFamilies)
	}

	cd.withoutFallback = cd.withoutFallback[:0]
	cd.withFallback = cd.withFallback[:0]
	cd.manual = cd.manual[:0]
}

func (fm *FontMap) buildCandidates() {
	if fm.built {
		return
	}
	fm.candidates.resetWithSize(len(fm.query.Families))

	// first pass for an exact match
	{
		for _, family := range fm.query.Families {
			candidates := fm.database.selectByFamilyExact(family, fm.cribleBuffer, &fm.footprintsBuffer)
			if len(candidates) == 0 {
				continue
			}

			// select the correct aspects
			candidates = fm.database.retainsBestMatches(candidates, fm.query.Aspect)

			// with no system fallback, the CSS spec says
			// that only one font among the candidates must be tried
			fm.candidates.withoutFallback = append(fm.candidates.withoutFallback, candidates[0])
		}
	}

	// second pass with substitutions
	{
		candidates := fm.database.selectByFamilyWithSubs(fm.query.Families, fm.script, fm.cribleBuffer, &fm.footprintsBuffer)

		// select the correct aspects
		candidates = fm.database.retainsBestMatches(candidates, fm.query.Aspect)

		// candidates is owned by fm.footprintsBuffer: copy its content
		S := fm.candidates.withFallback
		if L := len(candidates); cap(S) < L {
			S = make([]int, L)
		} else {
			S = S[:L]
		}
		copy(S, candidates)
		fm.candidates.withFallback = S
	}

	// third pass with user provided fonts
	{
		fm.candidates.manual = fm.database.filterUserProvided(fm.candidates.manual)
		fm.candidates.manual = fm.database.retainsBestMatches(fm.candidates.manual, fm.query.Aspect)
	}

	fm.built = true
}

// returns nil if not candidates supports the rune `r`
func (fm *FontMap) resolveForRune(candidates []int, r rune) *font.Face {
	for _, footprintIndex := range candidates {
		// check the coverage
		if fp := fm.database[footprintIndex]; fp.Runes.Contains(r) {
			// try to use the font
			face, err := fm.loadFont(fp)
			if err != nil { // very unlikely; try another family
				fm.logger.Printf("failed loading face: %v", err)
				continue
			}

			return face
		}
	}

	return nil
}

// returns nil if no candidates support the language `lang`
func (fm *FontMap) resolveForLang(candidates []int, lang LangID) *font.Face {
	for _, footprintIndex := range candidates {
		// check the coverage
		if fp := fm.database[footprintIndex]; fp.Langs.Contains(lang) {
			// try to use the font
			face, err := fm.loadFont(fp)
			if err != nil { // very unlikely; try another family
				fm.logger.Printf("failed loading face: %v", err)
				continue
			}

			return face
		}
	}

	return nil
}

// ResolveFace select a font based on the current query (set by [FontMap.SetQuery] and [FontMap.SetScript]),
// and supporting the given rune, applying CSS font selection rules.
//
// Fonts are tried with the following steps :
//
//	1 - Only fonts matching exacly one of the [Query.Families] are considered; the list
//		is prunned to keep the best match with [Query.Aspect]
//	2 - Fallback fonts are considered, that is fonts with similar families and fonts
//		supporting the current script; the list is also prunned according to [Query.Aspect]
//	3 - Fonts added manually by [AddFont] and [AddFace] (prunned according to [Query.Aspect]),
//		will be searched, in the order in which they were added.
//	4 - All fonts matching the current script (set by [FontMap.SetScript]) are tried,
//		ignoring [Query.Aspect]
//
// If no fonts match after these steps, an arbitrary face will be returned.
// This face will be nil only if the underlying font database is empty,
// or if the file system is broken; otherwise the returned [font.Face] is always valid.
func (fm *FontMap) ResolveFace(r rune) (face *font.Face) {
	key := fm.lru.KeyFor(fm.query, fm.script, r)
	face, ok := fm.lru.Get(key, fm.query)
	if ok {
		return face
	}
	defer func() {
		fm.lru.Put(key, fm.query, face)
	}()

	// Build the candidates if we missed the cache. If they're already built this is a
	// no-op.
	fm.buildCandidates()

	// we first look up for an exact family match, without substitutions
	if face := fm.resolveForRune(fm.candidates.withoutFallback, r); face != nil {
		return face
	}

	// if no family has matched so far, try again with system fallback,
	// including fonts with matching script and user provided ones
	if face := fm.resolveForRune(fm.candidates.withFallback, r); face != nil {
		return face
	}

	// try manually loaded faces even if the typeface doesn't match, looking for matching aspects
	// and rune coverage.
	// Note that, when [SetScript] has been called, this step is actually not needed,
	// since the fonts supporting the given script are already added in [withFallback] fonts
	if face := fm.resolveForRune(fm.candidates.manual, r); face != nil {
		return face
	}

	fm.logger.Printf("No font matched for aspect %v, script %s, and rune %U (%c) -> searching by script coverage only", fm.query.Aspect, fm.script, r, r)
	scriptCandidates := fm.scriptMap[fm.script]
	if face := fm.resolveForRune(scriptCandidates, r); face != nil {
		return face
	}

	fm.logger.Printf("No font matched for script %s and rune %U (%c) -> returning arbitrary face", fm.script, r, r)
	// return an arbitrary face
	if fm.firstFace == nil && len(fm.database) > 0 {
		for _, fp := range fm.database {
			face, err := fm.loadFont(fp)
			if err != nil {
				// very unlikely; warn and keep going
				fm.logger.Printf("failed loading face: %v", err)
				continue
			}
			return face
		}
	}

	return fm.firstFace
	// updateFontsIndex makes sure at least one face is valid
	// and AddFont also check for valid font files, meaning that
	// a valid FontMap should always contain a valid face,
	// and we should never return a nil face.
}

// ResolveForLang returns the first face supporting the given language
// (for the actual query), or nil if no one is found.
//
// The matching logic is similar to the one used by [ResolveFace].
func (fm *FontMap) ResolveFaceForLang(lang LangID) *font.Face {
	// no-op if already built
	fm.buildCandidates()

	// we first look up for an exact family match, without substitutions
	if face := fm.resolveForLang(fm.candidates.withoutFallback, lang); face != nil {
		return face
	}

	// if no family has matched so far, try again with system fallback
	if face := fm.resolveForLang(fm.candidates.withFallback, lang); face != nil {
		return face
	}

	// try manually loaded faces even if the typeface doesn't match, looking for matching aspects
	// and rune coverage.
	if face := fm.resolveForLang(fm.candidates.manual, lang); face != nil {
		return face
	}

	return nil
}

func (fm *FontMap) loadFont(fp Footprint) (*font.Face, error) {
	if face, hasCached := fm.faceCache[fp.Location]; hasCached {
		return face, nil
	}

	// since user provided fonts are added to `faceCache`
	// we may now assume the font is stored on the file system
	face, err := fp.loadFromDisk()
	if err != nil {
		return nil, err
	}

	// add the face to the cache
	fm.cache(fp, face)

	return face, nil
}
