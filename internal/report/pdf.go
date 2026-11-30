package report

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"droidscope/internal/i18n"
)

// pdf writes a valid PDF 1.4 document with a small built-in text layout
// engine. A library would have been preferable, but none was available offline,
// and the format needed here — headings, paragraphs, tables, rules — is small
// enough that generating it directly keeps the build dependency-free.
//
// English documents use the standard Helvetica faces, which every PDF reader
// ships, so no font data is embedded and the output stays a few kilobytes.
// Persian documents cannot: Helvetica has no Arabic glyphs, so they embed
// Vazirmatn and select it as a Type0 font (see pdf_font.go) and lay every row
// out from the right margin.
type pdf struct {
	pages   []*page
	current *page
	width   float64
	height  float64
	margin  float64

	// Cursor.
	y float64

	// rtl lays the document out from the right margin with the embedded
	// Persian font. False keeps the English layout — and, importantly, the
	// English content stream — exactly as it was.
	rtl bool

	// lang is the language the document is written in. It is kept next to rtl
	// because a few engine-level fallbacks ("unavailable") belong to the
	// document, not to any section writer.
	lang i18n.Lang

	// Glyphs drawn per weight, recorded so the font objects carry exactly the
	// advances and Unicode mappings the pages use.
	usedRegular usedGlyphs
	usedBold    usedGlyphs

	title   string
	author  string
	subject string
}

type page struct {
	content strings.Builder
}

const (
	pageWidth    = 595.0 // A4 at 72 dpi
	pageHeight   = 842.0
	pageMargin   = 46.0
	contentLeft  = pageMargin
	contentWidth = pageWidth - 2*pageMargin

	// Resource names of the two weights, one pair per font kind: the standard
	// Helvetica faces draw English, the embedded Vazirmatn faces draw Persian.
	helveticaRegular = "/F1"
	helveticaBold    = "/F2"
	persianRegular   = "/FT"
	persianBold      = "/FB"

	// kvColumn is the gutter between a label and its value in a key/value row.
	kvColumn = 150.0
)

func newPDF(title, author, subject string, lang i18n.Lang) *pdf {
	doc := &pdf{
		width:       pageWidth,
		height:      pageHeight,
		margin:      pageMargin,
		rtl:         lang == i18n.FA,
		lang:        lang,
		usedRegular: usedGlyphs{},
		usedBold:    usedGlyphs{},
		title:       title,
		author:      author,
		subject:     subject,
	}
	doc.newPage()
	return doc
}

func (d *pdf) newPage() {
	d.current = &page{}
	d.pages = append(d.pages, d.current)
	d.y = d.height - d.margin
}

// ensureSpace starts a new page when the cursor would overflow.
func (d *pdf) ensureSpace(needed float64) {
	if d.y-needed < d.margin {
		d.newPage()
	}
}

// escape encodes a string for a PDF literal. Only the characters that would
// break the syntax are escaped; the standard fonts use WinAnsi encoding, so
// anything outside Latin-1 is transliterated by sanitize instead.
// escape encodes a string for a PDF literal. Only the characters that would
// break the syntax are escaped.
//
// This works on bytes, not runes, on purpose. sanitize() has already reduced the
// text to WinAnsi, where a degree sign is the single byte 0xB0. Iterating runes
// would decode that lone byte as invalid UTF-8 and replace it with U+FFFD, which
// is how "83°C" was turning into "83ï¿½C" in the rendered file.
func escape(text string) string {
	var builder strings.Builder
	builder.Grow(len(text) + 8)

	for index := 0; index < len(text); index++ {
		character := text[index]
		switch character {
		case '\\':
			builder.WriteString(`\\`)
		case '(':
			builder.WriteString(`\(`)
		case ')':
			builder.WriteString(`\)`)
		case '\r':
			// dropped
		default:
			builder.WriteByte(character)
		}
	}
	return builder.String()
}

