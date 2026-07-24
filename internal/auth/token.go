package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

// tokenBytes é o tamanho da entropia dos tokens de sessão e de convite.
const tokenBytes = 32

// NewToken sorteia um token e devolve o valor em claro e o hash a gravar.
//
// O banco guarda apenas o hash: quem obtiver uma cópia do arquivo não consegue
// se passar por ninguém, do mesmo modo que com senhas.
func NewToken() (raw, hashed string, err error) {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("sortear token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

// HashToken devolve o hash de um token recebido, para procurar no banco.
//
// SHA-256 puro basta aqui, ao contrário de senhas: o token tem 256 bits de
// entropia sorteada, então não há o que adivinhar por força bruta.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
