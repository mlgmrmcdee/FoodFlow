package order

import "testing"

func TestFSM(t *testing.T) {
	cases := []struct {
		role    string
		from    string
		to      string
		allowed bool
	}{
		{"cashier", "new", "accepted", true},
		{"cashier", "new", "cancelled", true},
		{"cashier", "accepted", "cancelled", true},
		{"cook", "accepted", "preparing", true},
		{"cook", "preparing", "ready", true},
		{"waiter", "ready", "completed", true},
		{"admin", "new", "accepted", true},
		{"admin", "accepted", "preparing", true},
		{"admin", "preparing", "ready", true},
		{"admin", "ready", "completed", true},
		{"admin", "new", "cancelled", true},
		{"admin", "accepted", "cancelled", true},
		{"cook", "new", "accepted", false},
		{"waiter", "new", "cancelled", false},
		{"cashier", "preparing", "ready", false},
		{"admin", "new", "completed", false},
		{"admin", "ready", "preparing", false},
		{"admin", "completed", "new", false},
		{"admin", "cancelled", "new", false},
		{"admin", "new", "new", false},
		{"admin", "preparing", "cancelled", false},
		{"guest", "new", "accepted", false},
		{"unknown", "new", "accepted", false},
		{"admin", "unknown", "accepted", false},
		{"admin", "new", "unknown", false},
	}

	for _, c := range cases {
		name := c.role + "/" + c.from + "/" + c.to

		t.Run(name, func(t *testing.T) {
			if Allowed(c.role, c.from, c.to) != c.allowed {
				t.Fatalf("unexpected transition decision")
			}
		})
	}
}

func TestFSMExhaustive(t *testing.T) {
	statuses := []string{
		"new", "accepted", "preparing",
		"ready", "completed", "cancelled",
		"unknown", "",
	}

	roles := []string{
		"admin", "cashier", "cook",
		"waiter", "guest", "",
	}

	expected := map[string]string{
		"new:accepted":       "cashier",
		"new:cancelled":      "cashier",
		"accepted:preparing": "cook",
		"accepted:cancelled": "cashier",
		"preparing:ready":    "cook",
		"ready:completed":    "waiter",
	}

	for _, from := range statuses {
		for _, to := range statuses {
			role, exists := expected[from+":"+to]

			if CanTransition(from, to) != exists {
				t.Fatalf(
					"incorrect transition %s -> %s",
					from, to,
				)
			}

			for _, actor := range roles {
				want := exists &&
					(actor == "admin" || actor == role)

				if Allowed(actor, from, to) != want {
					t.Fatalf(
						"incorrect permission: %s %s -> %s",
						actor, from, to,
					)
				}
			}
		}
	}
}