// sanitize maps characters the standard fonts cannot render onto readable
// equivalents. This keeps the report honest: a degree sign becomes "°" (which
// WinAnsi does have), and an em dash becomes "-".
func sanitize(text string) string {
	var builder strings.Builder
	for _, r := range text {
		switch {
		case r == '°':
			builder.WriteByte(0xB0) // degree sign in WinAnsi
		case r == '—' || r == '–':
			builder.WriteByte('-')
		case r == '·':
			builder.WriteByte(0xB7)
		case r == '²':
			builder.WriteByte(0xB2)
		case r == '³':
			builder.WriteByte(0xB3)
		case r == '’' || r == '‘':
			builder.WriteByte('\'')
		case r == '“' || r == '”':
			builder.WriteByte('"')
		case r == '…':
			builder.WriteString("...")
		case r == '→':
			builder.WriteString("->")
		case r == '⇩' || r == '↓':
			builder.WriteString("v")
		case r == '⇧' || r == '↑':
			builder.WriteString("^")
		case r == '◉':
			builder.WriteString("*")
		case r == '✓':
			builder.WriteString("ok")
		case r < 32:
			builder.WriteByte(' ')
		case r > 0x7E && r < 0xA0:
			builder.WriteByte(' ')
		case r > 0xFF:
			// No WinAnsi equivalent; drop rather than emit a broken glyph.
			builder.WriteByte(' ')
		default:
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// text draws a single line at the current cursor and advances it.
func (d *pdf) text(value string, size float64, bold bool, gray float64, indent float64) {
	if d.rtl {
		if strings.TrimSpace(value) == "" {
			d.y -= size * 0.6
			return
		}
		d.ensureSpace(size * 1.4)

		// A dash bullet is drawn at the right margin and the sentence hangs to
		// its left. Leaving "- " inside the shaped string let the bidi
		// algorithm push the neutral dash to the far end of the line, where it
		// read as a trailing hyphen instead of a bullet.
		if strings.HasPrefix(value, "- ") {
			right := contentLeft + contentWidth - indent
			d.textRight("-", right, d.y, size, false, gray)
			d.textRight(strings.TrimPrefix(value, "- "), right-10, d.y, size, bold, gray)
			d.y -= size * 1.32
			return
		}

		d.textRight(value, contentLeft+contentWidth-indent, d.y, size, bold, gray)
		d.y -= size * 1.32
		return
	}

	value = sanitize(value)
	if strings.TrimSpace(value) == "" {
		d.y -= size * 0.6
		return
	}

	d.ensureSpace(size * 1.4)
	font := helveticaRegular
	if bold {
		font = helveticaBold
	}

	fmt.Fprintf(&d.current.content, "BT %s %.2f Tf %.3f g %.2f %.2f Td (%s) Tj ET\n",
		font, size, gray, contentLeft+indent, d.y, escape(value))
	d.y -= size * 1.32
}

// textRight draws one line of Persian text with its right edge at right.
//
// The glyphs travel as two-byte CIDs instead of a string literal. The embedded
// font is selected with Identity-H, so the text never passes through the
// WinAnsi path — sanitize() would replace every Persian letter with a space.
func (d *pdf) textRight(value string, right, y float64, size float64, bold bool, gray float64) {
	if strings.TrimSpace(value) == "" {
		return
	}

	line := shapeLine(value, d.face(bold))
	if len(line) == 0 {
		return
	}

	width := 0
	for _, glyph := range line {
		width += glyph.Advance
	}

	font := persianRegular
	if bold {
		font = persianBold
	}

	d.record(bold, line)
	fmt.Fprintf(&d.current.content, "BT %s %.2f Tf %.3f g 1 0 0 1 %.2f %.2f Tm <%s> Tj ET\n",
		font, size, gray, right-float64(width)*size/shapeEm, y, glyphHex(line))
}

// glyphHex encodes a laid-out line as the big-endian CIDs that a Tj operator
// reads when the font is selected with Identity-H.
func glyphHex(line []shapedGlyph) string {
	var out strings.Builder
	out.Grow(len(line) * 4)
	for _, glyph := range line {
		fmt.Fprintf(&out, "%04X", glyph.CID)
	}
	return out.String()
}

// wrap breaks text into lines that fit the given width. Helvetica average
// character width is roughly 0.5 em, which is accurate enough for prose.
func wrap(value string, size, width float64) []string {
	if value == "" {
		return nil
	}

	// 0.5 em per character is the practical average for Helvetica.
	maxChars := int(width / (size * 0.5))
	if maxChars < 8 {
		maxChars = 8
	}

	var lines []string
	for _, paragraph := range strings.Split(value, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}

		// Words longer than the column — counter paths, registry keys — are
		// split mid-word. Letting them through would push text into the next
		// column and overlap it.
		expanded := make([]string, 0, len(words))
		for _, word := range words {
			for len(word) > maxChars {
				expanded = append(expanded, word[:maxChars])
				word = word[maxChars:]
			}
			if word != "" {
				expanded = append(expanded, word)
			}
		}
		if len(expanded) == 0 {
			lines = append(lines, "")
			continue
		}

		current := expanded[0]
		for _, word := range expanded[1:] {
			if len(current)+1+len(word) <= maxChars {
				current += " " + word
				continue
			}
			lines = append(lines, current)
			current = word
		}
		lines = append(lines, current)
	}
	return lines
}

// wrapRTL breaks text into lines that fit the given width, measuring the shaped
// width of every candidate line. The character-count heuristic in wrap() cannot
// be reused for Persian: the letters of a word join into different glyphs, so
// rune count says almost nothing about how much room a word needs.
func (d *pdf) wrapRTL(value string, size, width float64) []string {
	face := d.face(false)
	if value == "" || face == nil {
		return nil
	}

	// The wrapping budget in thousandths of an em, which is what shaping
	// returns and what the /W array declares.
	limit := width * shapeEm / size
	measure := func(text string) float64 {
		total := 0
		for _, glyph := range shapeLine(text, face) {
			total += glyph.Advance
		}
		return float64(total)
	}

	var lines []string
	for _, block := range strings.Split(value, "\n") {
		words := strings.Fields(block)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}

		line := ""
		for _, word := range words {
			pieces := []string{word}
			if measure(word) > limit {
				// A word wider than the column — a path, a registry key — is
				// split mid-word. The fragments lose the joined forms they
				// would have had, which beats letting the text run off the page.
				pieces = splitRunes(word, measure, limit)
			}

			for _, piece := range pieces {
				if line == "" {
					line = piece
					continue
				}
				if measure(line+" "+piece) <= limit {
					line += " " + piece
					continue
				}
				lines = append(lines, line)
				line = piece
			}
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// splitRunes cuts a word into fragments no wider than limit. A single rune that
// is too wide on its own still gets a line rather than being dropped.
func splitRunes(word string, measure func(string) float64, limit float64) []string {
	var pieces []string
	current := ""
	for _, r := range word {
		candidate := current + string(r)
		if current != "" && measure(candidate) > limit {
			pieces = append(pieces, current)
			current = string(r)
			continue
		}
		current = candidate
	}
	if current != "" {
		pieces = append(pieces, current)
	}
	return pieces
}

// paragraph draws wrapped prose.
func (d *pdf) paragraph(value string, size, gray float64) {
	if d.rtl {
		for _, line := range d.wrapRTL(value, size, contentWidth) {
			d.text(line, size, false, gray, 0)
		}
		return
	}

	for _, line := range wrap(value, size, contentWidth) {
		d.text(line, size, false, gray, 0)
	}
}

// heading draws a section title with a rule above it.
func (d *pdf) heading(value string) {
	d.y -= 6
	d.ensureSpace(40)
	d.rule(0.6, 0.55)
	d.y -= 4
	if !d.rtl {
		// Persian script has no case; upper-casing it is a no-op at best.
		value = strings.ToUpper(value)
	}
	d.text(value, 11.5, true, 0.12, 0)
	d.y -= 2
}

// subheading draws a smaller title.
func (d *pdf) subheading(value string) {
	d.y -= 2
	d.ensureSpace(24)
	d.text(value, 9.5, true, 0.25, 0)
}

// rule draws a horizontal line.
func (d *pdf) rule(thickness, gray float64) {
	d.ensureSpace(6)
	fmt.Fprintf(&d.current.content, "%.3f G %.2f w %.2f %.2f m %.2f %.2f l S\n",
		gray, thickness, contentLeft, d.y, contentLeft+contentWidth, d.y)
	d.y -= 6
}

// kv draws a label/value row, which is the workhorse of the report.
func (d *pdf) kv(label, value string) {
	if d.rtl {
		if strings.TrimSpace(value) == "" {
			value = i18n.T(i18n.FA, "report.common.unavailable", nil)
		}
		d.ensureSpace(16)

		// Mirrored row: the label sits at the right margin and the value in a
		// column to its left, keeping the 150 pt gutter of the English layout.
		d.textRight(label, contentLeft+contentWidth, d.y, 8.5, false, 0.42)
		d.textRight(value, contentLeft+contentWidth-kvColumn, d.y, 8.5, true, 0.14)
		d.y -= 14
		return
	}

	label = sanitize(label)
	value = sanitize(value)
	if strings.TrimSpace(value) == "" {
		value = "unavailable"
	}

	d.ensureSpace(16)

	// Label in a fixed left column, value to its right.
	fmt.Fprintf(&d.current.content, "BT %s 8.5 Tf 0.42 g %.2f %.2f Td (%s) Tj ET\n",
		helveticaRegular, contentLeft, d.y, escape(label))
	fmt.Fprintf(&d.current.content, "BT %s 8.5 Tf 0.14 g %.2f %.2f Td (%s) Tj ET\n",
		helveticaBold, contentLeft+kvColumn, d.y, escape(value))
	d.y -= 14
}

// bar draws a small horizontal bar, used for category scores.
func (d *pdf) bar(ratio float64, gray float64) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}

	width := 90.0
	left := contentLeft + contentWidth - width
	if d.rtl {
		// The English row puts its label on the left and the bar on the right.
		// Mirroring the row moves the label to the right margin, so the bar
		// moves to the left margin; at the right edge it would be drawn over
		// the label.
		left = contentLeft
	}
	fmt.Fprintf(&d.current.content, "0.88 g %.2f %.2f %.2f 5 re f\n",
		left, d.y-1, width)

	fill := width * ratio
	if d.rtl {
		// Mirror the fill too, so the bar grows from the end a right-to-left
		// reader starts at.
		fmt.Fprintf(&d.current.content, "%.3f g %.2f %.2f %.2f 5 re f\n",
			gray, left+width-fill, d.y-1, fill)
	} else {
		fmt.Fprintf(&d.current.content, "%.3f g %.2f %.2f %.2f 5 re f\n",
			gray, left, d.y-1, fill)
	}
	d.y -= 10
}

// table draws rows of cells with fixed proportional widths. In a Persian
// document the first column takes the rightmost slot and the rest run left, so
// columnStart holds a column's right edge instead of its left edge.
func (d *pdf) table(headers []string, rows [][]string, widths []float64) {
	if len(headers) == 0 {
		return
	}

	total := 0.0
	for _, width := range widths {
		total += width
	}
	if total <= 0 {
		return
	}

	columnW := make([]float64, len(widths))
	columnStart := make([]float64, len(widths))
	if d.rtl {
		cursor := contentLeft + contentWidth
		for index, width := range widths {
			columnW[index] = contentWidth * width / total
			columnStart[index] = cursor
			cursor -= columnW[index]
		}
	} else {
		cursor := contentLeft
		for index, width := range widths {
			columnW[index] = contentWidth * width / total
			columnStart[index] = cursor
			cursor += columnW[index]
		}
	}

	d.ensureSpace(20)
	for index, header := range headers {
		d.cell(columnStart[index], d.y, strings.ToUpper(header), 7.5, true, 0.45)
	}
	d.y -= 10
	d.rule(0.4, 0.82)

	for _, row := range rows {
		// Wrap the tallest cell so nothing is clipped.
		lines := 1
		wrapped := make([][]string, len(row))
		for index, cell := range row {
			if index >= len(columnW) {
				continue
			}
			if d.rtl {
				wrapped[index] = d.wrapRTL(cell, 8, columnW[index]-6)
			} else {
				wrapped[index] = wrap(cell, 8, columnW[index]-6)
			}
			if len(wrapped[index]) > lines {
				lines = len(wrapped[index])
			}
		}

		height := float64(lines)*10.5 + 4
		d.ensureSpace(height)

		for line := 0; line < lines; line++ {
			for index := range row {
				if index >= len(wrapped) || line >= len(wrapped[index]) {
					continue
				}
				d.cell(columnStart[index], d.y, wrapped[index][line], 8, false, 0.2)
			}
			d.y -= 10.5
		}
		d.y -= 3
	}
}

// cell draws one table cell anchored at x, which is its left edge in English and
// its right edge in Persian.
func (d *pdf) cell(x, y float64, value string, size float64, bold bool, gray float64) {
	if d.rtl {
		d.textRight(value, x, y, size, bold, gray)
		return
	}
	d.textAt(x, y, value, size, bold, gray)
}

// textAt draws text at an absolute position without moving the cursor.
func (d *pdf) textAt(x, y float64, value string, size float64, bold bool, gray float64) {
	if d.rtl {
		// The section writers pass a distance from the left margin; mirroring it
		// keeps their call sites unchanged while the row itself runs from the
		// right margin, so x = contentLeft means "the right edge".
		d.textRight(value, contentLeft+contentWidth-(x-contentLeft), y, size, bold, gray)
		return
	}

	value = sanitize(value)
	if value == "" {
		return
	}
	font := helveticaRegular
	if bold {
		font = helveticaBold
	}
	fmt.Fprintf(&d.current.content, "BT %s %.2f Tf %.3f g %.2f %.2f Td (%s) Tj ET\n",
		font, size, gray, x, y, escape(value))
}

// build serialises the document.
//
// Objects are reserved before anything is written, so cross-references are
// correct by construction rather than patched afterwards: the page tree has to
// point at page objects, and each page has to point at its own content stream.
// Getting that order wrong produces a file that looks like a PDF and opens in
// nothing. The allocator is also what lets an embedded Persian font add its
// five objects per weight without shifting every later reference.
func (d *pdf) build() []byte {
	writer := &pdfWriter{}

	catalogNumber := writer.reserve()
	pagesNumber := writer.reserve()

	regularName, boldName := helveticaRegular, helveticaBold
	var regularFont, boldFont int
	if d.rtl {
		regularName, boldName = persianRegular, persianBold
		regularFont, boldFont = d.writeEmbeddedFonts(writer)
	} else {
		regularFont, boldFont = writeStandardFonts(writer)
	}

	writer.set(catalogNumber, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pagesNumber))

	kids := make([]string, 0, len(d.pages))
	for _, p := range d.pages {
		pageNumber := writer.reserve()
		contentNumber := writer.reserve()

		content := p.content.String()
		writer.set(contentNumber, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream",
			len(content), content))
		writer.set(pageNumber, fmt.Sprintf(
			"<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.0f %.0f] "+
				"/Resources << /Font << %s %d 0 R %s %d 0 R >> >> /Contents %d 0 R >>",
			pagesNumber, d.width, d.height,
			regularName, regularFont, boldName, boldFont, contentNumber))

		kids = append(kids, fmt.Sprintf("%d 0 R", pageNumber))
	}

	writer.set(pagesNumber, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>",
		strings.Join(kids, " "), len(d.pages)))

	infoNumber := writer.reserve()
	writer.set(infoNumber, fmt.Sprintf(
		"<< /Title (%s) /Author (%s) /Subject (%s) /Producer (DroidScope) /CreationDate (D:%s) >>",
		escape(sanitize(d.title)), escape(sanitize(d.author)),
		escape(sanitize(d.subject)), time.Now().Format("20060102150405")))

	var out strings.Builder
	out.Grow(4096)

	out.WriteString("%PDF-1.4\n")
	// A binary comment marks the file as containing binary data, which stops
	// tools from treating it as text and mangling line endings.
	out.WriteString("%\xE2\xE3\xCF\xD3\n")

	// Offsets are 1-based by object number; entry 0 is the free-list head.
	offsets := make([]int, 0, len(writer.bodies)+1)

	for index, body := range writer.bodies {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", index+1, body)
	}

	total := len(writer.bodies) + 1
	xrefOffset := out.Len()

	fmt.Fprintf(&out, "xref\n0 %d\n", total)
	out.WriteString("0000000000 65535 f \n")
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}

	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		total, catalogNumber, infoNumber, xrefOffset)

	return []byte(out.String())
}

