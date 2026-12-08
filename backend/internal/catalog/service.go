// Package catalog serves the read side of the app (theatres, shows, seat
// maps) and lets the admin create shows.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"seatbooking/internal/apperr"
)

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

type Theatre struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Location      string `json:"location"`
	Rows          int    `json:"rows"`
	SeatsPerRow   int    `json:"seats_per_row"`
	TotalSeats    int    `json:"total_seats"`
	UpcomingShows int    `json:"upcoming_shows"`
}

type Show struct {
	ID              int64     `json:"id"`
	TheatreID       int64     `json:"theatre_id"`
	MovieName       string    `json:"movie_name"`
	PosterURL       *string   `json:"poster_url"`
	StartsAt        time.Time `json:"starts_at"`
	EndsAt          time.Time `json:"ends_at"`
	DurationMinutes int       `json:"duration_minutes"`
	TotalSeats      int       `json:"total_seats"`
	BookedSeats     int       `json:"booked_seats"`
	HeldSeats       int       `json:"held_seats"`
	AvailableSeats  int       `json:"available_seats"`
	HasStarted      bool      `json:"has_started"`
}

type SeatStatus struct {
	ID     int64  `json:"id"`
	Number int    `json:"number"`
	Label  string `json:"label"`
	Status string `json:"status"` // available | held | booked
}

type SeatRow struct {
	Label string       `json:"label"`
	Seats []SeatStatus `json:"seats"`
}

type SeatMap struct {
	Show       Show      `json:"show"`
	Theatre    Theatre   `json:"theatre"`
	Rows       []SeatRow `json:"rows"`
	ServerTime time.Time `json:"server_time"`
}

func (s *Service) ListTheatres(ctx context.Context) ([]Theatre, error) {
	rows, _ := s.pool.Query(ctx, theatreSelect+` ORDER BY t.id`)
	return pgx.CollectRows(rows, scanTheatre)
}

func (s *Service) GetTheatre(ctx context.Context, id int64) (*Theatre, error) {
	rows, _ := s.pool.Query(ctx, theatreSelect+` WHERE t.id = $1`, id)
	list, err := pgx.CollectRows(rows, scanTheatre)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, apperr.NotFound("Theatre not found.")
	}
	return &list[0], nil
}

// ListShows returns the shows of a theatre with live seat counts. By default
// only shows that have not started yet (the ones a user can still book).
func (s *Service) ListShows(ctx context.Context, theatreID int64, includePast bool) ([]Show, error) {
	if _, err := s.GetTheatre(ctx, theatreID); err != nil {
		return nil, err
	}
	rows, _ := s.pool.Query(ctx, showSelect+`
		WHERE sh.theatre_id = $1 AND ($2 OR sh.starts_at > now())
		GROUP BY sh.id
		ORDER BY sh.starts_at`, theatreID, includePast)
	return pgx.CollectRows(rows, scanShow)
}

func (s *Service) GetShow(ctx context.Context, showID int64) (*Show, error) {
	rows, _ := s.pool.Query(ctx, showSelect+` WHERE sh.id = $1 GROUP BY sh.id`, showID)
	list, err := pgx.CollectRows(rows, scanShow)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, apperr.NotFound("This show does not exist.")
	}
	return &list[0], nil
}

// GetSeatMap returns every seat of the show's theatre with its current state.
// A hold whose time ran out counts as available even before it is swept.
func (s *Service) GetSeatMap(ctx context.Context, showID int64) (*SeatMap, error) {
	show, err := s.GetShow(ctx, showID)
	if err != nil {
		return nil, err
	}
	theatre, err := s.GetTheatre(ctx, show.TheatreID)
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT s.id, s.row_label, s.seat_number,
		       CASE WHEN b.status = 'CONFIRMED' THEN 'booked'
		            WHEN b.status = 'HELD' AND b.hold_expires_at > now() THEN 'held'
		            ELSE 'available' END
		  FROM seats s
		  LEFT JOIN booking_seats bs ON bs.seat_id = s.id AND bs.show_id = $1 AND bs.is_active
		  LEFT JOIN bookings b ON b.id = bs.booking_id
		 WHERE s.theatre_id = $2
		 ORDER BY length(s.row_label), s.row_label, s.seat_number`, showID, show.TheatreID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	seatMap := &SeatMap{Show: *show, Theatre: *theatre, Rows: []SeatRow{}}
	for rows.Next() {
		var seat SeatStatus
		var row string
		if err := rows.Scan(&seat.ID, &row, &seat.Number, &seat.Status); err != nil {
			return nil, err
		}
		seat.Label = fmt.Sprintf("%s%d", row, seat.Number)
		if n := len(seatMap.Rows); n == 0 || seatMap.Rows[n-1].Label != row {
			seatMap.Rows = append(seatMap.Rows, SeatRow{Label: row})
		}
		last := &seatMap.Rows[len(seatMap.Rows)-1]
		last.Seats = append(last.Seats, seat)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT now()`).Scan(&seatMap.ServerTime); err != nil {
		return nil, err
	}
	return seatMap, nil
}

type CreateShowInput struct {
	MovieName       string `json:"movie_name"`
	StartsAt        string `json:"starts_at"` // RFC 3339, e.g. 2026-12-24T18:30:00+05:30
	DurationMinutes int    `json:"duration_minutes"`
	PosterURL       string `json:"poster_url"` // optional; empty reuses the movie's last poster
}

