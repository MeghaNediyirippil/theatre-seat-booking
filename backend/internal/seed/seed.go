// Package seed fills an empty database with demo theatres, shows and a few
// bookings, so the app is usable right after `docker compose up`.
package seed

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type theatreSeed struct {
	name, location string
	rows, perRow   int      // layout: rows A.. x seats per row
	slots          []string // daily show start times (local time)
	movies         []string
}

// Three theatres with different layouts, as the brief asks.
// New-release Malayalam films. Each one gets poster_url /posters/<slug>.jpg:
// drop an image with that name into frontend/public/posters/ and it shows up;
// until then the UI draws a generated poster from the title.
var theatres = []theatreSeed{
	{
		name: "Grand Regal Cinema", location: "MG Road, Kochi",
		rows: 10, perRow: 10, // A-J x 10, the example from the brief
		slots:  []string{"10:00", "13:30", "17:00", "20:30"},
		movies: []string{"Lokah Chapter 1: Chandra", "Hail Mary", "Thudarum", "L2: Empuraan"},
	},
	{
		name: "Starlight Talkies", location: "Thampanoor, Thiruvananthapuram",
		rows: 8, perRow: 14,
		slots:  []string{"11:15", "15:00", "19:00"},
		movies: []string{"Bouma", "Mayan", "Hridayapoorvam"},
	},
	{
		name: "Little Picture House", location: "Beach Road, Kozhikode",
		rows: 6, perRow: 8,
		slots:  []string{"12:00", "18:30"},
		movies: []string{"Rekhachithram", "Officer on Duty", "Alappuzha Gymkhana"},
	},
}

// PosterSlug turns "Lokah Chapter 1: Chandra" into "lokah-chapter-1-chandra".
func PosterSlug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

const (
	daysOfShows     = 4   // today + the next 3 days
	showDurationMin = 150 // every seeded show runs 2.5 hours
)

// Run seeds theatres (only if there are none) and shows (only if no show is
// still upcoming, so restarting the app days later gives fresh shows again).
func Run(ctx context.Context, pool *pgxpool.Pool, loc *time.Location) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Two backends starting together must not both seed.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(727275)"); err != nil {
			return err
		}
		if err := seedTheatres(ctx, tx); err != nil {
			return err
		}
		var upcoming int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM shows WHERE starts_at > now()").Scan(&upcoming); err != nil {
			return err
		}
		if upcoming > 0 {
			return nil
		}
		if err := seedShows(ctx, tx, loc); err != nil {
			return err
		}
		return seedBookings(ctx, tx)
	})
}

func seedTheatres(ctx context.Context, tx pgx.Tx) error {
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM theatres").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	for _, t := range theatres {
		var id int64
		if err := tx.QueryRow(ctx,
			"INSERT INTO theatres (name, location) VALUES ($1, $2) RETURNING id",
			t.name, t.location).Scan(&id); err != nil {
			return err
		}
		// chr(64 + 1) = 'A', so rows are A, B, C, ...
		if _, err := tx.Exec(ctx, `
			INSERT INTO seats (theatre_id, row_label, seat_number)
			SELECT $1, chr(64 + r), n
			  FROM generate_series(1, $2::int) r, generate_series(1, $3::int) n`,
			id, t.rows, t.perRow); err != nil {
			return err
		}
	}
	log.Printf("seeded %d theatres", len(theatres))
	return nil
}

func seedShows(ctx context.Context, tx pgx.Tx, loc *time.Location) error {
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	created := 0
	for _, t := range theatres {
		var theatreID int64
		if err := tx.QueryRow(ctx, "SELECT id FROM theatres WHERE name = $1", t.name).Scan(&theatreID); err != nil {
			return fmt.Errorf("theatre %q: %w", t.name, err)
		}
		for day := 0; day < daysOfShows; day++ {
			for i, slot := range t.slots {
				var h, m int
				fmt.Sscanf(slot, "%d:%d", &h, &m)
				start := today.AddDate(0, 0, day).Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
				if !start.After(now) {
					continue // no point seeding shows that already started
				}
				movie := t.movies[(i+day)%len(t.movies)]
				tag, err := tx.Exec(ctx, `
					INSERT INTO shows (theatre_id, movie_name, starts_at, ends_at, duration_minutes, poster_url)
					VALUES ($1, $2, $3, $4, $5, $6)
					ON CONFLICT DO NOTHING`,
					theatreID, movie, start, start.Add(showDurationMin*time.Minute), showDurationMin,
					"/posters/"+PosterSlug(movie)+".jpg")
				if err != nil {
					return err
				}
				created += int(tag.RowsAffected())
			}
		}
	}
	log.Printf("seeded %d shows", created)
	return nil
}

// seedBookings books a few seats on the first show of each theatre so the
// seat map shows booked seats straight away, and gives a demo phone number
// to try "My bookings" with.
func seedBookings(ctx context.Context, tx pgx.Tx) error {
	demo := []struct {
		name, phone string
		seats       []string
	}{
		{"Demo User", "9876543210", []string{"E5", "E6"}},
		{"Asha Rao", "9123456780", []string{"C3", "C4", "C5", "C6"}},
	}
	rows, _ := tx.Query(ctx, `
		SELECT DISTINCT ON (theatre_id) id, theatre_id
		  FROM shows WHERE starts_at > now()
		 ORDER BY theatre_id, starts_at`)
	type showRef struct{ id, theatreID int64 }
	shows, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (showRef, error) {
		var s showRef
		return s, r.Scan(&s.id, &s.theatreID)
	})
	if err != nil {
		return err
	}
	for _, sh := range shows {
		for _, d := range demo {
			var bookingID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO bookings (show_id, status, customer_name, customer_phone, confirmed_at)
				VALUES ($1, 'CONFIRMED', $2, $3, now()) RETURNING id::text`,
				sh.id, d.name, d.phone).Scan(&bookingID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO booking_seats (booking_id, show_id, seat_id)
				SELECT $1, $2, s.id FROM seats s
				 WHERE s.theatre_id = $3 AND s.row_label || s.seat_number = ANY($4)`,
				bookingID, sh.id, sh.theatreID, d.seats); err != nil {
				return err
			}
		}
	}
	return nil
}
