// Package booking holds the core booking engine: holding seats, confirming,
// cancelling and expiring holds.
//
// Concurrency strategy (see DECISIONS.md for the long version):
//  1. Hold() locks the show row (SELECT ... FOR UPDATE). Every hold for the
//     same show therefore runs one after another, so "check the seats are free,
//     then insert" cannot race. Holds for different shows still run in parallel.
//  2. As a safety net, the partial unique index booking_seats_one_active_per_seat
//     makes it impossible for the database to store two active bookings for
//     the same seat of the same show, even if the code above had a bug.
package booking

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	StatusHeld      = "HELD"
	StatusConfirmed = "CONFIRMED"
	StatusCancelled = "CANCELLED"
	StatusExpired   = "EXPIRED"
)

type Service struct {
	pool         *pgxpool.Pool
	holdDuration time.Duration
}

func NewService(pool *pgxpool.Pool, holdDuration time.Duration) *Service {
	return &Service{pool: pool, holdDuration: holdDuration}
}

type Seat struct {
	ID     int64  `json:"id"`
	Row    string `json:"row"`
	Number int    `json:"number"`
	Label  string `json:"label"`
}

type ShowInfo struct {
	ID              int64     `json:"id"`
	MovieName       string    `json:"movie_name"`
	PosterURL       *string   `json:"poster_url"`
	StartsAt        time.Time `json:"starts_at"`
	EndsAt          time.Time `json:"ends_at"`
	TheatreID       int64     `json:"theatre_id"`
	TheatreName     string    `json:"theatre_name"`
	TheatreLocation string    `json:"theatre_location"`
}

type Booking struct {
	ID            string     `json:"id"`
	Reference     string     `json:"reference"`
	Status        string     `json:"status"`
	CustomerName  *string    `json:"customer_name"`
	CustomerPhone *string    `json:"customer_phone"`
	HoldExpiresAt *time.Time `json:"hold_expires_at"`
	CreatedAt     time.Time  `json:"created_at"`
	ConfirmedAt   *time.Time `json:"confirmed_at"`
	CancelledAt   *time.Time `json:"cancelled_at"`
	Show          ShowInfo   `json:"show"`
	Seats         []Seat     `json:"seats"`
	// ServerTime lets the UI run its countdown against the server clock
	// instead of the (possibly wrong) clock of the user's computer.
	ServerTime time.Time `json:"server_time"`
}

// Hold reserves the given seats of a show for the hold duration and returns
// the new HELD booking. The returned booking id is what the customer uses to
// confirm or release the hold.
func (s *Service) Hold(ctx context.Context, showID int64, seatIDs []int64) (*Booking, error) {
	if err := ValidateSeatSelection(seatIDs); err != nil {
		return nil, err
	}

	var bookingID string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Lock the show: concurrent holds for this show wait here, one by one.
		var theatreID int64
		var started bool
		err := tx.QueryRow(ctx,
			`SELECT theatre_id, starts_at <= now() FROM shows WHERE id = $1 FOR UPDATE`,
			showID).Scan(&theatreID, &started)
		if errors.Is(err, pgx.ErrNoRows) {
			return errShowNotFound()
		}
		if err != nil {
			return err
		}
		if started {
			return errShowStarted()
		}

		// Free seats whose hold ran out, so they can be taken right now
		// instead of waiting for the background sweeper.
		if err := expireHolds(ctx, tx, &showID); err != nil {
			return err
		}

		// Every requested seat must belong to this show's theatre.
		rows, _ := tx.Query(ctx,
			`SELECT id FROM seats WHERE theatre_id = $1 AND id = ANY($2)`, theatreID, seatIDs)
		found, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if len(found) != len(seatIDs) {
			return errInvalidSeats()
		}

		// Seats that already have an active (held or confirmed) booking.
		rows, _ = tx.Query(ctx,
			`SELECT s.row_label || s.seat_number
			   FROM booking_seats bs JOIN seats s ON s.id = bs.seat_id
			  WHERE bs.show_id = $1 AND bs.seat_id = ANY($2) AND bs.is_active
			  ORDER BY s.row_label, s.seat_number`, showID, seatIDs)
		taken, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(taken) > 0 {
			return errSeatsUnavailable(taken)
		}

		err = tx.QueryRow(ctx,
			`INSERT INTO bookings (show_id, status, hold_expires_at)
			 VALUES ($1, 'HELD', now() + $2 * interval '1 second')
			 RETURNING id::text`,
			showID, int64(s.holdDuration.Seconds())).Scan(&bookingID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx,
			`INSERT INTO booking_seats (booking_id, show_id, seat_id)
			 SELECT $1, $2, unnest($3::bigint[])`, bookingID, showID, seatIDs)
		return err
	})
	if isActiveSeatConflict(err) {
		return nil, errSeatsUnavailable(nil)
	}
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, bookingID)
}

