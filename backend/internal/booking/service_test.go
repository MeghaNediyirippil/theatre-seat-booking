package booking

// Integration tests: they run against a real PostgreSQL, because the
// guarantees we care about (row locks, the unique index) live in the database.
// Each test gets its own throw-away database. Set TEST_DATABASE_URL to run
// them; see README.md ("Running the tests").

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"seatbooking/internal/apperr"
	"seatbooking/internal/db"
)

type fixture struct {
	svc    *Service
	pool   *pgxpool.Pool
	showID int64
	seats  map[string]int64 // "A1" -> seat id
}

// newFixture creates a fresh database with one theatre (rows A-B, 5 seats
// each) and one show starting in an hour.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	dbName := fmt.Sprintf("booking_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
		t.Fatalf("create db: %v", err)
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = dbName
	cfg.MaxConns = 40
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		admin.Exec(ctx, "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)")
		admin.Close(ctx)
	})

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	f := &fixture{svc: NewService(pool, 5*time.Minute), pool: pool, seats: map[string]int64{}}
	var theatreID int64
	mustScan(t, pool.QueryRow(ctx, `INSERT INTO theatres (name, location) VALUES ('Test Hall', 'Test') RETURNING id`), &theatreID)
	mustExec(t, pool, `INSERT INTO seats (theatre_id, row_label, seat_number)
		SELECT $1, chr(64 + r), n FROM generate_series(1, 2) r, generate_series(1, 5) n`, theatreID)
	mustScan(t, pool.QueryRow(ctx, `
		INSERT INTO shows (theatre_id, movie_name, starts_at, ends_at, duration_minutes)
		VALUES ($1, 'Test Movie', now() + interval '1 hour', now() + interval '3 hours', 120)
		RETURNING id`, theatreID), &f.showID)

	rows, _ := pool.Query(ctx, `SELECT row_label || seat_number, id FROM seats WHERE theatre_id = $1`, theatreID)
	defer rows.Close()
	for rows.Next() {
		var label string
		var id int64
		if err := rows.Scan(&label, &id); err != nil {
			t.Fatal(err)
		}
		f.seats[label] = id
	}
	return f
}

func (f *fixture) ids(labels ...string) []int64 {
	out := make([]int64, len(labels))
	for i, l := range labels {
		out[i] = f.seats[l]
	}
	return out
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec: %v", err)
	}
}

func mustScan(t *testing.T, row pgx.Row, dst ...any) {
	t.Helper()
	if err := row.Scan(dst...); err != nil {
		t.Fatalf("scan: %v", err)
	}
}

func assertCode(t *testing.T, err error, code string) *apperr.Error {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("want error %s, got %v", code, err)
	}
	if appErr.Code != code {
		t.Fatalf("want error %s, got %s (%s)", code, appErr.Code, appErr.Message)
	}
	return appErr
}