// validatePosterURL accepts an http(s) URL or a site-relative path like
// /posters/thudarum.jpg. Anything else (javascript:, data:, ...) is refused.
func validatePosterURL(raw string) (*string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if len(raw) > 1000 {
		return nil, apperr.Validation("Poster URL is too long.")
	}
	u, err := url.Parse(raw)
	ok := err == nil &&
		((u.Scheme == "http" || u.Scheme == "https") && u.Host != "" ||
			u.Scheme == "" && u.Host == "" && strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//"))
	if !ok {
		return nil, apperr.Validation("Poster must be an http(s) URL or a path like /posters/movie.jpg.")
	}
	return &raw, nil
}

// CreateShow adds a show to a theatre. The database's exclusion constraint
// rejects a show that overlaps another one on the same screen.
func (s *Service) CreateShow(ctx context.Context, theatreID int64, in CreateShowInput) (*Show, error) {
	movie := strings.Join(strings.Fields(in.MovieName), " ")
	if movie == "" {
		return nil, apperr.Validation("Movie name is required.")
	}
	if utf8.RuneCountInString(movie) > 200 {
		return nil, apperr.Validation("Movie name is too long (at most 200 characters).")
	}
	if in.DurationMinutes < 30 || in.DurationMinutes > 300 {
		return nil, apperr.Validation("Duration must be between 30 and 300 minutes.")
	}
	startsAt, err := time.Parse(time.RFC3339, in.StartsAt)
	if err != nil {
		return nil, apperr.Validation("Start time is missing or not a valid date and time.")
	}
	if !startsAt.After(time.Now()) {
		return nil, apperr.Validation("A show must start in the future.")
	}
	if startsAt.After(time.Now().AddDate(1, 0, 0)) {
		return nil, apperr.Validation("A show can be scheduled at most one year ahead.")
	}
	poster, err := validatePosterURL(in.PosterURL)
	if err != nil {
		return nil, err
	}
	if _, err := s.GetTheatre(ctx, theatreID); err != nil {
		return nil, err
	}
	endsAt := startsAt.Add(time.Duration(in.DurationMinutes) * time.Minute)

	// No poster given: reuse the newest poster of a show with the same movie,
	// so the admin pastes a poster once per movie, not once per show.
	var id int64
	err = s.pool.QueryRow(ctx, `
		INSERT INTO shows (theatre_id, movie_name, starts_at, ends_at, duration_minutes, poster_url)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6, (
			SELECT poster_url FROM shows
			 WHERE lower(movie_name) = lower($2) AND poster_url IS NOT NULL
			 ORDER BY created_at DESC LIMIT 1)))
		RETURNING id`,
		theatreID, movie, startsAt, endsAt, in.DurationMinutes, poster).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "shows_no_overlap" {
		return nil, s.overlapError(ctx, theatreID, startsAt, endsAt)
	}
	if err != nil {
		return nil, err
	}
	return s.GetShow(ctx, id)
}

func (s *Service) overlapError(ctx context.Context, theatreID int64, startsAt, endsAt time.Time) error {
	e := apperr.New(http.StatusConflict, "SHOW_OVERLAP",
		"This time overlaps with another show in the same theatre (a theatre has only one screen).")
	var clash struct {
		MovieName string    `json:"movie_name"`
		StartsAt  time.Time `json:"starts_at"`
		EndsAt    time.Time `json:"ends_at"`
	}
	err := s.pool.QueryRow(ctx, `
		SELECT movie_name, starts_at, ends_at FROM shows
		 WHERE theatre_id = $1 AND tstzrange(starts_at, ends_at) && tstzrange($2, $3)
		 ORDER BY starts_at LIMIT 1`, theatreID, startsAt, endsAt).
		Scan(&clash.MovieName, &clash.StartsAt, &clash.EndsAt)
	if err == nil {
		e.Message = fmt.Sprintf("This time overlaps with \"%s\" in the same theatre (a theatre has only one screen).", clash.MovieName)
		e.Details = map[string]any{"conflicting_show": clash}
	}
	return e
}

const theatreSelect = `
SELECT t.id, t.name, t.location,
       (SELECT count(DISTINCT row_label) FROM seats WHERE theatre_id = t.id),
       (SELECT COALESCE(max(seat_number), 0) FROM seats WHERE theatre_id = t.id),
       (SELECT count(*) FROM seats WHERE theatre_id = t.id),
       (SELECT count(*) FROM shows WHERE theatre_id = t.id AND starts_at > now())
  FROM theatres t`

func scanTheatre(row pgx.CollectableRow) (Theatre, error) {
	var t Theatre
	err := row.Scan(&t.ID, &t.Name, &t.Location, &t.Rows, &t.SeatsPerRow, &t.TotalSeats, &t.UpcomingShows)
	return t, err
}

const showSelect = `
SELECT sh.id, sh.theatre_id, sh.movie_name, sh.poster_url, sh.starts_at, sh.ends_at, sh.duration_minutes,
       (SELECT count(*) FROM seats WHERE theatre_id = sh.theatre_id),
       count(b.id) FILTER (WHERE b.status = 'CONFIRMED'),
       count(b.id) FILTER (WHERE b.status = 'HELD' AND b.hold_expires_at > now()),
       sh.starts_at <= now()
  FROM shows sh
  LEFT JOIN booking_seats bs ON bs.show_id = sh.id AND bs.is_active
  LEFT JOIN bookings b ON b.id = bs.booking_id`

func scanShow(row pgx.CollectableRow) (Show, error) {
	var sh Show
	err := row.Scan(&sh.ID, &sh.TheatreID, &sh.MovieName, &sh.PosterURL, &sh.StartsAt, &sh.EndsAt, &sh.DurationMinutes,
		&sh.TotalSeats, &sh.BookedSeats, &sh.HeldSeats, &sh.HasStarted)
	sh.AvailableSeats = sh.TotalSeats - sh.BookedSeats - sh.HeldSeats
	return sh, err
}
