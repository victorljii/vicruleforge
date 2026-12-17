package i18n

import (
	"io/fs"
	"maps"
	"path"
	"regexp"
	"strings"
	"testing"
	"text/template"

	gi "github.com/nicksnyder/go-i18n/v2/i18n"
	"gopkg.in/yaml.v3"
)

var (
	action = regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	field  = regexp.MustCompile(`\.[A-Za-z_][A-Za-z0-9_]*`)
)

// Compare the union across forms: a singular form can spell out "one",
// and languages need not have the same plural forms.
func messageFields(t *testing.T, name string, msg *gi.Message) map[string]bool {
	t.Helper()
	fields := map[string]bool{}
	if msg.Other == "" {
		t.Errorf("%s: missing default text", name)
	}
	for _, form := range []string{msg.Zero, msg.One, msg.Two, msg.Few, msg.Many, msg.Other} {
		if _, err := template.New(name).Parse(form); err != nil {
			t.Error(err)
		}
		for _, expr := range action.FindAllString(form, -1) {
			for _, key := range field.FindAllString(expr, -1) {
				fields[key] = true
			}
		}
	}
	return fields
}

func TestCatalogs(t *testing.T) {
	type catalog map[string]map[string]bool
	all := map[string]catalog{}
	files, err := fs.Glob(resources, "locales/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		raw, err := resources.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		mf, err := gi.ParseMessageFileBytes(raw, name, map[string]gi.UnmarshalFunc{"yaml": yaml.Unmarshal})
		if err != nil {
			t.Fatal(err)
		}
		tag := mf.Tag.String()
		if tag+".yaml" != path.Base(name) {
			t.Errorf("%s: use canonical BCP 47 name %s.yaml", name, tag)
		}
		keys := catalog{}
		all[tag] = keys
		loc := gi.NewLocalizer(bundle, tag)
		for _, msg := range mf.Messages {
			if _, exists := keys[msg.ID]; exists {
				t.Errorf("%s: duplicate key %s", name, msg.ID)
			}
			keys[msg.ID] = messageFields(t, tag+"/"+msg.ID, msg)
			if keys[msg.ID][".Count"] {
				testPluralForms(t, loc, tag, msg.ID, keys[msg.ID])
			}
		}
	}
	if len(all["en"]) == 0 || len(all["zh-CN"]) == 0 {
		t.Fatal("missing built-in languages")
	}
	for tag, keys := range all {
		for id, want := range all["en"] {
			if got, ok := keys[id]; !ok || !maps.Equal(got, want) {
				t.Errorf("%s: missing %s or mismatched parameters: got %v, want %v", tag, id, got, want)
			}
		}
		for id := range keys {
			if _, ok := all["en"][id]; !ok {
				t.Errorf("%s: no English fallback for %s", tag, id)
			}
		}
	}
}

func testPluralForms(t *testing.T, loc *gi.Localizer, tag, id string, fields map[string]bool) {
	t.Helper()
	data := Data{}
	for field := range fields {
		data[strings.TrimPrefix(field, ".")] = "example"
	}
	// Exercise the forms used by the target language, including zero, few
	// and many for languages that distinguish them.
	for _, n := range []int{0, 1, 2, 3, 5, 11, 21, 100} {
		data["Count"] = n
		text, used, err := loc.LocalizeWithTag(&gi.LocalizeConfig{
			MessageID: id, TemplateData: data, PluralCount: n,
		})
		if err != nil || used.String() != tag || text == "" || strings.Contains(text, "<no value>") {
			t.Errorf("%s/%s (%d): %q, language %s, error %v", tag, id, n, text, used, err)
		}
	}
}

func TestEmbeddedLanguageNames(t *testing.T) {
	for _, tag := range Supported() {
		l, ok := Match(tag)
		if !ok || l.Tag() != tag || strings.TrimSpace(l.T("cli.error", Data{"Err": "x"})) == "" {
			t.Errorf("invalid embedded locale %s", tag)
		}
	}
}
