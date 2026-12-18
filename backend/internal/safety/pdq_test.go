package safety

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testdata/ref.json holds hashes from the reference implementation
// (pip pdqhash, the C++ hasher) of the PNGs next to it. pdqhash lists
// the bits from 255 down to 0.
func TestPDQMatchesReference(t *testing.T) {
	raw, err := os.ReadFile("testdata/ref.json")
	if err != nil {
		t.Fatal(err)
	}
	var refs []struct {
		File    string `json:"file"`
		Bits    string `json:"bits"`
		Quality int    `json:"quality"`
	}
	if err := json.Unmarshal(raw, &refs); err != nil {
		t.Fatal(err)
	}
	for _, r := range refs {
		f, err := os.Open(filepath.Join("testdata", r.File))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		h, q := HashPDQ(img)
		var want PDQ
		for k, c := range r.Bits {
			if c == '1' {
				want.setBit(255 - k)
			}
		}
		if d := h.Distance(want); d != 0 || q != r.Quality {
			t.Errorf("%s: distance %d from the reference (quality %d, want %d)\n got  %s\n want %s", r.File, d, q, r.Quality, h.Hex(), want.Hex())
		}
	}
}

func TestListMatches(t *testing.T) {
	f, _ := os.Open("testdata/img0.png")
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	h, _ := HashPDQ(img)
	near := h
	near[0] ^= 0xff // 8 bits off: still a match
	far := h
	for i := 0; i < 8; i++ {
		far[i] ^= 0xff // 64 bits off: not a match
	}
	l, err := ParseList(strings.NewReader("# test list\npdq " + near.Hex() + " ncmec\n\nmd5 9e107d9d372bb6826bd81d3542a419d6 iwf\n"))
	if err != nil || l.Len() != 2 {
		t.Fatalf("parse: %v (%d)", err, l.Len())
	}
	if m, ok := l.MatchPDQ(h); !ok || m.Distance != 8 || m.Source != "ncmec" {
		t.Fatalf("near = %+v %v", m, ok)
	}
	if _, ok := l.MatchPDQ(far); ok {
		t.Fatal("far hash matched")
	}
	if m, ok, _ := l.MatchFile(strings.NewReader("The quick brown fox jumps over the lazy dog")); !ok || m.Source != "iwf" {
		t.Fatalf("md5 = %+v %v", m, ok)
	}
	for _, bad := range []string{"pdq abc", "sha1 00", "pdq"} {
		if _, err := ParseList(strings.NewReader(bad)); err == nil {
			t.Fatalf("%q parsed", bad)
		}
	}
}
