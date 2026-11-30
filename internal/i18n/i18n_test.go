package i18n

import (
	"strings"
	"testing"
)

// Every English message must have a Persian one. A missing translation would
// silently fall back to English in the middle of a Persian page, which is the
// exact defect this package exists to remove.
func TestEveryMessageHasPersian(t *testing.T) {
	var missing []string
	for key := range english {
		if _, ok := persian[key]; !ok {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("%d message(s) have no Persian translation: %v", len(missing), missing)
	}
}

// A Persian translation must interpolate the same values as the English source.
// A placeholder that exists in one language but not the other produces a
// sentence with a missing number, or a literal {name} on screen.
func TestPlaceholdersMatch(t *testing.T) {
	for key, englishText := range english {
		persianText, ok := persian[key]
		if !ok {
			continue
		}
		englishNames := placeholders(englishText)
		persianNames := placeholders(persianText)
		if len(englishNames) != len(persianNames) {
			t.Errorf("%s: English has %v, Persian has %v", key, englishNames, persianNames)
			continue
		}
		// Word order differs between the languages, so only the set of values
		// has to match: every number the English sentence shows must appear in
		// the Persian one too.
		sortStrings(englishNames)
		sortStrings(persianNames)
		for index := range englishNames {
			if englishNames[index] != persianNames[index] {
				t.Errorf("%s: placeholder %q is missing from Persian %q", key, englishNames[index], persianText)
			}
		}
	}
}

// Persian sentences must not contain Eastern Arabic digits; the interface shows
// Latin digits in both languages.
func TestPersianUsesLatinDigits(t *testing.T) {
	for key, text := range persian {
		for _, character := range text {
			if character >= '\u06F0' && character <= '\u06F9' || character >= '\u0660' && character <= '\u0669' {
				t.Errorf("%s: Persian text contains a non-Latin digit: %q", key, text)
				break
			}
		}
	}
}

// A key that exists only in the Persian catalog would be invisible to English
// and to the coverage test, so both catalogs must have the same key set.
func TestPersianHasNoOrphanKeys(t *testing.T) {
	var orphans []string
	for key := range persian {
		if _, ok := english[key]; !ok {
			orphans = append(orphans, key)
		}
	}
	if len(orphans) > 0 {
		t.Fatalf("%d Persian message(s) have no English source: %v", len(orphans), orphans)
	}
}

// Formatting every message with a value for each of its placeholders must leave
// no braces behind. A typo in a template would otherwise print "{pct" on screen.
func TestEveryMessageRendersCompletely(t *testing.T) {
	for key, text := range english {
		params := P{}
		for _, name := range placeholders(text) {
			params[name] = "1"
		}
		for _, lang := range []Lang{EN, FA} {
			rendered := T(lang, key, params)
			if rendered == "" {
				t.Errorf("%s (%s) rendered empty", key, lang)
			}
			if strings.ContainsAny(rendered, "{}") {
				t.Errorf("%s (%s) left a placeholder unresolved: %q", key, lang, rendered)
			}
		}
	}
}

func TestUnknownKeyFallsBackToItself(t *testing.T) {
	if got := T(FA, "no.such.key", nil); got != "no.such.key" {
		t.Fatalf("expected the key back, got %q", got)
	}
}

func TestMissingTranslationFallsBackToEnglish(t *testing.T) {
	english["test.only.english"] = "English only"
	defer delete(english, "test.only.english")

	if got := T(FA, "test.only.english", nil); got != "English only" {
		t.Fatalf("expected the English fallback, got %q", got)
	}
}

func TestInterpolation(t *testing.T) {
	english["test.interpolation"] = "Value {n} of {total}"
	defer delete(english, "test.interpolation")

	if got := T(EN, "test.interpolation", Args("n", 3, "total", 9)); got != "Value 3 of 9" {
		t.Fatalf("unexpected rendering: %q", got)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]Lang{
		"":        EN,
		"en":      EN,
		"fa":      FA,
		"fa-IR":   FA,
		"Persian": FA,
		"klingon": EN,
	}
	for input, want := range cases {
		if got := Normalize(input); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}

// placeholders returns the names between braces, in order.
func placeholders(text string) []string {
	var names []string
	for {
		start := strings.IndexByte(text, '{')
		if start < 0 {
			return names
		}
		end := strings.IndexByte(text[start:], '}')
		if end < 0 {
			return names
		}
		end += start
		names = append(names, text[start+1:end])
		text = text[end+1:]
	}
}
