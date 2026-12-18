package safety

import (
	"bufio"
	"crypto/md5" // #nosec G501 -- hotline lists identify files by MD5; not used for security
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// MatchThreshold is the largest PDQ distance counted as a match, as
// ThreatExchange recommends for PDQ (31 of 256 bits).
const MatchThreshold = 31

// MinQuality is the lowest PDQ quality hashed against lists: flat frames
// (black, one colour) match too much.
const MinQuality = 50

// Match is one hit against a hash list.
type Match struct {
	// Source is the list the hash came from (for example "ncmec").
	Source string
	// Kind is "pdq" or "md5"; Distance is 0 for MD5.
	Kind     string
	Distance int
	// FrameMS is where in the video the frame was (PDQ only).
	FrameMS int32
}

type pdqEntry struct {
	h      PDQ
	source string
}

// List is a set of known hashes. Its file format is one hash per line:
// "pdq <64 hex> [source]" or "md5 <32 hex> [source]"; blank lines and
// lines starting with # are skipped.
type List struct {
	pdq []pdqEntry
	md5 map[string]string
}

// ParseList reads a hash list.
func ParseList(r io.Reader) (*List, error) {
	l := &List{md5: map[string]string{}}
	sc := bufio.NewScanner(r)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 {
			return nil, fmt.Errorf("safety: list line %d: want <kind> <hash> [source]", n)
		}
		source := "list"
		if len(f) > 2 {
			source = f[2]
		}
		switch strings.ToLower(f[0]) {
		case "pdq":
			h, err := ParsePDQ(strings.ToLower(f[1]))
			if err != nil {
				return nil, fmt.Errorf("safety: list line %d: %w", n, err)
			}
			l.pdq = append(l.pdq, pdqEntry{h, source})
		case "md5":
			b, err := hex.DecodeString(f[1])
			if err != nil || len(b) != md5.Size {
				return nil, fmt.Errorf("safety: list line %d: an MD5 is 32 hex digits", n)
			}
			l.md5[hex.EncodeToString(b)] = source
		default:
			return nil, fmt.Errorf("safety: list line %d: unknown kind %q", n, f[0])
		}
	}
	return l, sc.Err()
}

// Len is the number of hashes in the list.
func (l *List) Len() int { return len(l.pdq) + len(l.md5) }

// MatchPDQ finds the nearest listed PDQ hash within MatchThreshold.
func (l *List) MatchPDQ(h PDQ) (Match, bool) {
	best, found := Match{Kind: "pdq", Distance: MatchThreshold + 1}, false
	for _, e := range l.pdq {
		if d := h.Distance(e.h); d < best.Distance {
			best.Distance, best.Source, found = d, e.source, true
			if d == 0 {
				break
			}
		}
	}
	return best, found
}

// MatchFile checks a file's MD5.
func (l *List) MatchFile(r io.Reader) (Match, bool, error) {
	h := md5.New() // #nosec G401 -- list lookup, not security
	if _, err := io.Copy(h, r); err != nil {
		return Match{}, false, err
	}
	src, ok := l.md5[hex.EncodeToString(h.Sum(nil))]
	return Match{Source: src, Kind: "md5"}, ok, nil
}
