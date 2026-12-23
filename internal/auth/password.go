package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"golang.org/x/crypto/argon2"
	"strings"
)

const prefix = "$argon2id$v=19$m=65536,t=3,p=2$"

func HashPassword(password string) (string, error) {
	if len(password) < 12 || len(password) > 256 {
		return "", errors.New("password must be 12-256 bytes")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return prefix + enc.EncodeToString(salt) + "$" + enc.EncodeToString(argon2.IDKey([]byte(password), salt, 3, 65536, 2, 32)), nil
}
func VerifyPassword(password, hash string) bool {
	if len(password) > 256 || !strings.HasPrefix(hash, prefix) {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(hash, prefix), "$")
	if len(parts) != 2 {
		return false
	}
	enc := base64.RawStdEncoding
	salt, e := enc.DecodeString(parts[0])
	if e != nil || len(salt) != 16 {
		return false
	}
	key, e := enc.DecodeString(parts[1])
	if e != nil || len(key) != 32 {
		return false
	}
	return subtle.ConstantTimeCompare(key, argon2.IDKey([]byte(password), salt, 3, 65536, 2, 32)) == 1
}
