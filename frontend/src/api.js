// Small wrapper around fetch. Every failed request throws an ApiError that
// carries the backend's error code (e.g. SEATS_UNAVAILABLE) and message.

const BASE = import.meta.env.VITE_API_URL || '/api'

export class ApiError extends Error {
  constructor(status, code, message, details) {
    super(message)
    this.status = status
    this.code = code
    this.details = details
  }
}

async function request(path, { method = 'GET', body } = {}) {
  let res
  try {
    res = await fetch(BASE + path, {
      method,
      headers: body ? { 'Content-Type': 'application/json' } : undefined,
      body: body ? JSON.stringify(body) : undefined,
    })
  } catch {
    throw new ApiError(0, 'NETWORK', 'Cannot reach the server. Check your connection and try again.')
  }
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    const err = data?.error
    throw new ApiError(res.status, err?.code || 'UNKNOWN', err?.message || `Request failed (${res.status}).`, err?.details)
  }
  return data
}

export const api = {
  theatres: () => request('/theatres'),
  shows: (theatreId, includePast = false) =>
    request(`/theatres/${theatreId}/shows${includePast ? '?include_past=true' : ''}`),
  createShow: (theatreId, input) => request(`/theatres/${theatreId}/shows`, { method: 'POST', body: input }),
  seatMap: (showId) => request(`/shows/${showId}`),
  hold: (showId, seatIds) => request(`/shows/${showId}/holds`, { method: 'POST', body: { seat_ids: seatIds } }),
  booking: (id) => request(`/bookings/${id}`),
  confirm: (id, name, phone) => request(`/bookings/${id}/confirm`, { method: 'POST', body: { name, phone } }),
  cancel: (id, phone = '') => request(`/bookings/${id}/cancel`, { method: 'POST', body: { phone } }),
  bookingsByPhone: (phone) => request(`/bookings?phone=${encodeURIComponent(phone)}`),
}
