package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

func NewToken() (string, [32]byte, error) {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		return "", [32]byte{}, e
	}
	s := base64.RawURLEncoding.EncodeToString(b)
	return s, TokenHash(s), nil
}
func TokenHash(s string) [32]byte { return sha256.Sum256([]byte(s)) }
func Allowed(role, permission string) bool {
	switch permission {
	case "menu.manage", "users.manage", "audit.read":
		return role == "admin"
	case "payment.record":
		return role == "cashier"
	case "kitchen.update":
		return role == "cook"
	case "table.serve":
		return role == "waiter"
	}
	return false
}
