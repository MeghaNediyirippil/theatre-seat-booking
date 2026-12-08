import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api } from '../api.js'
import { fmtDateTime, lastPhone, seatList } from '../format.js'
import { ErrorState, Spinner, StatusBadge } from '../components/common.jsx'
import { useToast } from '../components/Toast.jsx'
import Poster from '../components/Poster.jsx'

// Step 3: the seats are held; the user enters name + phone and confirms
// before the countdown runs out. The URL holds the booking id, so a page
// refresh keeps the checkout (and the same countdown).
export default function Checkout() {
  const { bookingId } = useParams()
  const [booking, setBooking] = useState(null)
  const [clockOffset, setClockOffset] = useState(0) // server time - local time
  const [error, setError] = useState(null)

  const load = useCallback(async () => {
    try {
      const b = await api.booking(bookingId)
      setClockOffset(new Date(b.server_time).getTime() - Date.now())
      setBooking(b)
      setError(null)
    } catch (e) {
      setError(e)
    }
  }, [bookingId])

  useEffect(() => {
    load()
  }, [load])

  if (error) return <ErrorState message={error.message} onRetry={error.status === 404 ? undefined : load} />
  if (!booking) return <Spinner />

  if (booking.status === 'CONFIRMED') return <Ticket booking={booking} />
  if (booking.status === 'HELD')
    return <HoldForm booking={booking} clockOffset={clockOffset} onChange={setBooking} />
  return <Ended booking={booking} />
}

function HoldForm({ booking, clockOffset, onChange }) {
  const navigate = useNavigate()
  const toast = useToast()
  const [name, setName] = useState('')
  const [phone, setPhone] = useState(lastPhone.get())
  const [fieldErrors, setFieldErrors] = useState({})
  const [busy, setBusy] = useState(false)
  const secondsLeft = useCountdown(booking.hold_expires_at, clockOffset)
  const expired = secondsLeft <= 0

  function validate() {
    const errs = {}
    if (name.trim().length < 2) errs.name = 'Please enter your name.'
    const digits = phone.replace(/\D/g, '')
    if (digits.length < 10) errs.phone = 'Please enter a 10-digit mobile number.'
    setFieldErrors(errs)
    return Object.keys(errs).length === 0
  }

  async function confirm(e) {
    e.preventDefault()
    if (busy || expired || !validate()) return
    setBusy(true)
    try {
      const b = await api.confirm(booking.id, name, phone)
      lastPhone.set(b.customer_phone)
      toast('Booking confirmed. Enjoy the show!', 'success')
      onChange(b)
    } catch (err) {
      if (err.code === 'VALIDATION_ERROR') {
        setFieldErrors({ form: err.message })
      } else {
        toast(err.message, 'error')
        // Expired / released / show started: reload to show the right screen.
        if (['HOLD_EXPIRED', 'HOLD_RELEASED', 'SHOW_STARTED', 'ALREADY_CONFIRMED'].includes(err.code)) {
          api.booking(booking.id).then(onChange).catch(() => {})
        }
      }
    } finally {
      setBusy(false)
    }
  }

  async function release() {
    setBusy(true)
    try {
      await api.cancel(booking.id)
      toast('Seats released.', 'info')
    } catch {
      // Already expired or released: nothing to undo.
    }
    navigate(`/shows/${booking.show.id}`)
  }

  if (expired) {
    return <Ended booking={{ ...booking, status: 'EXPIRED' }} />
  }

  const urgent = secondsLeft <= 60

  return (
    <div className="checkout">
      <div className={`timer ${urgent ? 'timer-urgent' : ''}`} role="timer">
        <span>Seats held for you</span>
        <strong>{formatSeconds(secondsLeft)}</strong>
      </div>

      <div className="checkout-grid">
        <BookingSummary booking={booking} />

        <form className="card form-card" onSubmit={confirm} noValidate>
          <h3>Your details</h3>
          <label className="field">
            <span>Full name</span>
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. Asha Rao"
              autoComplete="name"
              maxLength={100}
              aria-invalid={!!fieldErrors.name}
              autoFocus
            />
            {fieldErrors.name && <small className="field-error">{fieldErrors.name}</small>}
          </label>
          <label className="field">
            <span>Mobile number</span>
            <input
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              placeholder="e.g. 98765 43210"
              inputMode="tel"
              autoComplete="tel"
              maxLength={20}
              aria-invalid={!!fieldErrors.phone}
            />
            <small className="muted">You will use this number to find or cancel your booking.</small>
            {fieldErrors.phone && <small className="field-error">{fieldErrors.phone}</small>}
          </label>
          {fieldErrors.form && <div className="banner banner-error">{fieldErrors.form}</div>}
          <button className="btn btn-primary btn-block" disabled={busy}>
            {busy ? 'Confirming…' : `Confirm ${booking.seats.length} seat${booking.seats.length > 1 ? 's' : ''}`}
          </button>
          <button type="button" className="btn btn-ghost btn-block" onClick={release} disabled={busy}>
            Release seats and go back
          </button>
        </form>
      </div>
    </div>
  )
}