func TestHoldConfirmCancelFlow(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	b, err := f.svc.Hold(ctx, f.showID, f.ids("A1", "A2", "A3"))
	if err != nil {
		t.Fatalf("hold: %v", err)
	}
	if b.Status != StatusHeld || len(b.Seats) != 3 || b.HoldExpiresAt == nil {
		t.Fatalf("unexpected hold: %+v", b)
	}

	b, err = f.svc.Confirm(ctx, b.ID, "Asha Rao", "+91 98765 43210")
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if b.Status != StatusConfirmed || *b.CustomerPhone != "9876543210" {
		t.Fatalf("unexpected confirmed booking: %+v", b)
	}

	list, err := f.svc.ListByPhone(ctx, "9876543210")
	if err != nil || len(list) != 1 {
		t.Fatalf("list by phone: %v, %d bookings", err, len(list))
	}

	if _, err := f.svc.Cancel(ctx, b.ID, "9876543210"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	// Cancelled seats are free again.
	if _, err := f.svc.Hold(ctx, f.showID, f.ids("A1", "A2", "A3")); err != nil {
		t.Fatalf("re-hold after cancel: %v", err)
	}
}

func TestHoldRejectsSeatsAlreadyTaken(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	if _, err := f.svc.Hold(ctx, f.showID, f.ids("A1", "A2")); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.Hold(ctx, f.showID, f.ids("A2", "A3"))
	e := assertCode(t, err, "SEATS_UNAVAILABLE")
	taken := e.Details.(map[string]any)["seats"].([]string)
	if len(taken) != 1 || taken[0] != "A2" {
		t.Fatalf("want [A2] reported as taken, got %v", taken)
	}
	// The failed request must not have held A3 (all-or-nothing).
	if _, err := f.svc.Hold(ctx, f.showID, f.ids("A3")); err != nil {
		t.Fatalf("A3 should still be free: %v", err)
	}
}

// Many users race for the same seat at the same moment: exactly one wins.
func TestConcurrentHoldsForSameSeat(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	const users = 30

	var wg sync.WaitGroup
	var mu sync.Mutex
	wins, conflicts := 0, 0
	start := make(chan struct{})
	for i := 0; i < users; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.svc.Hold(ctx, f.showID, f.ids("B3"))
			mu.Lock()
			defer mu.Unlock()
			var appErr *apperr.Error
			switch {
			case err == nil:
				wins++
			case errors.As(err, &appErr) && appErr.Code == "SEATS_UNAVAILABLE":
				conflicts++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	if wins != 1 || conflicts != users-1 {
		t.Fatalf("want 1 winner and %d conflicts, got %d winners and %d conflicts", users-1, wins, conflicts)
	}
}

// Users race with overlapping multi-seat selections. Whatever the outcome,
// no seat may end up in two active bookings, and every booking is complete.
func TestConcurrentOverlappingSelectionsNeverDoubleBook(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	labels := []string{"A1", "A2", "A3", "A4", "A5", "B1", "B2", "B3", "B4", "B5"}

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(seed int64) {
			defer wg.Done()
			r := rand.New(rand.NewSource(seed))
			perm := r.Perm(len(labels))[:1+r.Intn(3)]
			pick := make([]string, len(perm))
			for j, p := range perm {
				pick[j] = labels[p]
			}
			<-start
			if _, err := f.svc.Hold(ctx, f.showID, f.ids(pick...)); err != nil {
				var appErr *apperr.Error
				if !errors.As(err, &appErr) || appErr.Code != "SEATS_UNAVAILABLE" {
					t.Errorf("unexpected error: %v", err)
				}
			}
		}(int64(i))
	}
	close(start)
	wg.Wait()

	var doubleBooked int
	mustScan(t, f.pool.QueryRow(ctx, `
		SELECT count(*) FROM (
			SELECT seat_id FROM booking_seats WHERE show_id = $1 AND is_active
			GROUP BY seat_id HAVING count(*) > 1) d`, f.showID), &doubleBooked)
	if doubleBooked != 0 {
		t.Fatalf("%d seats are double-booked", doubleBooked)
	}
	var partial int
	mustScan(t, f.pool.QueryRow(ctx, `
		SELECT count(*) FROM bookings b
		 WHERE NOT EXISTS (SELECT 1 FROM booking_seats bs WHERE bs.booking_id = b.id)`), &partial)
	if partial != 0 {
		t.Fatalf("%d bookings have no seats", partial)
	}
}

func TestExpiredHoldIsReleasedAndCannotBeConfirmed(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	b, err := f.svc.Hold(ctx, f.showID, f.ids("A1"))
	if err != nil {
		t.Fatal(err)
	}
	// Pretend the 5 minutes have passed.
	mustExec(t, f.pool, `UPDATE bookings SET hold_expires_at = now() - interval '1 second' WHERE id = $1`, b.ID)

	got, err := f.svc.Get(ctx, b.ID)
	if err != nil || got.Status != StatusExpired {
		t.Fatalf("want EXPIRED, got %v %v", got, err)
	}
	// Someone else can take the seat straight away, before any sweep runs.
	if _, err := f.svc.Hold(ctx, f.showID, f.ids("A1")); err != nil {
		t.Fatalf("seat of an expired hold should be free: %v", err)
	}
	_, err = f.svc.Confirm(ctx, b.ID, "Late User", "9876543210")
	assertCode(t, err, "HOLD_EXPIRED")
}

func TestSweeperExpiresHolds(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	b, _ := f.svc.Hold(ctx, f.showID, f.ids("A4"))
	mustExec(t, f.pool, `UPDATE bookings SET hold_expires_at = now() - interval '1 second' WHERE id = $1`, b.ID)
	if err := f.svc.ExpireHolds(ctx); err != nil {
		t.Fatal(err)
	}
	var status string
	var active bool
	mustScan(t, f.pool.QueryRow(ctx, `SELECT status FROM bookings WHERE id = $1`, b.ID), &status)
	mustScan(t, f.pool.QueryRow(ctx, `SELECT is_active FROM booking_seats WHERE booking_id = $1`, b.ID), &active)
	if status != StatusExpired || active {
		t.Fatalf("want EXPIRED and inactive seats, got %s / active=%v", status, active)
	}
}

func TestConfirmIsIdempotentForSameCustomer(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	b, _ := f.svc.Hold(ctx, f.showID, f.ids("B1"))
	if _, err := f.svc.Confirm(ctx, b.ID, "Asha Rao", "9876543210"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Confirm(ctx, b.ID, "Asha Rao", "9876543210"); err != nil {
		t.Fatalf("repeat confirm (double click) should succeed: %v", err)
	}
	_, err := f.svc.Confirm(ctx, b.ID, "Someone Else", "9123456780")
	assertCode(t, err, "ALREADY_CONFIRMED")
}

func TestReleasedHoldCannotBeConfirmed(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	b, _ := f.svc.Hold(ctx, f.showID, f.ids("B2"))
	if _, err := f.svc.Cancel(ctx, b.ID, ""); err != nil {
		t.Fatalf("release hold: %v", err)
	}
	_, err := f.svc.Confirm(ctx, b.ID, "Asha Rao", "9876543210")
	assertCode(t, err, "HOLD_RELEASED")
}

func TestCancelRules(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	b, _ := f.svc.Hold(ctx, f.showID, f.ids("A5"))
	if _, err := f.svc.Confirm(ctx, b.ID, "Asha Rao", "9876543210"); err != nil {
		t.Fatal(err)
	}

	_, err := f.svc.Cancel(ctx, b.ID, "9123456780")
	assertCode(t, err, "PHONE_MISMATCH")

	if _, err := f.svc.Cancel(ctx, b.ID, "98765 43210"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	_, err = f.svc.Cancel(ctx, b.ID, "9876543210")
	assertCode(t, err, "ALREADY_CANCELLED")

	_, err = f.svc.Cancel(ctx, "00000000-0000-0000-0000-000000000000", "9876543210")
	assertCode(t, err, "NOT_FOUND")
}

func TestCannotBookOrCancelAfterShowStarted(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	b, _ := f.svc.Hold(ctx, f.showID, f.ids("A1"))
	if _, err := f.svc.Confirm(ctx, b.ID, "Asha Rao", "9876543210"); err != nil {
		t.Fatal(err)
	}
	mustExec(t, f.pool, `UPDATE shows SET starts_at = now() - interval '5 minutes' WHERE id = $1`, f.showID)

	_, err := f.svc.Hold(ctx, f.showID, f.ids("A2"))
	assertCode(t, err, "SHOW_STARTED")
	_, err = f.svc.Cancel(ctx, b.ID, "9876543210")
	assertCode(t, err, "SHOW_STARTED")
}

func TestHoldRejectsSeatsOfAnotherTheatre(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	var otherSeat int64
	mustScan(t, f.pool.QueryRow(ctx, `
		WITH t AS (INSERT INTO theatres (name, location) VALUES ('Other', 'X') RETURNING id)
		INSERT INTO seats (theatre_id, row_label, seat_number) SELECT id, 'A', 1 FROM t RETURNING id`), &otherSeat)

	_, err := f.svc.Hold(ctx, f.showID, []int64{f.seats["A1"], otherSeat})
	assertCode(t, err, "VALIDATION_ERROR")
	_, err = f.svc.Hold(ctx, 999999, f.ids("A1"))
	assertCode(t, err, "NOT_FOUND")
}
