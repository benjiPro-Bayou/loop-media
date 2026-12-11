package authz

import (
	"testing"
	"time"
)

func TestPrincipalAge(t *testing.T) {
	b := time.Date(2008, 12, 12, 0, 0, 0, 0, time.UTC)
	p := Principal{BirthDate: &b}
	for _, c := range []struct {
		at   time.Time
		want int
	}{
		{time.Date(2026, 12, 11, 23, 0, 0, 0, time.UTC), 17},
		{time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC), 18},
		{time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), 18},
	} {
		if got, ok := p.Age(c.at); !ok || got != c.want {
			t.Fatalf("Age(%s) = %d %v, want %d", c.at, got, ok, c.want)
		}
	}
	if _, ok := (Principal{}).Age(time.Now()); ok {
		t.Fatal("age known without a birth date")
	}
}
