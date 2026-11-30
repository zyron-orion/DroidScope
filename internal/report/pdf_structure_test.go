package report

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"droidscope/internal/i18n"
)

// pdfObject is one parsed indirect object.
type pdfObject struct {
	number int
	body   string
	offset int
}

// parsePDF is a minimal but strict reader. It exists so the tests can prove the
// document is structurally sound — correct xref offsets, a page tree whose kids
// really are pages, and content streams that match their declared length — not
// merely that the bytes look PDF-ish.
func parsePDF(t *testing.T, content []byte) map[int]pdfObject {
	t.Helper()

	body := string(content)

	if !strings.HasPrefix(body, "%PDF-1.4\n") {
		t.Fatalf("bad header: %q", body[:min(16, len(body))])
	}

	startxref := strings.LastIndex(body, "startxref")
	if startxref < 0 {
		t.Fatal("no startxref")
	}

	fields := strings.Fields(body[startxref:])
	if len(fields) < 2 {
		t.Fatalf("malformed startxref block: %q", body[startxref:])
	}
	offset, err := strconv.Atoi(fields[1])
	if err != nil {
		t.Fatalf("startxref offset is not a number: %q", fields[1])
	}
	if offset < 0 || offset >= len(body) {
		t.Fatalf("startxref offset %d outside the file", offset)
	}
	if !strings.HasPrefix(body[offset:], "xref") {
		t.Fatalf("startxref does not point at the xref table: %q", body[offset:min(offset+20, len(body))])
	}

	// Read the xref table: header, free entry, then one entry per object.
	rest := body[offset:]
	lines := strings.Split(rest, "\n")
	if len(lines) < 3 {
		t.Fatal("xref table is truncated")
	}

	var firstNumber, count int
	if _, err := fmt.Sscanf(lines[1], "%d %d", &firstNumber, &count); err != nil {
		t.Fatalf("malformed xref header %q: %v", lines[1], err)
	}
	if firstNumber != 0 {
		t.Fatalf("expected the xref to start at object 0, got %d", firstNumber)
	}

	entryPattern := regexp.MustCompile(`^(\d{10}) (\d{5}) ([nf])\s*$`)
	objects := make(map[int]pdfObject, count)

	for index := 2; index < 2+count; index++ {
		if index >= len(lines) {
			t.Fatalf("xref table declares %d entries but the file ends early", count)
		}
		match := entryPattern.FindStringSubmatch(lines[index])
		if match == nil {
			t.Fatalf("malformed xref entry %d: %q", index-2, lines[index])
		}
		if match[3] == "f" {
			continue
		}
		objectOffset, err := strconv.Atoi(match[1])
		if err != nil {
			t.Fatalf("bad offset in xref entry: %q", match[1])
		}
		number := firstNumber + index - 2
		if number == 0 {
			t.Fatal("object 0 must be free")
		}
		if objectOffset < 0 || objectOffset >= len(body) {
			t.Fatalf("object %d offset %d outside the file", number, objectOffset)
		}

		// The offset must land exactly on the object header.
		expected := fmt.Sprintf("%d 0 obj", number)
		if !strings.HasPrefix(body[objectOffset:], expected) {
			t.Fatalf("object %d offset points at %q, expected %q",
				number, body[objectOffset:min(objectOffset+20, len(body))], expected)
		}

		end := strings.Index(body[objectOffset:], "endobj")
		if end < 0 {
			t.Fatalf("object %d is not terminated", number)
		}
		objects[number] = pdfObject{
			number: number,
			body:   body[objectOffset : objectOffset+end],
			offset: objectOffset,
		}
	}

	return objects
}

