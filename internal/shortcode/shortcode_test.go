package shortcode

import (
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	code, err := Generate(7)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(code) != 7 {
		t.Fatalf("expected length 7, got %d", len(code))
	}
	for _, r := range code {
		if !strings.ContainsRune(alphabet, r) {
			t.Fatalf("unexpected character %q in %q", r, code)
		}
	}
}

func TestGenerateIsRandom(t *testing.T) {
	first, err := Generate(10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	second, err := Generate(10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if first == second {
		t.Fatalf("expected different codes, got %q twice", first)
	}
}

func TestGenerateRejectsNonPositiveLength(t *testing.T) {
	for _, length := range []int{0, -1} {
		if _, err := Generate(length); err == nil {
			t.Fatalf("expected an error for length %d", length)
		}
	}
}
