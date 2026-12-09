package search

import (
	"reflect"
	"strings"
	"testing"
)

func TestHashtags(t *testing.T) {
	got := hashtags("Sunset #Beach, #surf.\n#  # #x")
	want := []string{"beach", "surf", "x"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("hashtags = %v, want %v", got, want)
	}
}

func TestCleanQuery(t *testing.T) {
	for _, q := range []string{"", "   ", strings.Repeat("é", 101)} {
		if _, err := cleanQuery(q); err == nil {
			t.Errorf("cleanQuery(%q) accepted", q)
		}
	}
	if q, err := cleanQuery("  cats  "); err != nil || q != "cats" {
		t.Fatalf("cleanQuery = %q, %v", q, err)
	}
	if _, err := cleanQuery(strings.Repeat("é", 100)); err != nil {
		t.Fatal("100 characters refused")
	}
}
