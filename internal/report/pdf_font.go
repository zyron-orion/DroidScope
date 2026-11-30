package report

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"

	"github.com/go-text/typesetting/bidi"
	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// Persian report text cannot use the standard fonts: Helvetica has no Arabic
// glyphs at all. A PDF only reaches a font outside WinAnsi by embedding it, so
// the report carries Vazirmatn — a libre (OFL, see fonts/OFL.txt) Persian and
// Latin family — and stays a single self-contained binary: nothing has to be
// installed on the machine that writes or reads the report.
//
// The text is laid out with a pure-Go HarfBuzz port and a bidi implementation
// from the same module, so joining, ligatures and mixed-direction lines come
// out the way a text engine would render them rather than as isolated forms in
// the wrong order.

//go:embed fonts/Vazirmatn-Regular.ttf
var vazirmatnRegular []byte

//go:embed fonts/Vazirmatn-Bold.ttf
var vazirmatnBold []byte

// shapeEm is the em size text is shaped at. PDF measures glyph widths in
// thousandths of an em, so shaping at exactly that size makes every advance the
// value the /W array needs, with no rescaling and no rounding drift.
const shapeEm = 1000

// parsedFont is one embedded weight plus the metrics its font descriptor needs,
// already converted to thousandths of an em.
type parsedFont struct {
	face *font.Face
	ttf  []byte // the original file, embedded as the FontFile2 stream

	ascent    float64
	descent   float64
	capHeight float64
	bounds    [4]float64 // FontBBox: xMin yMin xMax yMax
}

var (
	fontsOnce sync.Once
	fonts     [2]*parsedFont // 0: regular, 1: bold
	fontsErr  error
)

// embeddedFont returns one parsed weight. It returns nil when the font could
// not be read at all; the report then falls back to the standard fonts so the
// file stays valid, and TestEmbeddedFontsParse makes sure that never happens.
func embeddedFont(bold bool) *parsedFont {
	fontsOnce.Do(func() {
		sources := [2][]byte{vazirmatnRegular, vazirmatnBold}
		for index, source := range sources {
			parsed, err := parseEmbeddedFont(source)
			if err != nil {
				fontsErr = err
				return
			}
			fonts[index] = parsed
		}
	})

	if bold {
		return fonts[1]
	}
	return fonts[0]
}

func parseEmbeddedFont(data []byte) (*parsedFont, error) {
	face, err := font.ParseTTF(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse embedded font: %w", err)
	}

	scale := 1000 / float64(face.Upem())
	out := &parsedFont{face: face, ttf: data}

	if extents, ok := face.FontHExtents(); ok {
		out.ascent = float64(extents.Ascender) * scale
		out.descent = float64(extents.Descender) * scale
	} else {
		out.ascent, out.descent = 800, -200
	}
	out.capHeight = float64(face.LineMetric(font.CapHeight)) * scale

	if xMin, yMin, xMax, yMax, ok := sfntBounds(data); ok {
		out.bounds = [4]float64{
			float64(xMin) * scale, float64(yMin) * scale,
			float64(xMax) * scale, float64(yMax) * scale,
		}
	} else {
		out.bounds = [4]float64{-200, -300, 1100, 1000}
	}

	return out, nil
}

// sfntBounds reads the FontBBox out of the TrueType 'head' table. The shaping
// library exposes the vertical metrics but not the bounding box, and a PDF font
// descriptor wants both.
func sfntBounds(data []byte) (xMin, yMin, xMax, yMax int16, ok bool) {
	// sfnt header: version(4) numTables(2) searchRange(2) entrySelector(2)
	// rangeShift(2), then one 16-byte record per table: tag, checksum, offset,
	// length.
	if len(data) < 12 {
		return 0, 0, 0, 0, false
	}

	tables := int(binary.BigEndian.Uint16(data[4:]))
	for index := 0; index < tables; index++ {
		record := 12 + index*16
		if record+16 > len(data) {
			return 0, 0, 0, 0, false
		}
		if string(data[record:record+4]) != "head" {
			continue
		}

		offset := int(binary.BigEndian.Uint32(data[record+8:]))
		if offset < 0 || offset+44 > len(data) {
			return 0, 0, 0, 0, false
		}

		// 'head' is fixed-width: xMin, yMin, xMax and yMax are the last four
		// int16 fields, after flags, unitsPerEm and the two timestamps.
		header := data[offset : offset+44]
		return int16(binary.BigEndian.Uint16(header[36:])),
			int16(binary.BigEndian.Uint16(header[38:])),
			int16(binary.BigEndian.Uint16(header[40:])),
			int16(binary.BigEndian.Uint16(header[42:])), true
	}
	return 0, 0, 0, 0, false
}

