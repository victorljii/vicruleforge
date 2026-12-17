package i18n

import (
	"context"
	"errors"
	"io"
	"testing"

	gi "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		input, tag, usage string
		ok                bool
	}{
		{"", "en", "Usage:", true},
		{"en-US", "en", "Usage:", true},
		{"zh", "zh-CN", "用法：", true},
		{"zh-CN", "zh-CN", "用法：", true},
		{"??", "en", "Usage:", false},
		{"zxx", "en", "Usage:", false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			l, ok := Match(tc.input)
			ctx := With(context.Background(), l)
			if ok != tc.ok || l.Tag() != tc.tag || From(ctx).T("cli.usage") != tc.usage {
				t.Fatalf("got %s (%t), %q", l.Tag(), ok, From(ctx).T("cli.usage"))
			}
		})
	}
}

func TestErrorChain(t *testing.T) {
	zh, _ := Match("zh")
	err := Wrap(Wrap(io.EOF, "cli.error"), "cli.error")
	if !errors.Is(err, io.EOF) || err.Error() != "Error: Error: EOF" || zh.Error(err) != "错误：错误：EOF" {
		t.Fatalf("en=%q zh=%q", err, zh.Error(err))
	}
}

func TestFallbackAndPlural(t *testing.T) {
	b := gi.NewBundle(language.English)
	b.MustAddMessages(language.English, &gi.Message{ID: "items", One: "one item", Other: "{{.Count}} items"})
	b.MustAddMessages(language.Chinese, &gi.Message{ID: "other", Other: "其他"})
	l := Locale{localizer: gi.NewLocalizer(b, "zh")}
	if l.T("items", Data{"Count": 1}) != "one item" || l.T("items", Data{"Count": 2}) != "2 items" || l.T("absent") != "absent" {
		t.Fatal("missing translations must fall back to English, then the message ID")
	}
}