// Confirm turns a HELD booking into a CONFIRMED one, attaching the
// customer's name and phone. Confirming twice with the same phone (a double
// click, a retried request) returns the booking again instead of an error.
func (s *Service) Confirm(ctx context.Context, bookingID, name, phone string) (*Booking, error) {
	if !IsValidBookingID(bookingID) {
		return nil, errBookingNotFound()
	}
	name, err := NormalizeName(name)
	if err != nil {
		return nil, err
	}
	phone, err = NormalizePhone(phone)
	if err != nil {
		return nil, err
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		st, err := lockBooking(ctx, tx, bookingID)
		if err != nil {
			return err
		}
		switch st.status {
		case StatusConfirmed:
			if st.phone != nil && *st.phone == phone {
				return nil // idempotent repeat
			}
			return errAlreadyConfirmed()
		case StatusCancelled:
			return errHoldReleased()
		case StatusExpired:
			return errHoldExpired()
		}
		// Status is HELD from here on.
		if st.holdExpired {
			// The sweeper (or the next hold on this show) will mark it EXPIRED.
			return errHoldExpired()
		}
		if st.showStarted {
			return errShowStarted()
		}
		_, err = tx.Exec(ctx,
			`UPDATE bookings
			    SET status = 'CONFIRMED', customer_name = $2, customer_phone = $3,
			        confirmed_at = now(), hold_expires_at = NULL
			  WHERE id = $1`, bookingID, name, phone)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, bookingID)
}

// Cancel cancels a confirmed booking (the phone number must match) or
// releases a hold (knowing the booking id is enough). Either way the seats
// become available again immediately.
func (s *Service) Cancel(ctx context.Context, bookingID, phone string) (*Booking, error) {
	if !IsValidBookingID(bookingID) {
		return nil, errBookingNotFound()
	}

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		st, err := lockBooking(ctx, tx, bookingID)
		if err != nil {
			return err
		}
		switch st.status {
		case StatusCancelled:
			return errAlreadyCancelled()
		case StatusExpired:
			return errHoldExpired()
		case StatusHeld:
			if st.holdExpired {
				return errHoldExpired()
			}
		case StatusConfirmed:
			normalized, err := NormalizePhone(phone)
			if err != nil {
				return err
			}
			if st.phone == nil || *st.phone != normalized {
				return errPhoneMismatch()
			}
			if st.showStarted {
				return errCancelAfterStart()
			}
		}
		if _, err := tx.Exec(ctx,
			`UPDATE bookings SET status = 'CANCELLED', cancelled_at = now(), hold_expires_at = NULL
			  WHERE id = $1`, bookingID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx,
			`UPDATE booking_seats SET is_active = false WHERE booking_id = $1`, bookingID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, bookingID)
}

// Get returns one booking. A HELD booking whose time ran out is reported as
// EXPIRED even if the sweeper has not updated the row yet.
func (s *Service) Get(ctx context.Context, bookingID string) (*Booking, error) {
	if !IsValidBookingID(bookingID) {
		return nil, errBookingNotFound()
	}
	rows, _ := s.pool.Query(ctx, bookingSelect+` WHERE b.id = $1`, bookingID)
	list, err := pgx.CollectRows(rows, scanBooking)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errBookingNotFound()
	}
	return &list[0], nil
}

// ListByPhone returns the confirmed and cancelled bookings made with this
// phone number, newest show first. Holds never had a phone attached.
func (s *Service) ListByPhone(ctx context.Context, phone string) ([]Booking, error) {
	phone, err := NormalizePhone(phone)
	if err != nil {
		return nil, err
	}
	rows, _ := s.pool.Query(ctx, bookingSelect+`
		WHERE b.customer_phone = $1 AND b.status IN ('CONFIRMED', 'CANCELLED')
		ORDER BY sh.starts_at DESC, b.created_at DESC`, phone)
	return pgx.CollectRows(rows, scanBooking)
}