// shapedGlyph is one glyph of a laid-out line, in visual order.
type shapedGlyph struct {
	CID     uint16 // glyph index; with Identity-H the CID is the glyph index
	Advance int    // horizontal advance in thousandths of an em
	Text    string // the runes this glyph stands for, for the ToUnicode map
}

// shapeLine lays one line out from left to right. The bidi algorithm splits the
// string into runs of a single direction, each run is shaped with HarfBuzz, and
// the runs are concatenated in visual order — which is what a content stream
// draws, since PDF text always advances to the right.
func shapeLine(text string, face *font.Face) []shapedGlyph {
	if face == nil || text == "" {
		return nil
	}

	runes := []rune(text)
	var paragraph bidi.Paragraph
	segmented := paragraph.SegmentString(text, paragraphDirection(runes))

	runs := make([]bidi.Run, 0, segmented.NumRuns())
	for index := 0; index < segmented.NumRuns(); index++ {
		runs = append(runs, segmented.Run(index))
	}
	runs = visualRuns(runs)

	shaper := &shaping.HarfbuzzShaper{}
	glyphs := make([]shapedGlyph, 0, len(runes))

	for _, run := range runs {
		direction := di.DirectionRTL
		if run.IsLeftToRight() {
			direction = di.DirectionLTR
		}

		output := shaper.Shape(shaping.Input{
			Text:      runes,
			RunStart:  run.Start,
			RunEnd:    run.End,
			Direction: direction,
			Face:      face,
			Size:      fixed.I(shapeEm),
			Script:    runScript(runes[run.Start:run.End]),
			Language:  language.NewLanguage("fa"),
		})

		for _, glyph := range output.Glyphs {
			cid := glyph.GlyphID
			if cid == font.EmptyGlyph || cid > 0xFFFF {
				// The shaper substitutes this sentinel for a space the font
				// has no glyph for. The embedded family always has one; using
				// it keeps the fallback from drawing a notdef box.
				space, found := face.NominalGlyph(' ')
				if !found {
					continue
				}
				cid = space
			}

			glyphs = append(glyphs, shapedGlyph{
				CID:     uint16(cid),
				Advance: int(math.Round(float64(glyph.Advance) / 64)),
				Text:    glyphText(runes, glyph),
			})
		}
	}

	return glyphs
}

// paragraphDirection applies the first-strong-character rule of the bidi
// algorithm: a line that begins with Persian is laid out right to left, while a
// line of Latin text keeps left-to-right order. Without this a value like
// "5.0 GB" would be reordered, because a number and a following Latin word are
// separated by a space that takes the paragraph direction.
func paragraphDirection(runes []rune) bidi.Direction {
	for _, r := range runes {
		if !unicode.IsLetter(r) {
			continue
		}
		if isRightToLeftScript(language.LookupScript(r)) {
			return bidi.RightToLeft
		}
		return bidi.LeftToRight
	}

	// A line of digits and separators — "82 / 100", "23 %", a timestamp — has no
	// strong character to follow, and numbers always read left to right.
	return bidi.LeftToRight
}

// isRightToLeftScript reports whether a script is written right to left.
func isRightToLeftScript(script language.Script) bool {
	switch script {
	case language.Arabic, language.Hebrew, language.Syriac, language.Thaana,
		language.Nko, language.Samaritan, language.Mandaic, language.Adlam:
		return true
	}
	return false
}

