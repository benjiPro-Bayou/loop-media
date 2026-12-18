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

func TestNormalizeAmharicHomophones(t *testing.T) {
	// ሐሰት (lie) spelled with ሐ, ኀ or ሀ, and ሠ/ሰ, must normalise alike.
	want := Normalize("ሀሰት")
	for _, v := range []string{"ሐሰት", "ኀሰት", "ሀሠት", "ሐሠት"} {
		if got := Normalize(v); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", v, got, want)
		}
	}
	if Normalize("ዐይን") != Normalize("አይን") || Normalize("ፀሐይ") != Normalize("ጸሀይ") {
		t.Error("ዐ/አ or ፀ/ጸ not folded")
	}
	re, err := TermsRegexp([]string{"ሐሰተኛ"})
	if err != nil || !re.MatchString(Normalize("እሱ ሀሠተኛ ነው")) {
		t.Fatal("term with a homophone spelling did not match")
	}
	if Normalize("Hello  World") != "hello world" {
		t.Fatal("latin text changed")
	}
}
