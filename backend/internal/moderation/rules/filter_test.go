package rules

import "testing"

func TestRuleTermsAreSafe(t *testing.T) {
	re, err := TermsRegexp([]string{"a.b", "(x", "send $* get $*"})
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]bool{"a.b": true, "axb": false, "(x": true, "send $5 get $50": true, "send 5 get 50": false} {
		if got := re.MatchString(Normalize(text)); got != want {
			t.Errorf("%q: got %v want %v", text, got, want)
		}
	}
	if hs := Hosts("go to HTTPS://www.Bad.Example/x and a.b"); len(hs) != 1 || hs[0] != "bad.example" {
		t.Errorf("hosts = %q", hs)
	}
}