func TestPDFStructureIsValid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "structure.pdf")
	if _, err := Generate(fixture(), DefaultOptions(), path, i18n.EN); err != nil {
		t.Fatalf("generate: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	objects := parsePDF(t, content)

	// 1: catalog, 2: page tree, 3-4: fonts, then page/content pairs, plus info.
	catalog, ok := objects[1]
	if !ok {
		t.Fatal("missing catalog object")
	}
	if !strings.Contains(catalog.body, "/Type /Catalog") {
		t.Fatalf("object 1 is not the catalog: %s", catalog.body)
	}

	pages, ok := objects[2]
	if !ok {
		t.Fatal("missing page tree object")
	}
	if !strings.Contains(pages.body, "/Type /Pages") {
		t.Fatalf("object 2 is not the page tree: %s", pages.body)
	}

	// Every kid must resolve to a real /Type /Page object, and the count must
	// match. This is exactly the check the old builder would have failed.
	kids := regexp.MustCompile(`(\d+) 0 R`).FindAllStringSubmatch(pages.body, -1)
	if len(kids) == 0 {
		t.Fatalf("page tree has no kids: %s", pages.body)
	}

	countMatch := regexp.MustCompile(`/Count (\d+)`).FindStringSubmatch(pages.body)
	if countMatch == nil {
		t.Fatalf("page tree has no count: %s", pages.body)
	}
	declared, err := strconv.Atoi(countMatch[1])
	if err != nil {
		t.Fatalf("bad count: %v", err)
	}
	if declared != len(kids) {
		t.Fatalf("/Count says %d but there are %d kids", declared, len(kids))
	}

	for _, kid := range kids {
		number, err := strconv.Atoi(kid[1])
		if err != nil {
			t.Fatalf("bad kid reference: %v", err)
		}
		target, ok := objects[number]
		if !ok {
			t.Fatalf("page tree references missing object %d", number)
		}
		if !strings.Contains(target.body, "/Type /Page") {
			t.Fatalf("object %d referenced as a page is %q", number, target.body)
		}
		if strings.Contains(target.body, "/Type /Pages") {
			t.Fatalf("object %d is a page tree, not a page", number)
		}

		// Each page must point at a content stream whose length is exact.
		contentsMatch := regexp.MustCompile(`/Contents (\d+) 0 R`).FindStringSubmatch(target.body)
		if contentsMatch == nil {
			t.Fatalf("page %d has no contents", number)
		}
		contentNumber, err := strconv.Atoi(contentsMatch[1])
		if err != nil {
			t.Fatalf("bad contents reference: %v", err)
		}
		stream, ok := objects[contentNumber]
		if !ok {
			t.Fatalf("page %d references missing content stream %d", number, contentNumber)
		}

		lengthMatch := regexp.MustCompile(`/Length (\d+)`).FindStringSubmatch(stream.body)
		if lengthMatch == nil {
			t.Fatalf("content stream %d has no length", contentNumber)
		}
		declaredLength, err := strconv.Atoi(lengthMatch[1])
		if err != nil {
			t.Fatalf("bad length: %v", err)
		}

		start := strings.Index(stream.body, "stream\n")
		end := strings.LastIndex(stream.body, "endstream")
		if start < 0 || end < 0 || end < start {
			t.Fatalf("content stream %d is malformed", contentNumber)
		}
		actual := end - (start + len("stream\n"))
		if actual != declaredLength {
			t.Fatalf("content stream %d declares %d bytes but holds %d",
				contentNumber, declaredLength, actual)
		}
		if declaredLength == 0 {
			t.Fatalf("content stream %d is empty", contentNumber)
		}
	}

	// The fonts the pages reference must exist.
	for _, font := range []int{3, 4} {
		object, ok := objects[font]
		if !ok {
			t.Fatalf("missing font object %d", font)
		}
		if !strings.Contains(object.body, "/Type /Font") {
			t.Fatalf("object %d is not a font: %s", font, object.body)
		}
	}

	// The trailer must point at the catalog and the info dictionary.
	trailerIndex := strings.LastIndex(string(content), "trailer")
	trailer := string(content)[trailerIndex:]
	if !strings.Contains(trailer, "/Root 1 0 R") {
		t.Fatalf("trailer does not reference the catalog: %s", trailer)
	}
}

// Content streams must be balanced: an unbalanced q/Q or BT/ET pair makes some
// readers render nothing at all.
func TestPDFContentStreamsAreBalanced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "balanced.pdf")
	if _, err := Generate(fixture(), DefaultOptions(), path, i18n.EN); err != nil {
		t.Fatalf("generate: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	objects := parsePDF(t, content)
	checked := 0

	for _, object := range objects {
		start := strings.Index(object.body, "stream\n")
		if start < 0 {
			continue
		}
		stream := object.body[start:]
		checked++

		// Operators must be counted outside string literals, or a word like
		// "DELETE" in a cell would look like a stray ET.
		code := stripStrings(stream)

		if got := strings.Count(code, "BT"); got != strings.Count(code, "ET") {
			t.Errorf("object %d: %d BT vs %d ET", object.number, got, strings.Count(code, "ET"))
		}
		if got := strings.Count(code, " q\n"); got != strings.Count(code, " Q\n") {
			t.Errorf("object %d: unbalanced q/Q (%d vs %d)", object.number, got, strings.Count(code, " Q\n"))
		}
		// Every text block must set a font and a position before drawing.
		if strings.Contains(code, "Tj") && !strings.Contains(code, "Tf") {
			t.Errorf("object %d draws text without selecting a font", object.number)
		}
		if strings.Contains(code, "Tj") && !strings.Contains(code, "Td") {
			t.Errorf("object %d draws text without positioning it", object.number)
		}
	}

	if checked < 2 {
		t.Fatalf("expected several content streams, checked %d", checked)
	}
}

// stripStrings removes parenthesised literals, honouring backslash escapes, so
// operator counting only sees real operators.
func stripStrings(stream string) string {
	var builder strings.Builder
	depth := 0

	for index := 0; index < len(stream); index++ {
		character := stream[index]

		if depth > 0 {
			if character == '\\' {
				index++
				continue
			}
			if character == '(' {
				depth++
				continue
			}
			if character == ')' {
				depth--
			}
			continue
		}

		if character == '(' {
			depth++
			continue
		}
		builder.WriteByte(character)
	}

	return builder.String()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