// ExpireHolds marks every timed-out hold EXPIRED and frees its seats.
func (s *Service) ExpireHolds(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return expireHolds(ctx, tx, nil)
	})
}

// RunExpirySweeper expires timed-out holds every interval until ctx ends.
// Correctness does not depend on it (reads and new holds already treat
// timed-out holds as free); it just keeps the table tidy.
func (s *Service) RunExpirySweeper(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.ExpireHolds(ctx); err != nil && ctx.Err() == nil {
				log.Printf("expire holds: %v", err)
			}
		}
	}
}

// expireHolds expires timed-out holds, for one show or (showID == nil) all.
// SKIP LOCKED: a hold that another transaction is busy with (e.g. being
// confirmed right now) is left alone instead of waiting, which also rules
// out deadlocks between the sweeper and requests.
func expireHolds(ctx context.Context, tx pgx.Tx, showID *int64) error {
	_, err := tx.Exec(ctx, `
		WITH expired AS (
			UPDATE bookings SET status = 'EXPIRED'
			 WHERE id IN (
				SELECT id FROM bookings
				 WHERE status = 'HELD' AND hold_expires_at <= now()
				   AND ($1::bigint IS NULL OR show_id = $1)
				 FOR UPDATE SKIP LOCKED)
			RETURNING id)
		UPDATE booking_seats SET is_active = false
		 WHERE booking_id IN (SELECT id FROM expired)`, showID)
	return err
}

type lockedBooking struct {
	status      string
	phone       *string
	holdExpired bool
	showStarted bool
}

// lockBooking reads a booking and locks its row until the transaction ends,
// so a confirm and a cancel of the same booking cannot interleave.
func lockBooking(ctx context.Context, tx pgx.Tx, bookingID string) (lockedBooking, error) {
	var lb lockedBooking
	err := tx.QueryRow(ctx,
		`SELECT b.status, b.customer_phone,
		        COALESCE(b.hold_expires_at <= now(), false),
		        sh.starts_at <= now()
		   FROM bookings b JOIN shows sh ON sh.id = b.show_id
		  WHERE b.id = $1
		  FOR UPDATE OF b`, bookingID).Scan(&lb.status, &lb.phone, &lb.holdExpired, &lb.showStarted)
	if errors.Is(err, pgx.ErrNoRows) {
		return lb, errBookingNotFound()
	}
	return lb, err
}

func isActiveSeatConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" &&
		pgErr.ConstraintName == "booking_seats_one_active_per_seat"
}

const bookingSelect = `
SELECT b.id::text,
       CASE WHEN b.status = 'HELD' AND b.hold_expires_at <= now() THEN 'EXPIRED' ELSE b.status END,
       b.customer_name, b.customer_phone, b.hold_expires_at,
       b.created_at, b.confirmed_at, b.cancelled_at,
       sh.id, sh.movie_name, sh.poster_url, sh.starts_at, sh.ends_at,
       t.id, t.name, t.location,
       COALESCE((
           SELECT json_agg(json_build_object(
                      'id', s.id, 'row', s.row_label, 'number', s.seat_number,
                      'label', s.row_label || s.seat_number)
                  ORDER BY s.row_label, s.seat_number)
             FROM booking_seats bs JOIN seats s ON s.id = bs.seat_id
            WHERE bs.booking_id = b.id), '[]'::json),
       now()
  FROM bookings b
  JOIN shows sh   ON sh.id = b.show_id
  JOIN theatres t ON t.id = sh.theatre_id`

func scanBooking(row pgx.CollectableRow) (Booking, error) {
	var b Booking
	err := row.Scan(&b.ID, &b.Status, &b.CustomerName, &b.CustomerPhone, &b.HoldExpiresAt,
		&b.CreatedAt, &b.ConfirmedAt, &b.CancelledAt,
		&b.Show.ID, &b.Show.MovieName, &b.Show.PosterURL, &b.Show.StartsAt, &b.Show.EndsAt,
		&b.Show.TheatreID, &b.Show.TheatreName, &b.Show.TheatreLocation,
		&b.Seats, &b.ServerTime)
	if err != nil {
		return b, err
	}
	// Short, readable reference for the customer (first 8 hex chars of the id).
	b.Reference = strings.ToUpper(strings.ReplaceAll(b.ID, "-", "")[:8])
	return b, nil
}
