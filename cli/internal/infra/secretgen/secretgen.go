package secretgen

import (
	"crypto/rand"
	"encoding/hex"
)

type Generator struct{}

func New() *Generator { return &Generator{} }

func (g *Generator) HexBytes(n int) ([]byte, error) {
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	dst := make([]byte, hex.EncodedLen(n))
	hex.Encode(dst, raw)
	return dst, nil
}