function BookingSummary({ booking }) {
  const { show } = booking
  return (
    <div className="card">
      <div className="summary-head">
        <Poster title={show.movie_name} url={show.poster_url} size="thumb" />
        <div>
          <p className="eyebrow">{show.theatre_name}</p>
          <h2 className="summary-title">{show.movie_name}</h2>
        </div>
      </div>
      <dl className="details">
        <dt>When</dt>
        <dd>{fmtDateTime(show.starts_at)}</dd>
        <dt>Where</dt>
        <dd>
          {show.theatre_name}, {show.theatre_location}
        </dd>
        <dt>Seats</dt>
        <dd>
          <div className="chips">
            {booking.seats.map((s) => (
              <span key={s.id} className="chip chip-static">
                {s.label}
              </span>
            ))}
          </div>
        </dd>
      </dl>
    </div>
  )
}

function Ticket({ booking }) {
  return (
    <div className="ticket-wrap">
      <div className="ticket">
        <div className="ticket-top">
          <Poster title={booking.show.movie_name} url={booking.show.poster_url} size="thumb" />
          <div>
            <p className="eyebrow">
              <span className="ticket-check">✓</span> Booking confirmed
            </p>
            <h2>{booking.show.movie_name}</h2>
          </div>
        </div>
        <dl className="details">
          <dt>Reference</dt>
          <dd className="mono">{booking.reference}</dd>
          <dt>When</dt>
          <dd>{fmtDateTime(booking.show.starts_at)}</dd>
          <dt>Where</dt>
          <dd>
            {booking.show.theatre_name}, {booking.show.theatre_location}
          </dd>
          <dt>Seats</dt>
          <dd>{seatList(booking.seats)}</dd>
          <dt>Name</dt>
          <dd>{booking.customer_name}</dd>
          <dt>Phone</dt>
          <dd>{booking.customer_phone}</dd>
        </dl>
        <div className="ticket-actions">
          <Link to={`/my-bookings?phone=${booking.customer_phone}`} className="btn btn-secondary">
            View my bookings
          </Link>
          <Link to="/" className="btn btn-primary">
            Book another show
          </Link>
        </div>
      </div>
    </div>
  )
}

function Ended({ booking }) {
  const messages = {
    EXPIRED: ['Your hold expired', 'The seats were held for 5 minutes and have now been released for others. You can pick seats again.'],
    CANCELLED: ['This booking was cancelled', 'The seats are available again.'],
  }
  const [title, text] = messages[booking.status] || ['Booking unavailable', '']
  return (
    <div className="empty-state">
      <StatusBadge status={booking.status} />
      <h2>{title}</h2>
      <p className="muted">{text}</p>
      <Link to={`/shows/${booking.show.id}`} className="btn btn-primary">
        Pick seats again
      </Link>
    </div>
  )
}

// Seconds left until `deadline`, ticking every second. clockOffset corrects
// for a user whose computer clock is wrong.
function useCountdown(deadline, clockOffset) {
  const calc = () => Math.max(0, Math.floor((new Date(deadline).getTime() - (Date.now() + clockOffset)) / 1000))
  const [left, setLeft] = useState(calc)
  useEffect(() => {
    setLeft(calc())
    const t = setInterval(() => setLeft(calc()), 1000)
    return () => clearInterval(t)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [deadline, clockOffset])
  return left
}

const formatSeconds = (s) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
