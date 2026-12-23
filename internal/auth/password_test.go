package auth

import "testing"

func TestPassword(t *testing.T) {
	p := "test-password-123"
	a, e := HashPassword(p)
	if e != nil {
		t.Fatal(e)
	}
	b, e := HashPassword(p)
	if e != nil || a == b {
		t.Fatal("salt failure")
	}
	if !VerifyPassword(p, a) || VerifyPassword("wrong", a) || VerifyPassword(p, "invalid") {
		t.Fatal("verification failure")
	}
	if _, e = HashPassword("short"); e == nil {
		t.Fatal("short password accepted")
	}
}
