package secretgen

import (
	"encoding/hex"
	"testing"
)

func TestHexBytes(t *testing.T) {
	g := New()
	out, err := g.HexBytes(32)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 64 {
		t.Fatalf("want 64 hex chars, got %d", len(out))
	}
	if _, err := hex.DecodeString(string(out)); err != nil {
		t.Fatalf("not valid hex: %v", err)
	}
}

func TestHexBytesUnique(t *testing.T) {
	g := New()
	a, _ := g.HexBytes(32)
	b, _ := g.HexBytes(32)
	if string(a) == string(b) {
		t.Fatal("two consecutive calls produced identical output")
	}
}