// visualRuns puts the runs in the order they are drawn, following the bidi
// algorithm's reordering rule: from the highest level down to the lowest odd
// level, reverse every contiguous sequence of runs at that level or higher.
//
// For a line that is wholly right to left — every Persian sentence — this is
// simply "reverse the runs", but a paragraph that mixes directions needs the
// per-level passes to keep the left-to-right islands intact.
func visualRuns(runs []bidi.Run) []bidi.Run {
	ordered := append([]bidi.Run(nil), runs...)

	highest, lowestOdd := 0, 0
	for _, run := range ordered {
		if level := int(run.Level); level > highest {
			highest = level
		}
		if run.Level%2 == 1 && (lowestOdd == 0 || int(run.Level) < lowestOdd) {
			lowestOdd = int(run.Level)
		}
	}
	if lowestOdd == 0 {
		return ordered // nothing to reorder: the line has no right-to-left run
	}

	for level := highest; level >= lowestOdd; level-- {
		for index := 0; index < len(ordered); {
			if int(ordered[index].Level) < level {
				index++
				continue
			}
			start := index
			for index < len(ordered) && int(ordered[index].Level) >= level {
				index++
			}
			for left, right := start, index-1; left < right; left, right = left+1, right-1 {
				ordered[left], ordered[right] = ordered[right], ordered[left]
			}
		}
	}

	return ordered
}

// runScript resolves a run's script from its first strongly scripted rune.
// Punctuation and digits carry no script of their own and inherit the one
// around them, which for these reports is Arabic.
func runScript(runes []rune) language.Script {
	for _, r := range runes {
		if script := language.LookupScript(r); script.Strong() {
			return script
		}
	}
	return language.Arabic
}

// glyphText returns the runes a shaped glyph cluster came from. A cluster can
// cover several runes (a lam-alef ligature) or share one rune with its
// neighbours (a base letter and its mark).
func glyphText(runes []rune, glyph shaping.Glyph) string {
	start := glyph.ClusterIndex
	if start < 0 || start >= len(runes) {
		return ""
	}

	end := start + glyph.RuneCount
	if end > len(runes) || end <= start {
		end = start + 1
	}
	return string(runes[start:end])
}

// glyphInfo is what the PDF has to know about a CID: how far it advances and
// which text it stands for.
type glyphInfo struct {
	advance int
	text    string
}

// usedGlyphs records every CID a document drew, keyed by CID. It is filled while
// drawing and read once, when the font objects are written.
type usedGlyphs map[uint16]glyphInfo

// add records a drawn glyph. The first occurrence wins: an advance belongs to
// the glyph, so later draws of the same CID must not disagree with the /W entry
// already chosen for it.
func (u usedGlyphs) add(glyph shapedGlyph) {
	if _, seen := u[glyph.CID]; seen {
		return
	}
	u[glyph.CID] = glyphInfo{advance: glyph.Advance, text: glyph.Text}
}

// face returns the embedded face for one weight.
func (d *pdf) face(bold bool) *font.Face {
	if parsed := embeddedFont(bold); parsed != nil {
		return parsed.face
	}
	return nil
}

// record notes the glyphs a page drew, so build() can write the /W array and the
// ToUnicode map that match the content streams exactly.
func (d *pdf) record(bold bool, line []shapedGlyph) {
	used := d.usedRegular
	if bold {
		used = d.usedBold
	}
	for _, glyph := range line {
		used.add(glyph)
	}
}

// sortedCIDs returns the recorded glyph ids in ascending order.
func (u usedGlyphs) sortedCIDs() []int {
	cids := make([]int, 0, len(u))
	for cid := range u {
		cids = append(cids, int(cid))
	}
	sort.Ints(cids)
	return cids
}

// widthArray renders the /W array of the CIDFont: one entry per used glyph,
// with consecutive CIDs grouped into a single list.
func widthArray(used usedGlyphs) string {
	cids := used.sortedCIDs()

	var out strings.Builder
	out.WriteString("[")
	for index := 0; index < len(cids); {
		first := index
		for index+1 < len(cids) && cids[index+1] == cids[index]+1 {
			index++
		}

		fmt.Fprintf(&out, " %d [", cids[first])
		for _, cid := range cids[first : index+1] {
			fmt.Fprintf(&out, " %d", used[uint16(cid)].advance)
		}
		out.WriteString(" ]")
		index++
	}
	out.WriteString(" ]")
	return out.String()
}

