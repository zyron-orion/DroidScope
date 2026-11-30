package report

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"droidscope/internal/i18n"
)

// persianSample is the sentence the Persian layout has to survive: right-to-left
// prose with Latin numbers and units embedded in it.
const persianSample = "حافظه 85% پر شده است و 5.0 GB از 5.8 GB در استفاده است."

// persianDocument builds a small report that exercises every right-to-left
// layout path: a heading, a paragraph, key/value rows and a table.
func persianDocument() *pdf {
	doc := newPDF("گزارش تشخیصی", "DroidScope", "گزارش محلی", i18n.FA)
	doc.heading("وضعیت حافظه")
	doc.paragraph(persianSample, 8.5, 0.35)
	doc.kv("کل حافظه", "5.8 GB")
	doc.kv("در استفاده", "5.0 GB (85%)")
	doc.table([]string{"زیرسیستم", "اندازه", "فشار"},
		[][]string{
			{"حافظه", "85%", "بالا"},
			{"پردازنده", "23%", "پایین"},
		},
		[]float64{40, 30, 30})
	return doc
}

// The embedded faces are parsed once at package start-up; a corrupt embed would
// silently downgrade every Persian report to the standard fonts, so it fails
// here instead.
func TestEmbeddedFontsParse(t *testing.T) {
	if fontsErr != nil {
		t.Fatalf("embedded fonts: %v", fontsErr)
	}

	for _, bold := range []bool{false, true} {
		parsed := embeddedFont(bold)
		if parsed == nil {
			t.Fatalf("bold=%v: no parsed face", bold)
		}
		if len(parsed.ttf) < 10000 {
			t.Errorf("bold=%v: font file is only %d bytes", bold, len(parsed.ttf))
		}
		if parsed.ascent <= 0 || parsed.descent >= 0 {
			t.Errorf("bold=%v: implausible vertical metrics: ascent %.0f descent %.0f",
				bold, parsed.ascent, parsed.descent)
		}
		if parsed.capHeight <= 0 {
			t.Errorf("bold=%v: cap height %.0f", bold, parsed.capHeight)
		}
		if parsed.bounds[2] <= parsed.bounds[0] || parsed.bounds[3] <= parsed.bounds[1] {
			t.Errorf("bold=%v: implausible FontBBox %v", bold, parsed.bounds)
		}
	}

	// A Persian letter must map to a real glyph, or nothing below can render.
	glyph, ok := embeddedFont(false).face.NominalGlyph('ح')
	if !ok || glyph == 0 {
		t.Fatalf("the embedded font has no glyph for ح (got %d, ok=%v)", glyph, ok)
	}
}

// Shaping has to join the letters: separate isolated forms for each rune would
// read like nonsense to a Persian speaker.
func TestPersianShapingProducesGlyphs(t *testing.T) {
	line := shapeLine(persianSample, embeddedFont(false).face)
	if len(line) < 20 {
		t.Fatalf("expected a shaped line, got %d glyph(s)", len(line))
	}

	advance := 0
	var extracted strings.Builder
	for _, glyph := range line {
		if glyph.CID == 0 {
			t.Errorf("glyph for %q resolved to .notdef", glyph.Text)
		}
		if glyph.Text == "" {
			t.Errorf("glyph %d has no source text for the ToUnicode map", glyph.CID)
		}
		advance += glyph.Advance
		extracted.WriteString(glyph.Text)
	}
	if advance <= 0 {
		t.Fatal("shaped line has no width")
	}

	// The glyphs come out in visual order: the Persian words read back to front
	// while the runs that are left-to-right keep their characters in order.
	if !strings.Contains(extracted.String(), reverseRunes("حافظه")) {
		t.Errorf("Persian word is not in visual order in %q", extracted.String())
	}
	for _, want := range []string{"85", "5.0", "5.8", "GB"} {
		if !strings.Contains(extracted.String(), want) {
			t.Errorf("shaping dropped %q; glyph text was %q", want, extracted.String())
		}
	}
}

// A line of Latin text and numbers is laid out left to right even inside a
// Persian report, so a value like "5.0 GB" keeps its natural order.
func TestLatinOnlyLineStaysInOrder(t *testing.T) {
	line := shapeLine("5.0 GB (85%)", embeddedFont(false).face)

	var extracted strings.Builder
	for _, glyph := range line {
		extracted.WriteString(glyph.Text)
	}
	if got, want := extracted.String(), "5.0 GB (85%)"; got != want {
		t.Fatalf("Latin line came out as %q, want %q", got, want)
	}
}

