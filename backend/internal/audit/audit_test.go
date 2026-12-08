package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestCanonicalIsLengthPrefixed(t *testing.T) {
	r := Row{Seq: 1, ID: "a", OccurredAt: "t", ActorID: "", Action: "x.y", SubjectType: "s", SubjectID: "id", Details: "{}"}
	if got, want := r.Canonical(), "1:1;1:a;1:t;0:;3:x.y;1:s;2:id;2:{}"; got != want {
		t.Fatalf("canonical = %q, want %q", got, want)
	}
}

// Moving a separator between fields must change the hash.
func TestCanonicalResistsFieldShifting(t *testing.T) {
	a := Row{Action: "ab", SubjectType: "c"}
	b := Row{Action: "a", SubjectType: "bc"}
	if a.Canonical() == b.Canonical() {
		t.Fatal("different rows share a canonical form")
	}
}

func TestComputeHashChainsFromPrev(t *testing.T) {
	r := Row{Seq: 1, Details: "{}"}
	want := sha256.Sum256(append(append([]byte{}, genesis...), r.Canonical()...))
	if got := ComputeHash(genesis, r); hex.EncodeToString(got) != hex.EncodeToString(want[:]) {
		t.Fatal("hash is not sha256(prev || canonical)")
	}
	if hex.EncodeToString(ComputeHash(want[:], r)) == hex.EncodeToString(want[:]) {
		t.Fatal("hash ignores prev")
	}
}

func TestCheckReportsFirstProblem(t *testing.T) {
	r := Row{Seq: 1, Details: "{}", PrevHash: genesis}
	r.Hash = ComputeHash(genesis, r)
	if got := check(1, genesis, r); got != "" {
		t.Fatalf("valid row rejected: %s", got)
	}
	if got := check(2, genesis, r); got == "" {
		t.Fatal("gap in seq not reported")
	}
	tampered := r
	tampered.Details = `{"amount_minor": 1}`
	if got := check(1, genesis, tampered); got == "" {
		t.Fatal("changed details not reported")
	}
	relinked := r
	relinked.PrevHash = r.Hash
	if got := check(1, genesis, relinked); got == "" {
		t.Fatal("wrong prev_hash not reported")
	}
}