// toUnicodeCMap builds the map from CID back to Unicode. Without it a reader
// can draw the page but not extract a single Persian word: every character
// would come back as a glyph index.
func toUnicodeCMap(used usedGlyphs) string {
	cids := used.sortedCIDs()

	var out strings.Builder
	out.WriteString("/CIDInit /ProcSet findresource begin\n")
	out.WriteString("12 dict begin\n")
	out.WriteString("begincmap\n")
	out.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	out.WriteString("/CMapName /Adobe-Identity-UCS def\n")
	out.WriteString("/CMapType 2 def\n")
	out.WriteString("1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")

	// A bfchar block holds at most 100 mappings, so long documents are split
	// into several blocks.
	const blockSize = 100
	for start := 0; start < len(cids); start += blockSize {
		end := start + blockSize
		if end > len(cids) {
			end = len(cids)
		}

		fmt.Fprintf(&out, "%d beginbfchar\n", end-start)
		for _, cid := range cids[start:end] {
			fmt.Fprintf(&out, "<%04X> <%s>\n", cid, utf16BE(used[uint16(cid)].text))
		}
		out.WriteString("endbfchar\n")
	}

	out.WriteString("endcmap\n")
	out.WriteString("CMapName currentdict /CMap defineresource pop\n")
	out.WriteString("end\n")
	out.WriteString("end\n")
	return out.String()
}

// utf16BE encodes text as the big-endian UTF-16 string a ToUnicode entry holds.
func utf16BE(text string) string {
	var out strings.Builder
	out.Grow(len(text) * 4)

	for _, r := range text {
		if r > 0xFFFF {
			high, low := utf16.EncodeRune(r)
			fmt.Fprintf(&out, "%04X%04X", high, low)
			continue
		}
		fmt.Fprintf(&out, "%04X", r)
	}
	return out.String()
}

// streamObject wraps binary data in an indirect stream. The newline after the
// payload is not counted by /Length, which must hold the data size exactly.
func streamObject(data []byte, extra string) string {
	return fmt.Sprintf("<< /Length %d%s >>\nstream\n%s\nendstream", len(data), extra, data)
}

// writeStandardFonts reserves the two Helvetica objects the English layout
// draws with and returns their object numbers.
func writeStandardFonts(w *pdfWriter) (regular, bold int) {
	regular = w.add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	bold = w.add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	return regular, bold
}

// writeEmbeddedFonts reserves the objects for the two Persian fonts and returns
// their object numbers.
func (d *pdf) writeEmbeddedFonts(w *pdfWriter) (regular, bold int) {
	regularFace, boldFace := embeddedFont(false), embeddedFont(true)
	if regularFace == nil || boldFace == nil {
		// Parsing happens once at start-up and TestEmbeddedFontsParse keeps
		// this branch unreachable, but a report that opens without Persian
		// beats a report that does not open at all.
		return writeStandardFonts(w)
	}

	return writeEmbeddedFont(w, "Vazirmatn", regularFace, d.usedRegular),
		writeEmbeddedFont(w, "Vazirmatn-Bold", boldFace, d.usedBold)
}

// writeEmbeddedFont writes one Type0 font: the Type0 dictionary that pages
// select, its descendant CIDFont, the descriptor, the font file itself and the
// ToUnicode map. It returns the object number of the Type0 dictionary.
func writeEmbeddedFont(w *pdfWriter, name string, parsed *parsedFont, used usedGlyphs) int {
	type0 := w.reserve()
	descendant := w.reserve()
	descriptor := w.reserve()
	file := w.reserve()
	toUnicode := w.reserve()

	w.set(type0, fmt.Sprintf(
		"<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H "+
			"/DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>",
		name, descendant, toUnicode))

	// CIDToGIDMap /Identity means the CID *is* the glyph index, which is why the
	// content streams below can write raw glyph ids.
	w.set(descendant, fmt.Sprintf(
		"<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s "+
			"/CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> "+
			"/FontDescriptor %d 0 R /CIDToGIDMap /Identity /DW %d /W %s >>",
		name, descriptor, shapeEm, widthArray(used)))

	w.set(descriptor, fmt.Sprintf(
		"<< /Type /FontDescriptor /FontName /%s /Flags 4 /FontBBox [%.0f %.0f %.0f %.0f] "+
			"/ItalicAngle 0 /Ascent %.0f /Descent %.0f /CapHeight %.0f /StemV 80 /FontFile2 %d 0 R >>",
		name, parsed.bounds[0], parsed.bounds[1], parsed.bounds[2], parsed.bounds[3],
		parsed.ascent, parsed.descent, parsed.capHeight, file))

	// A TrueType program is stored in a FontFile2 stream, whose /Length1 is the
	// size of the uncompressed font file.
	w.set(file, streamObject(parsed.ttf, fmt.Sprintf(" /Length1 %d", len(parsed.ttf))))
	w.set(toUnicode, streamObject([]byte(toUnicodeCMap(used)), ""))
	return type0
}
