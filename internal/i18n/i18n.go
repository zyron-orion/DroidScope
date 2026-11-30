// Package i18n renders the sentences the analysis engines generate.
//
// The interface already has its own translation layer for labels, buttons and
// headings. This package covers the other half: the prose the Go engines write
// from measured values — finding titles, evidence lines, advice, health notes
// and profile descriptions. Those cannot be translated in the browser because
// the numbers are interpolated inside Go, so each sentence is looked up here by
// a stable key with the same values that went into the English text.
//
// Translations are keyed by the English message id. A language that has no
// entry falls back to the English sentence rather than to the id, so a missing
// translation degrades to English instead of leaking an internal key into the
// interface.
package i18n

import (
	"strconv"
	"strings"
)

// Lang is the interface language the caller asked for.
type Lang string

const (
	EN Lang = "en"
	FA Lang = "fa"
)

// Normalize turns whatever the frontend sent into a supported language. Anything
// unrecognised is English.
func Normalize(value string) Lang {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "fa", "fa-ir", "fa_ir", "farsi", "persian":
		return FA
	default:
		return EN
	}
}

// P is the interpolation values for one message.
type P map[string]string

// T renders one message. Missing keys and missing languages fall back to the
// English text, and an unknown key returns the key itself so a mistake is
// visible in development instead of producing an empty string.
func T(lang Lang, key string, params P) string {
	template, ok := catalog[lang][key]
	if !ok {
		template, ok = catalog[EN][key]
		if !ok {
			return key
		}
	}
	if len(params) == 0 {
		return template
	}
	var builder strings.Builder
	builder.Grow(len(template) + 32)
	for {
		start := strings.IndexByte(template, '{')
		if start < 0 {
			builder.WriteString(template)
			return builder.String()
		}
		end := strings.IndexByte(template[start:], '}')
		if end < 0 {
			builder.WriteString(template)
			return builder.String()
		}
		end += start
		builder.WriteString(template[:start])
		name := template[start+1 : end]
		if value, found := params[name]; found {
			builder.WriteString(value)
		} else {
			builder.WriteString(template[start : end+1])
		}
		template = template[end+1:]
	}
}

// Num formats an integer with Latin digits, as every number in the interface
// must be, including inside Persian sentences.
func Num(value int) string { return strconv.Itoa(value) }

// Int64 formats a 64-bit integer with Latin digits.
func Int64(value int64) string { return strconv.FormatInt(value, 10) }

// Fixed formats a float with Latin digits and the given number of decimals.
func Fixed(value float64, digits int) string {
	return strconv.FormatFloat(value, 'f', digits, 64)
}

// Args assembles interpolation values from alternating names and values.
// It exists so call sites read as a single expression:
//
//	i18n.T(lang, "detective.cpu.title", i18n.Args("pct", average))
func Args(pairs ...any) P {
	params := make(P, len(pairs)/2)
	for index := 0; index+1 < len(pairs); index += 2 {
		name, ok := pairs[index].(string)
		if !ok {
			continue
		}
		switch value := pairs[index+1].(type) {
		case string:
			params[name] = value
		case int:
			params[name] = Num(value)
		case int64:
			params[name] = Int64(value)
		case float64:
			params[name] = Fixed(value, 1)
		default:
			params[name] = ""
		}
	}
	return params
}

var (
	english = map[string]string{}
	persian = map[string]string{}
)

// catalog addresses every message by the English message id.
var catalog = map[Lang]map[string]string{
	EN: english,
	FA: persian,
}

// define adds one English sentence and, when present, its translation.
func define(englishText, persianText string, key string) {
	english[key] = englishText
	if persianText != "" {
		persian[key] = persianText
	}
}

// Keys returns every known message id, sorted, so tests and tooling can audit
// the catalog.
func Keys() []string {
	keys := make([]string, 0, len(english))
	for key := range english {
		keys = append(keys, key)
	}
	sortStrings(keys)
	return keys
}

// Has reports whether a language has a translation for a key.
func Has(lang Lang, key string) bool {
	_, ok := catalog[lang][key]
	return ok
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
