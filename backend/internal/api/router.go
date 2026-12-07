// Package api exposes the services over a small JSON REST API.
package api

import (
	"log"
	"net/http"
	"time"

	"seatbooking/internal/booking"
	"seatbooking/internal/catalog"
)

type Handler struct {
	catalog *catalog.Service
	booking *booking.Service
}

// NewRouter wires every route. Go 1.22+ ServeMux supports methods and path
// parameters ("GET /api/shows/{id}"), so no router library is needed.
func NewRouter(cat *catalog.Service, book *booking.Service, allowedOrigin string) http.Handler {
	h := &Handler{catalog: cat, booking: book}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", h.health)

	// Browsing
	mux.HandleFunc("GET /api/theatres", h.listTheatres)
	mux.HandleFunc("GET /api/theatres/{id}", h.getTheatre)
	mux.HandleFunc("GET /api/theatres/{id}/shows", h.listShows)
	mux.HandleFunc("GET /api/shows/{id}", h.getSeatMap)

	// Admin
	mux.HandleFunc("POST /api/theatres/{id}/shows", h.createShow)

	// Booking flow: hold -> confirm, or cancel
	mux.HandleFunc("POST /api/shows/{id}/holds", h.holdSeats)
	mux.HandleFunc("GET /api/bookings", h.listBookingsByPhone)
	mux.HandleFunc("GET /api/bookings/{id}", h.getBooking)
	mux.HandleFunc("POST /api/bookings/{id}/confirm", h.confirmBooking)
	mux.HandleFunc("POST /api/bookings/{id}/cancel", h.cancelBooking)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, errorBody{Error: errorPayload{Code: "NOT_FOUND", Message: "Route not found."}})
	})

	return recoverer(logRequests(cors(allowedOrigin, mux)))
}

func cors(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("panic: %v", v)
				writeInternalError(w)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
