package notifications

import (
	"strings"
	"testing"
)

func TestMentions(t *testing.T) {
	cases := map[string]string{
		"hi @Nadia.cooks and @bo":          "nadia.cooks", // 2-letter handles are not handles
		"@first, (@second) @first":         "first,second",
		"mail me@example.com or @@x_y":     "",
		"end with a dot @mei.l.":           "mei.l",
		"tail @" + strings.Repeat("a", 31): "",
		"emoji🙂@ok_name":                   "ok_name",
	}
	for in, want := range cases {
		if got := strings.Join(Mentions(in), ","); got != want {
			t.Errorf("Mentions(%q) = %q, want %q", in, got, want)
		}
	}
	var many strings.Builder
	for i := range 30 {
		many.WriteString(" @user" + strings.Repeat("x", i%5) + string(rune('a'+i)))
	}
	if n := len(Mentions(many.String())); n != MaxMentions {
		t.Errorf("%d mentions, want %d", n, MaxMentions)
	}
}
