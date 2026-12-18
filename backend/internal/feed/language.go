package feed

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Script is the writing system a caption is mostly written in. Captions do
// not carry a language tag, and Amharic and Tigrinya share the Ge'ez
// (Ethiopic) script, so the feed matches by script (ADR 0056).
type Script string

const (
	ScriptUnknown  Script = ""
	ScriptEthiopic Script = "ethiopic"
	ScriptLatin    Script = "latin"
	ScriptOther    Script = "other"
)

// languageScripts maps the languages a viewer can pick to their script.
var languageScripts = map[string]Script{
	"am": ScriptEthiopic, // Amharic
	"ti": ScriptEthiopic, // Tigrinya
	"en": ScriptLatin,    // English
	"om": ScriptLatin,    // Afaan Oromo (Qubee)
	"so": ScriptLatin,    // Somali
}

// DefaultLanguages are what a viewer gets before choosing, by country.
func DefaultLanguages(country string) []string {
	if strings.EqualFold(country, "ET") {
		return []string{"am", "en", "om"}
	}
	return []string{"en"}
}

// isEthiopic reports whether r is in one of the Unicode Ethiopic blocks.
func isEthiopic(r rune) bool {
	return unicode.Is(unicode.Ethiopic, r)
}

// CaptionScript returns the script most of caption's letters are in.
// Hashtags and mentions count; letters in other scripts make it "other".
// Fewer than three letters is unknown.
func CaptionScript(caption string) Script {
	var eth, lat, other int
	for _, r := range caption {
		switch {
		case isEthiopic(r):
			eth++
		case unicode.In(r, unicode.Latin) && unicode.IsLetter(r):
			lat++
		case unicode.IsLetter(r):
			other++
		}
	}
	total := eth + lat + other
	switch {
	case total < 3:
		return ScriptUnknown
	case eth*2 >= total:
		return ScriptEthiopic
	case lat*2 > total:
		return ScriptLatin
	default:
		return ScriptOther
	}
}

// scriptsFor returns the scripts of langs.
func scriptsFor(langs []string) []Script {
	var out []Script
	for _, l := range langs {
		if s, ok := languageScripts[l]; ok && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// UserPrefs reads the caller's feed preferences from the users module (the
// settings in force, parent controls included).
func UserPrefs(u interface {
	Settings(ctx context.Context) (users.Account, error)
}) func(ctx context.Context) (Prefs, error) {
	return func(ctx context.Context) (Prefs, error) {
		a, err := u.Settings(ctx)
		if err != nil {
			if httpx.IsStatus(err, 404) {
				return Prefs{}, nil // no profile yet
			}
			return Prefs{}, err
		}
		c := a.Effective.Content
		return Prefs{Languages: c.Languages, Interests: a.Effective.Interests, Topics: c.Topics}, nil
	}
}
