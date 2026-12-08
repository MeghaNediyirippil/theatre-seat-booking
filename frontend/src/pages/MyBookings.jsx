import { useCallback, useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api } from '../api.js'
import { fmtDateTime, lastPhone, seatList } from '../format.js'
import { ConfirmDialog, Spinner, StatusBadge } from '../components/common.jsx'
import { useToast } from '../components/Toast.jsx'
import Poster from '../components/Poster.jsx'

// Look up bookings by phone number and cancel them.
export default function MyBookings() {
  const [params, setParams] = useSearchParams()
  const toast = useToast()
  const phoneParam = params.get('phone') || ''
  const [phone, setPhone] = useState(phoneParam || lastPhone.get())
  const [bookings, setBookings] = useState(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [toCancel, setToCancel] = useState(null)
  const [cancelling, setCancelling] = useState(false)

  const search = useCallback(async (value) => {
    setLoading(true)
    setError('')
    try {
      setBookings(await api.bookingsByPhone(value))
      lastPhone.set(value)
    } catch (e) {
      setBookings(null)
      setError(e.message)
    } finally {
      setLoading(false)
    }
  }, [])

  // The phone in the URL is the source of truth, so links and refresh work.
  useEffect(() => {
    if (phoneParam) search(phoneParam)
  }, [phoneParam, search])

  function submit(e) {
    e.preventDefault()
    if (!phone.trim()) {
      setError('Please enter the mobile number you booked with.')
      return
    }
    if (phone.trim() === phoneParam) search(phoneParam)
    else setParams({ phone: phone.trim() })
  }

  async function cancel() {
    setCancelling(true)
    try {
      await api.cancel(toCancel.id, phoneParam)
      toast(`Booking ${toCancel.reference} cancelled. Seats ${seatList(toCancel.seats)} are free again.`, 'success')
      setToCancel(null)
      search(phoneParam)
    } catch (e) {
      toast(e.message, 'error')
      setToCancel(null)
      search(phoneParam)
    } finally {
      setCancelling(false)
    }
  }

  const now = Date.now()
  // The API sorts newest show first (good for history); upcoming reads better soonest first.
  const upcoming = (bookings?.filter((b) => b.status === 'CONFIRMED' && new Date(b.show.starts_at) > now) || []).reverse()
  const others = bookings?.filter((b) => !upcoming.includes(b)) || []

  return (
    <div className="narrow">
      <h1>My bookings</h1>
      <p className="muted">Enter the mobile number you used when booking.</p>

      <form className="lookup" onSubmit={submit}>
        <input
          value={phone}
          onChange={(e) => setPhone(e.target.value)}
          placeholder="e.g. 98765 43210"
          inputMode="tel"
          aria-label="Mobile number"
          maxLength={20}
        />
        <button className="btn btn-primary" disabled={loading}>
          {loading ? 'Searching…' : 'Find bookings'}
        </button>
      </form>
      {error && <div className="banner banner-error">{error}</div>}

      {loading && !bookings && <Spinner />}

      {bookings && bookings.length === 0 && (
        <div className="empty-state">
          <p>No bookings found for this number.</p>
          <Link to="/" className="btn btn-secondary">
            Browse shows
          </Link>
        </div>
      )}

      {upcoming.length > 0 && <h2 className="section-title">Upcoming</h2>}
      {upcoming.map((b) => (
        <BookingCard key={b.id} booking={b} onCancel={() => setToCancel(b)} />
      ))}

      {others.length > 0 && <h2 className="section-title">Past & cancelled</h2>}
      {others.map((b) => (
        <BookingCard key={b.id} booking={b} />
      ))}

      {toCancel && (
        <ConfirmDialog
          title="Cancel this booking?"
          confirmLabel="Yes, cancel booking"
          danger
          busy={cancelling}
          onConfirm={cancel}
          onClose={() => setToCancel(null)}
        >
          <p>
            <strong>{toCancel.show.movie_name}</strong> · {fmtDateTime(toCancel.show.starts_at)}
          </p>
          <p>
            Seats {seatList(toCancel.seats)} will be released for others. This cannot be undone.
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}

function BookingCard({ booking, onCancel }) {
  const { show } = booking
  const started = new Date(show.starts_at) <= Date.now()
  return (
    <div className={`card booking-card stagger ${booking.status === 'CANCELLED' ? 'is-cancelled' : ''}`}>
      <Poster title={show.movie_name} url={show.poster_url} size="thumb" />
      <div className="booking-main">
        <div className="booking-head">
          <h3>{show.movie_name}</h3>
          <StatusBadge status={booking.status} />
        </div>
        <p className="muted">
          {fmtDateTime(show.starts_at)} · {show.theatre_name}
        </p>
        <p>
          Seats <strong>{seatList(booking.seats)}</strong>
        </p>
        <p className="muted small">
          Ref <span className="mono">{booking.reference}</span> · {booking.customer_name}
        </p>
      </div>
      {onCancel && booking.status === 'CONFIRMED' && !started && (
        <button className="btn btn-danger-outline" onClick={onCancel}>
          Cancel booking
        </button>
      )}
    </div>
  )
}