// Every wrapped line must fit the column when measured with the same advances
// the PDF declares, and no word may be lost or reordered.
func TestPersianWrapFitsTheColumn(t *testing.T) {
	doc := newPDF("", "", "", i18n.FA)
	const (
		size = 8.5
		// A column narrow enough to force a break in the sample sentence.
		column = 180.0
	)

	lines := doc.wrapRTL(persianSample, size, column)
	if len(lines) < 2 {
		t.Fatalf("expected the sample to wrap, got %d line(s): %q", len(lines), lines)
	}
	if joined := strings.Join(lines, " "); joined != persianSample {
		t.Fatalf("wrapping changed the text:\n got %q\nwant %q", joined, persianSample)
	}

	for _, line := range lines {
		width := 0
		for _, glyph := range shapeLine(line, doc.face(false)) {
			width += glyph.Advance
		}
		if points := float64(width) * size / shapeEm; points > column {
			t.Errorf("line %q is %.1f pt wide, the column is %.1f pt", line, points, column)
		}
	}
}

// A Persian report must be a structurally valid PDF whose text can be extracted
// back to Unicode, with the Latin numbers intact.
func TestPersianPDFIsValidAndExtractable(t *testing.T) {
	content := persianDocument().build()

	path := filepath.Join(t.TempDir(), "persian.pdf")
	if custom := os.Getenv("DROIDSCOPE_FA_SAMPLE"); custom != "" {
		path = custom
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write sample: %v", err)
	}

	objects := parsePDF(t, content)

	// The page tree, its kids and the content stream lengths are checked by
	// parsePDF; here we care about the font machinery on top of that.
	cmaps, fontObjects := type0Fonts(t, objects)
	if len(fontObjects) != 2 {
		t.Fatalf("expected a Type0 font per weight, found %d", len(fontObjects))
	}

	for number, object := range fontObjects {
		for _, want := range []string{
			"/Subtype /Type0", "/Encoding /Identity-H", "/DescendantFonts [", "/ToUnicode ",
		} {
			if !strings.Contains(object, want) {
				t.Errorf("Type0 font %d is missing %q: %s", number, want, object)
			}
		}
	}

	// The descendant CIDFont has to declare Identity mapping and a width array.
	for _, object := range objects {
		if !strings.Contains(object.body, "/CIDFontType2") {
			continue
		}
		for _, want := range []string{
			"/CIDToGIDMap /Identity", "/DW 1000", "/W [",
			"/CIDSystemInfo << /Registry (Adobe) /Ordering (Identity)",
		} {
			if !strings.Contains(object.body, want) {
				t.Errorf("CIDFont %d is missing %q", object.number, want)
			}
		}
		if regexp.MustCompile(`/W \[ \d+ \[`).FindString(object.body) == "" {
			t.Errorf("CIDFont %d has an empty /W array", object.number)
		}
	}

	// The font programs must be the embedded files, byte for byte, and their
	// /Length1 must count exactly those bytes.
	if !strings.Contains(string(content), string(vazirmatnRegular[:64])) {
		t.Error("the regular font program is not embedded in the document")
	}
	programs := 0
	for _, object := range objects {
		lengthMatch := regexp.MustCompile(`/Length1 (\d+)`).FindStringSubmatch(object.body)
		if lengthMatch == nil {
			continue
		}
		programs++

		declared, err := strconv.Atoi(lengthMatch[1])
		if err != nil {
			t.Fatalf("bad /Length1: %v", err)
		}
		start := strings.Index(object.body, "stream\n")
		end := strings.LastIndex(object.body, "\nendstream")
		if start < 0 || end < 0 {
			t.Fatalf("font program %d is malformed", object.number)
		}
		payload := object.body[start+len("stream\n") : end]
		if len(payload) != declared {
			t.Errorf("font program %d declares %d bytes but holds %d", object.number, declared, len(payload))
		}
		if payload != string(vazirmatnRegular) && payload != string(vazirmatnBold) {
			t.Errorf("font program %d is not one of the embedded files", object.number)
		}
	}
	if programs != 2 {
		t.Errorf("expected a font program per weight, found %d", programs)
	}

	// The descriptors must point at those programs.
	for _, object := range objects {
		reference := regexp.MustCompile(`/FontFile2 (\d+) 0 R`).FindStringSubmatch(object.body)
		if reference == nil {
			continue
		}
		number, err := strconv.Atoi(reference[1])
		if err != nil {
			t.Fatalf("bad FontFile2 reference: %v", err)
		}
		if _, ok := objects[number]; !ok {
			t.Errorf("descriptor points at missing font program %d", number)
		}
	}

	// Decode the text the way a reader copies it out: every glyph through the
	// ToUnicode map of the font the content stream selected.
	extracted := extractText(t, objects, cmaps)
	if extracted == "" {
		t.Fatal("no text could be extracted from the content streams")
	}
	t.Logf("extracted text:\n%s", extracted)

	// The heading is pure Persian, so its visual order is the reverse of the
	// logical order.
	lines := strings.Split(extracted, "\n")
	if got, want := reverseRunes(lines[0]), "وضعیت حافظه"; got != want {
		t.Errorf("heading extracted as %q, want %q", got, want)
	}

	// Numbers and units sit in left-to-right runs and must survive untouched.
	// The percent sign is a European terminator with no left-to-right run of its
	// own in this line, so the bidi algorithm leaves it on the other side of the
	// digits; the digits themselves stay intact.
	for _, want := range []string{"85", "5.0", "5.8", "GB"} {
		if !strings.Contains(extracted, want) {
			t.Errorf("extracted text is missing %q:\n%s", want, extracted)
		}
	}

	// A value line that is entirely Latin is laid out left to right, so it comes
	// back in its natural order.
	if !strings.Contains(extracted, "5.0 GB (85%)") {
		t.Errorf("Latin value lost its order:\n%s", extracted)
	}

	// Every Persian letter of the sample sentence has to come back.
	for _, r := range uniqueRunes(persianSample) {
		if !strings.ContainsRune(extracted, r) {
			t.Errorf("extracted text is missing %q", r)
		}
	}
}

