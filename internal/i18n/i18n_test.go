package i18n

import (
	"strings"
	"testing"

	"golang.org/x/text/language"
)

func TestFromTag(t *testing.T) {
	for tag, want := range map[string]Lang{"ja": Japanese, "ja-JP": Japanese, "en-US": English, "fr": English} {
		if got := FromTag(language.MustParse(tag)); got != want {
			t.Errorf("FromTag(%s) = %v", tag, got)
		}
	}
}

func TestMessages(t *testing.T) {
	if got := Japanese.T("publish.done", 2); !strings.Contains(got, "2 件") {
		t.Errorf("T = %q", got)
	}
	if got := English.T("nope"); got != "nope" {
		t.Errorf("unknown key = %q", got)
	}
	for key, m := range messages {
		if m.ja == "" || m.en == "" {
			t.Errorf("%s: missing a language", key)
		}
		if strings.Count(m.ja, "%") != strings.Count(m.en, "%") {
			t.Errorf("%s: different arguments", key)
		}
	}
}
