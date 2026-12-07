package booking

import (
	"net/http"
	"strings"

	"seatbooking/internal/apperr"
)

// All the "expected" failures of the booking flow, each with a clear message
// for the user and a stable code the frontend can react to.

func errShowNotFound() error { return apperr.NotFound("This show does not exist.") }

func errBookingNotFound() error { return apperr.NotFound("Booking not found.") }

func errShowStarted() error {
	return apperr.New(http.StatusUnprocessableEntity, "SHOW_STARTED",
		"This show has already started, so seats can no longer be booked or changed.")
}

func errInvalidSeats() error {
	return apperr.Validation("One or more selected seats do not exist in this theatre.")
}

// errSeatsUnavailable lists the seats someone else got first, so the UI can
// highlight them. seats may be empty when only the database constraint caught it.
func errSeatsUnavailable(seats []string) error {
	msg := "Sorry, some of the seats you picked were just taken by someone else. Please choose again."
	if len(seats) > 0 {
		msg = "Sorry, these seats were just taken by someone else: " + strings.Join(seats, ", ") + ". Please choose other seats."
	}
	e := apperr.New(http.StatusConflict, "SEATS_UNAVAILABLE", msg)
	e.Details = map[string]any{"seats": seats}
	return e
}

func errHoldExpired() error {
	return apperr.New(http.StatusGone, "HOLD_EXPIRED",
		"Your seat hold has expired and the seats were released. Please select your seats again.")
}

func errHoldReleased() error {
	return apperr.New(http.StatusConflict, "HOLD_RELEASED",
		"This hold was released, so it can no longer be confirmed. Please select your seats again.")
}

func errAlreadyConfirmed() error {
	return apperr.New(http.StatusConflict, "ALREADY_CONFIRMED", "This booking is already confirmed.")
}

func errAlreadyCancelled() error {
	return apperr.New(http.StatusConflict, "ALREADY_CANCELLED", "This booking is already cancelled.")
}

func errPhoneMismatch() error {
	return apperr.New(http.StatusForbidden, "PHONE_MISMATCH",
		"The phone number does not match the one used for this booking.")
}

func errCancelAfterStart() error {
	return apperr.New(http.StatusUnprocessableEntity, "SHOW_STARTED",
		"This show has already started, so the booking can no longer be cancelled.")
}