// The English document must keep using the standard fonts and must not carry the
// embedded font data.
func TestEnglishReportUsesStandardFonts(t *testing.T) {
	doc := newPDF("DroidScope", "DroidScope", "report", i18n.EN)
	if doc.rtl {
		t.Fatal("an English document must not take the right-to-left path")
	}
	doc.heading("System health")
	doc.paragraph("English text stays on the Helvetica path.", 8.5, 0.35)
	doc.kv("Hostname", "DESKTOP-TEST")
	doc.table([]string{"Process", "PID"}, [][]string{{"chrome.exe", "100"}}, []float64{50, 50})

	content := string(doc.build())
	for _, unwanted := range []string{"/Type0", "/FontFile2", "/Subtype /CIDFontType2", "/ToUnicode"} {
		if strings.Contains(content, unwanted) {
			t.Errorf("an English report contains %q", unwanted)
		}
	}
	if !strings.Contains(content, "(DESKTOP-TEST) Tj") {
		t.Error("English key/value text is not drawn as a literal string")
	}
}

// isPageObject distinguishes a page from the page tree, whose dictionary also
// starts with "/Type /Page".
func isPageObject(body string) bool {
	return regexp.MustCompile(`/Type /Page\s`).MatchString(body) &&
		!strings.Contains(body, "/Type /Pages")
}

