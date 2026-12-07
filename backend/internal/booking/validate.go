package booking

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"seatbooking/internal/apperr"
)

// MaxSeatsPerBooking stops one user from holding a whole hall in one go.
const MaxSeatsPerBooking = 10

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsValidBookingID avoids sending malformed ids to Postgres (which would
// answer with a cast error instead of "not found").
func IsValidBookingID(id string) bool { return uuidPattern.MatchString(id) }

// ValidateSeatSelection checks the requested seat ids before touching the
// database: at least one seat, not too many, no duplicates, no bad ids.
func ValidateSeatSelection(seatIDs []int64) error {
	if len(seatIDs) == 0 {
		return apperr.Validation("Please select at least one seat.")
	}
	if len(seatIDs) > MaxSeatsPerBooking {
		return apperr.Validation(fmt.Sprintf("You can book at most %d seats in one booking.", MaxSeatsPerBooking))
	}
	seen := make(map[int64]bool, len(seatIDs))
	for _, id := range seatIDs {
		if id <= 0 {
			return apperr.Validation("Invalid seat id.")
		}
		if seen[id] {
			return apperr.Validation("The same seat was selected more than once.")
		}
		seen[id] = true
	}
	return nil
}

// NormalizeName trims the name and checks its length.
func NormalizeName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	n := utf8.RuneCountInString(name)
	if n < 2 {
		return "", apperr.Validation("Please enter your name (at least 2 characters).")
	}
	if n > 100 {
		return "", apperr.Validation("Name is too long (at most 100 characters).")
	}
	return name, nil
}

// NormalizePhone turns the many ways people type an Indian mobile number
// ("+91 98765-43210", "098765 43210", "9876543210") into the same 10 digits,
// so a lookup finds the booking no matter how the number was typed.
func NormalizePhone(phone string) (string, error) {
	var b strings.Builder
	for _, r := range phone {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')' || r == '+' || r == '.':
			// formatting characters are ignored
		default:
			return "", apperr.Validation("Phone number may contain only digits, spaces, '+', '-' and brackets.")
		}
	}
	digits := b.String()
	switch {
	case len(digits) == 12 && strings.HasPrefix(digits, "91"):
		digits = digits[2:]
	case len(digits) == 11 && strings.HasPrefix(digits, "0"):
		digits = digits[1:]
	}
	if len(digits) != 10 {
		return "", apperr.Validation("Please enter a valid 10-digit mobile number.")
	}
	if digits[0] < '6' {
		return "", apperr.Validation("Please enter a valid mobile number (it should start with 6, 7, 8 or 9).")
	}
	return digits, nil
}
