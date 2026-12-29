package i18n

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestFor(t *testing.T) {
	for _, tt := range []struct {
		env  map[string]string
		want *Messages
	}{
		{nil, English},
		{map[string]string{"LANG": "ja_JP.UTF-8"}, Japanese},
		{map[string]string{"LANG": "ja"}, Japanese},
		{map[string]string{"LANG": "de_DE.UTF-8"}, English},
		{map[string]string{"LANG": "ja_JP.UTF-8", "LC_MESSAGES": "en_US.UTF-8"}, English},
		{map[string]string{"LANG": "en_US.UTF-8", "LC_ALL": "ja_JP.UTF-8"}, Japanese},
		{map[string]string{"LANG": "en_US.UTF-8", "LANGUAGE": "fr:ja:en"}, Japanese},
		{map[string]string{"LANG": "ja_JP.UTF-8", "LANGUAGE": "en_GB:ja"}, English},
		{map[string]string{"LC_ALL": "C.UTF-8", "LANG": "ja_JP.UTF-8", "LANGUAGE": "ja"}, English},
	} {
		if got := For(func(k string) string { return tt.env[k] }); got != tt.want {
			t.Errorf("%v: wrong language", tt.env)
		}
	}
}

// Every language must fill in everything, with the same format arguments and
// the same shortcuts.
func TestLanguagesAgree(t *testing.T) {
	verbs := regexp.MustCompile(`%[a-z]`)
	shortcut := regexp.MustCompile(`_.`)
	en := reflect.ValueOf(*English)
	for lang, m := range languages {
		v := reflect.ValueOf(*m)
		for i := range v.NumField() {
			name, got, want := v.Type().Field(i).Name, v.Field(i).String(), en.Field(i).String()
			if got == "" {
				t.Errorf("%s: %s is missing", lang, name)
			}
			if g, w := verbs.FindAllString(got, -1), verbs.FindAllString(want, -1); !slices.Equal(g, w) {
				t.Errorf("%s: %s takes %v, want %v", lang, name, g, w)
			}
			if g, w := shortcut.FindAllString(got, -1), shortcut.FindAllString(want, -1); !strings.EqualFold(strings.Join(g, ""), strings.Join(w, "")) {
				t.Errorf("%s: %s has shortcut %v, want %v", lang, name, g, w)
			}
			if strings.HasPrefix(name, "Title") && strings.ContainsAny(got, " \u3000") {
				t.Errorf("%s: %s is more than one word, which window rules expect", lang, name)
			}
		}
	}
}
