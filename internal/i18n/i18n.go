// Package i18n keeps interface language separate from rule and source languages.
package i18n

import (
	"context"
	"embed"
	"io/fs"
	"strings"

	gi "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

//go:embed locales/*.yaml
var resources embed.FS

var (
	bundle  = loadBundle()
	matcher = language.NewMatcher(bundle.LanguageTags())
	english = gi.NewLocalizer(bundle, "en")
)

func loadBundle() *gi.Bundle {
	b := gi.NewBundle(language.English)
	b.RegisterUnmarshalFunc("yaml", yaml.Unmarshal)
	files, err := fs.Glob(resources, "locales/*.yaml")
	if err != nil {
		panic(err)
	}
	for _, name := range files {
		raw, err := resources.ReadFile(name)
		if err != nil {
			panic(err)
		}
		b.MustParseMessageFileBytes(raw, name)
	}
	return b
}

// Locale is immutable. Its zero value selects English.
type Locale struct {
	tag       string
	localizer *gi.Localizer
}

type Data map[string]any

func Supported() []string {
	var tags []string
	for _, tag := range bundle.LanguageTags() {
		tags = append(tags, tag.String())
	}
	return tags
}

// Match returns the actual resource tag, not the user's regional variant.
func Match(requested string) (Locale, bool) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return Locale{}, true
	}
	// language.Parse also accepts POSIX separators; the CLI uses BCP 47.
	if strings.Contains(requested, "_") {
		return Locale{}, false
	}
	tag, err := language.Parse(requested)
	if err != nil {
		return Locale{}, false
	}
	_, index, confidence := matcher.Match(tag)
	if confidence == language.No {
		return Locale{}, false
	}
	name := bundle.LanguageTags()[index].String()
	return Locale{tag: name, localizer: gi.NewLocalizer(bundle, name)}, true
}

func (l Locale) Tag() string {
	if l.tag == "" {
		return "en"
	}
	return l.tag
}

func (l Locale) T(id string, data ...Data) string {
	loc := l.localizer
	if loc == nil {
		loc = english
	}
	cfg := gi.LocalizeConfig{MessageID: id}
	if len(data) > 0 {
		cfg.TemplateData = data[0]
		cfg.PluralCount = data[0]["Count"]
	}
	// go-i18n can return a usable English fallback alongside a missing-key error.
	text, err := loc.Localize(&cfg)
	if err != nil && text == "" {
		return id
	}
	return text
}

type localeKey struct{}

func With(ctx context.Context, l Locale) context.Context {
	return context.WithValue(ctx, localeKey{}, l)
}

func From(ctx context.Context) Locale {
	l, _ := ctx.Value(localeKey{}).(Locale)
	return l
}
