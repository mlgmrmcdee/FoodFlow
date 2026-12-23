package auth

import "testing"

func TestToken(t *testing.T) {
	a, h, e := NewToken()
	b, _, e2 := NewToken()
	if e != nil || e2 != nil || len(a) != 43 || a == b || h != TokenHash(a) {
		t.Fatal("token failure")
	}
}
func TestRBAC(t *testing.T) {
	for _, c := range []struct {
		r, p string
		ok   bool
	}{{"admin", "users.manage", true}, {"cook", "kitchen.update", true}, {"cashier", "payment.record", true}, {"waiter", "table.serve", true}, {"cook", "users.manage", false}, {"guest", "payment.record", false}, {"admin", "unknown", false}} {
		if Allowed(c.r, c.p) != c.ok {
			t.Fatal(c)
		}
	}
}
