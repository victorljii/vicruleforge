package lang_test

import (
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/lang"
)

type fakeLang struct{ id string }

func (f fakeLang) ID() string                         { return f.id }
func (f fakeLang) Extensions() []string               { return []string{"." + f.id} }
func (f fakeLang) Normalize(s string) (string, error) { return s, nil }
func (f fakeLang) Check(string) error                 { return nil }
func (f fakeLang) PromptHints() string                { return "" }

func TestRegistryGet(t *testing.T) {
	r := lang.NewRegistry(fakeLang{"b"}, fakeLang{"a"})
	l, err := r.Get("a")
	if err != nil || l.ID() != "a" {
		t.Fatalf("Get(a) = %v, %v", l, err)
	}
	if got := strings.Join(r.IDs(), ","); got != "a,b" {
		t.Fatalf("IDs() = %s", got)
	}
}

func TestRegistryGetUnknown(t *testing.T) {
	_, err := lang.NewRegistry(fakeLang{"a"}).Get("rust")
	if err == nil || !strings.Contains(err.Error(), "不支持的语言") {
		t.Fatalf("err = %v", err)
	}
}