// type0Fonts returns the ToUnicode maps of the fonts the pages select, keyed by
// the resource name a content stream uses, plus the Type0 dictionaries.
func type0Fonts(t *testing.T, objects map[int]pdfObject) (map[string]map[uint16]string, map[int]string) {
	t.Helper()

	// Page resources name the fonts; the same names are used by every page.
	resources := regexp.MustCompile(`/Font << ([^>]*)>>`)
	reference := regexp.MustCompile(`/(\w+) (\d+) 0 R`)

	names := map[string]int{}
	for _, object := range objects {
		if !isPageObject(object.body) {
			continue
		}
		match := resources.FindStringSubmatch(object.body)
		if match == nil {
			continue
		}
		for _, font := range reference.FindAllStringSubmatch(match[1], -1) {
			number, err := strconv.Atoi(font[2])
			if err != nil {
				t.Fatalf("bad font reference: %v", err)
			}
			names["/"+font[1]] = number
		}
		break
	}

	toUnicode := regexp.MustCompile(`/ToUnicode (\d+) 0 R`)
	cmaps := make(map[string]map[uint16]string, len(names))
	fonts := make(map[int]string, len(names))

	for name, number := range names {
		object, ok := objects[number]
		if !ok {
			t.Fatalf("page references missing font object %d", number)
		}
		fonts[number] = object.body

		match := toUnicode.FindStringSubmatch(object.body)
		if match == nil {
			continue // a standard Type1 font has no ToUnicode map
		}
		streamNumber, err := strconv.Atoi(match[1])
		if err != nil {
			t.Fatalf("bad ToUnicode reference: %v", err)
		}
		stream, ok := objects[streamNumber]
		if !ok {
			t.Fatalf("font %d references missing ToUnicode stream %d", number, streamNumber)
		}
		cmaps[name] = parseToUnicode(stream.body)
	}

	return cmaps, fonts
}

// parseToUnicode reads the bfchar entries of a ToUnicode CMap.
func parseToUnicode(body string) map[uint16]string {
	entries := map[uint16]string{}

	blocks := regexp.MustCompile(`beginbfchar([\s\S]*?)endbfchar`)
	pairs := regexp.MustCompile(`<([0-9A-Fa-f]{4})> <([0-9A-Fa-f]*)>`)

	for _, block := range blocks.FindAllStringSubmatch(body, -1) {
		for _, pair := range pairs.FindAllStringSubmatch(block[1], -1) {
			cid, err := strconv.ParseUint(pair[1], 16, 16)
			if err != nil {
				continue
			}
			entries[uint16(cid)] = decodeUTF16Hex(pair[2])
		}
	}
	return entries
}

// decodeUTF16Hex turns the big-endian hex string of a bfchar destination back
// into text.
func decodeUTF16Hex(hex string) string {
	units := make([]uint16, 0, len(hex)/4)
	for index := 0; index+4 <= len(hex); index += 4 {
		value, err := strconv.ParseUint(hex[index:index+4], 16, 16)
		if err != nil {
			return ""
		}
		units = append(units, uint16(value))
	}
	return string(utf16.Decode(units))
}

// extractText replays every text block of the page content streams through the
// ToUnicode map of the font that block selected. Lines are joined with newlines
// in drawing order, which for Persian is visual order.
func extractText(t *testing.T, objects map[int]pdfObject, cmaps map[string]map[uint16]string) string {
	t.Helper()

	contents := regexp.MustCompile(`/Contents (\d+) 0 R`)
	show := regexp.MustCompile(`/(\w+) [\d.]+ Tf|<([0-9A-Fa-f]+)> Tj`)

	var out strings.Builder
	for _, object := range objects {
		if !isPageObject(object.body) {
			continue
		}
		match := contents.FindStringSubmatch(object.body)
		if match == nil {
			t.Fatalf("page %d has no content stream", object.number)
		}
		number, err := strconv.Atoi(match[1])
		if err != nil {
			t.Fatalf("bad contents reference: %v", err)
		}
		stream := objects[number].body

		var current map[uint16]string
		for _, token := range show.FindAllStringSubmatch(stream, -1) {
			if token[1] != "" {
				current = cmaps["/"+token[1]]
				continue
			}

			cids := token[2]
			for index := 0; index+4 <= len(cids); index += 4 {
				cid, err := strconv.ParseUint(cids[index:index+4], 16, 16)
				if err != nil {
					t.Fatalf("bad glyph id in content stream: %q", cids)
				}
				if text, ok := current[uint16(cid)]; ok {
					out.WriteString(text)
				}
			}
			out.WriteString("\n")
		}
	}

	return strings.TrimRight(out.String(), "\n")
}

// reverseRunes returns the text in the opposite order, which turns the visual
// order of a right-to-left line back into logical order.
func reverseRunes(value string) string {
	runes := []rune(value)
	for left, right := 0, len(runes)-1; left < right; left, right = left+1, right-1 {
		runes[left], runes[right] = runes[right], runes[left]
	}
	return string(runes)
}

// uniqueRunes returns every distinct rune of the text except spaces.
func uniqueRunes(value string) []rune {
	seen := map[rune]bool{}
	var out []rune
	for _, r := range value {
		if r == ' ' || seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}
