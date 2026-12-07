package api

import (
	"net/http"

	"seatbooking/internal/catalog"
)

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) listTheatres(w http.ResponseWriter, r *http.Request) {
	theatres, err := h.catalog.ListTheatres(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, theatres)
}

func (h *Handler) getTheatre(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	theatre, err := h.catalog.GetTheatre(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, theatre)
}

// GET /api/theatres/{id}/shows?include_past=true
func (h *Handler) listShows(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	includePast := r.URL.Query().Get("include_past") == "true"
	shows, err := h.catalog.ListShows(r.Context(), id, includePast)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shows)
}

func (h *Handler) createShow(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var in catalog.CreateShowInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	show, err := h.catalog.CreateShow(r.Context(), id, in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, show)
}

func (h *Handler) getSeatMap(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	seatMap, err := h.catalog.GetSeatMap(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, seatMap)
}

// POST /api/shows/{id}/holds  {"seat_ids": [1, 2, 3]}
func (h *Handler) holdSeats(w http.ResponseWriter, r *http.Request) {
	showID, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		SeatIDs []int64 `json:"seat_ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	b, err := h.booking.Hold(r.Context(), showID, body.SeatIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

func (h *Handler) getBooking(w http.ResponseWriter, r *http.Request) {
	b, err := h.booking.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

// POST /api/bookings/{id}/confirm  {"name": "...", "phone": "..."}
func (h *Handler) confirmBooking(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	b, err := h.booking.Confirm(r.Context(), r.PathValue("id"), body.Name, body.Phone)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

// POST /api/bookings/{id}/cancel  {"phone": "..."}  (phone not needed to release a hold)
func (h *Handler) cancelBooking(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Phone string `json:"phone"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &body); err != nil {
			writeError(w, err)
			return
		}
	}
	b, err := h.booking.Cancel(r.Context(), r.PathValue("id"), body.Phone)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

// GET /api/bookings?phone=9876543210
func (h *Handler) listBookingsByPhone(w http.ResponseWriter, r *http.Request) {
	bookings, err := h.booking.ListByPhone(r.Context(), r.URL.Query().Get("phone"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bookings)
}
