package order

type Transition struct {
	From string
	To   string
	Role string
}

var transitions = []Transition{
	{"new", "accepted", "cashier"},
	{"new", "cancelled", "cashier"},
	{"accepted", "preparing", "cook"},
	{"accepted", "cancelled", "cashier"},
	{"preparing", "ready", "cook"},
	{"ready", "completed", "waiter"},
}

func ValidStatus(status string) bool {
	switch status {
	case "new", "accepted", "preparing",
		"ready", "completed", "cancelled":
		return true
	default:
		return false
	}
}

func Staff(role string) bool {
	switch role {
	case "admin", "cashier", "cook", "waiter":
		return true
	default:
		return false
	}
}

func CanTransition(from, to string) bool {
	for _, rule := range transitions {
		if rule.From == from && rule.To == to {
			return true
		}
	}

	return false
}

func Allowed(role, from, to string) bool {
	for _, rule := range transitions {
		if rule.From == from && rule.To == to {
			return role == "admin" ||
				role == rule.Role
		}
	}

	return false
}