// pdfWriter collects object bodies, so the builder never hard-codes object
// numbers. Numbers are handed out in reservation order and the xref is written
// from the same slice, which means a reference cannot point at a body that was
// never reserved.
type pdfWriter struct {
	bodies []string
}

// reserve allocates the next object number for a body that set() fills in later.
func (w *pdfWriter) reserve() int {
	w.bodies = append(w.bodies, "")
	return len(w.bodies)
}

// set fills a reserved object.
func (w *pdfWriter) set(number int, body string) {
	w.bodies[number-1] = body
}

// add reserves an object and fills it in one step.
func (w *pdfWriter) add(body string) int {
	number := w.reserve()
	w.set(number, body)
	return number
}

// sortStrings is a tiny helper used by the report sections.
func sortStrings(values []string) []string {
	sorted := append([]string(nil), values...)
	sort.Strings(sorted)
	return sorted
}

// trim shortens text for a table cell. It counts runes, not bytes: slicing a
// Persian sentence by byte would cut a letter in half and leave the PDF with a
// replacement glyph where the table cell was truncated.
func trim(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	if limit <= 3 {
		return string(runes[:limit])
	}
	return string(runes[:limit-3]) + "..."
}

// asciiOnly is used for the PDF metadata, where non-Latin characters would
// corrupt the literal string.
func asciiOnly(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if r < 128 && unicode.IsPrint(r) {
			builder.WriteRune(r)
		} else {
			builder.WriteByte(' ')
		}
	}
	return builder.String()
}
