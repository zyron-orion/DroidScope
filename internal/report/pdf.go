package report

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// pdf writes a valid PDF 1.4 document with a small built-in text layout
// engine. A library would have been preferable, but none was available offline,
// and the format needed here — headings, paragraphs, tables, rules — is small
// enough that generating it directly keeps the build dependency-free.
//
// The file uses the standard Helvetica faces, which every PDF reader ships, so
// no font data is embedded and the output stays a few kilobytes.
type pdf struct {
	pages   []*page
	current *page
	width   float64
	height  float64
	margin  float64

	// Cursor.
	y float64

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
)

func newPDF(title, author, subject string) *pdf {
	doc := &pdf{
		width:   pageWidth,
		height:  pageHeight,
		margin:  pageMargin,
		title:   title,
		author:  author,
		subject: subject,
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
	value = sanitize(value)
	if strings.TrimSpace(value) == "" {
		d.y -= size * 0.6
		return
	}

	d.ensureSpace(size * 1.4)
	font := "/F1"
	if bold {
		font = "/F2"
	}

	fmt.Fprintf(&d.current.content, "BT %s %.2f Tf %.3f g %.2f %.2f Td (%s) Tj ET\n",
		font, size, gray, contentLeft+indent, d.y, escape(value))
	d.y -= size * 1.32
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

// paragraph draws wrapped prose.
func (d *pdf) paragraph(value string, size, gray float64) {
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
	d.text(strings.ToUpper(value), 11.5, true, 0.12, 0)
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
	label = sanitize(label)
	value = sanitize(value)
	if strings.TrimSpace(value) == "" {
		value = "unavailable"
	}

	d.ensureSpace(16)

	// Label in a fixed left column, value to its right.
	fmt.Fprintf(&d.current.content, "BT /F1 8.5 Tf 0.42 g %.2f %.2f Td (%s) Tj ET\n",
		contentLeft, d.y, escape(label))
	fmt.Fprintf(&d.current.content, "BT /F2 8.5 Tf 0.14 g %.2f %.2f Td (%s) Tj ET\n",
		contentLeft+150, d.y, escape(value))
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
	fmt.Fprintf(&d.current.content, "0.88 g %.2f %.2f %.2f 5 re f\n",
		contentLeft+contentWidth-width, d.y-1, width)
	fmt.Fprintf(&d.current.content, "%.3f g %.2f %.2f %.2f 5 re f\n",
		gray, contentLeft+contentWidth-width, d.y-1, width*ratio)
	d.y -= 10
}

// table draws rows of cells with fixed proportional widths.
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

	columnX := make([]float64, len(widths))
	columnW := make([]float64, len(widths))
	cursor := contentLeft
	for index, width := range widths {
		columnX[index] = cursor
		columnW[index] = contentWidth * width / total
		cursor += columnW[index]
	}

	d.ensureSpace(20)
	for index, header := range headers {
		d.textAt(columnX[index], d.y, strings.ToUpper(header), 7.5, true, 0.45)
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
			wrapped[index] = wrap(cell, 8, columnW[index]-6)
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
				d.textAt(columnX[index], d.y, wrapped[index][line], 8, false, 0.2)
			}
			d.y -= 10.5
		}
		d.y -= 3
	}
}

// textAt draws text at an absolute position without moving the cursor.
func (d *pdf) textAt(x, y float64, value string, size float64, bold bool, gray float64) {
	value = sanitize(value)
	if value == "" {
		return
	}
	font := "/F1"
	if bold {
		font = "/F2"
	}
	fmt.Fprintf(&d.current.content, "BT %s %.2f Tf %.3f g %.2f %.2f Td (%s) Tj ET\n",
		font, size, gray, x, y, escape(value))
}

// build serialises the document.
//
// Objects are numbered before anything is written, so cross-references are
// correct by construction rather than patched afterwards: the page tree has to
// point at page objects, and each page has to point at its own content stream.
// Getting that order wrong produces a file that looks like a PDF and opens in
// nothing.
func (d *pdf) build() []byte {
	const (
		catalogNumber = 1
		pagesNumber   = 2
		fontRegular   = 3
		fontBold      = 4
		firstPage     = 5
	)

	// Body of every object except the info dictionary, indexed by number-1.
	bodies := make([]string, firstPage-1+len(d.pages)*2)

	bodies[catalogNumber-1] = fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pagesNumber)
	bodies[fontRegular-1] = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"
	bodies[fontBold-1] = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>"

	kids := make([]string, 0, len(d.pages))
	for index, p := range d.pages {
		pageNumber := firstPage + index*2
		contentNumber := pageNumber + 1

		content := p.content.String()
		bodies[contentNumber-1] = fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream",
			len(content), content)
		bodies[pageNumber-1] = fmt.Sprintf(
			"<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.0f %.0f] "+
				"/Resources << /Font << /F1 %d 0 R /F2 %d 0 R >> >> /Contents %d 0 R >>",
			pagesNumber, d.width, d.height, fontRegular, fontBold, contentNumber)

		kids = append(kids, fmt.Sprintf("%d 0 R", pageNumber))
	}

	bodies[pagesNumber-1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>",
		strings.Join(kids, " "), len(d.pages))

	infoNumber := firstPage + len(d.pages)*2
	info := fmt.Sprintf(
		"<< /Title (%s) /Author (%s) /Subject (%s) /Producer (DroidScope) /CreationDate (D:%s) >>",
		escape(sanitize(d.title)), escape(sanitize(d.author)),
		escape(sanitize(d.subject)), time.Now().Format("20060102150405"))

	var out strings.Builder
	out.Grow(4096)

	out.WriteString("%PDF-1.4\n")
	// A binary comment marks the file as containing binary data, which stops
	// tools from treating it as text and mangling line endings.
	out.WriteString("%\xE2\xE3\xCF\xD3\n")

	// Offsets are 1-based by object number; entry 0 is the free-list head.
	offsets := make([]int, 0, len(bodies)+1)

	for index, body := range bodies {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", index+1, body)
	}

	offsets = append(offsets, out.Len())
	fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", infoNumber, info)

	total := infoNumber + 1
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

// sortStrings is a tiny helper used by the report sections.
func sortStrings(values []string) []string {
	sorted := append([]string(nil), values...)
	sort.Strings(sorted)
	return sorted
}

// trim shortens text for a table cell.
func trim(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	if limit <= 3 {
		return value[:limit]
	}
	return value[:limit-3] + "..."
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
