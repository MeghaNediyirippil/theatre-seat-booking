import { useCallback, useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api } from '../api.js'
import { fmtDateTime, fmtDuration } from '../format.js'
import { ErrorState, Spinner } from '../components/common.jsx'
import SeatMap from '../components/SeatMap.jsx'
import Poster from '../components/Poster.jsx'
import { useToast } from '../components/Toast.jsx'

const MAX_SEATS = 10
const REFRESH_MS = 5000

// Step 2: the live seat map. It refreshes every few seconds so seats other
// people take show up, and drops them from this user's selection.
export default function ShowPage() {
  const { showId } = useParams()
  const navigate = useNavigate()
  const toast = useToast()

  const [data, setData] = useState(null)
  const [error, setError] = useState(null)
  const [selected, setSelected] = useState(new Map()) // seat id -> seat
  const [flash, setFlash] = useState(new Set())
  const [submitting, setSubmitting] = useState(false)
  const selectedRef = useRef(selected)
  selectedRef.current = selected

  const load = useCallback(async () => {
    try {
      const map = await api.seatMap(showId)
      setData(map)
      setError(null)
      dropUnavailable(map)
    } catch (e) {
      setError(e)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [showId])

  // If a seat in my selection was taken by someone else, unselect it and say so.
  function dropUnavailable(map) {
    const status = new Map(map.rows.flatMap((r) => r.seats.map((s) => [s.id, s.status])))
    const lost = [...selectedRef.current.values()].filter((s) => status.get(s.id) !== 'available')
    if (lost.length === 0) return
    removeSeats(lost.map((s) => s.id))
    flashSeats(lost.map((s) => s.id))
    toast(`Seat${lost.length > 1 ? 's' : ''} ${lost.map((s) => s.label).join(', ')} just got taken by someone else.`, 'error')
  }

  // Updates the ref right away too, so a reload in the same tick does not
  // see (and report) the removed seats again.
  function removeSeats(ids) {
    const next = new Map(selectedRef.current)
    ids.forEach((id) => next.delete(id))
    selectedRef.current = next
    setSelected(next)
  }

  function flashSeats(ids) {
    setFlash(new Set(ids))
    setTimeout(() => setFlash(new Set()), 2500)
  }

  useEffect(() => {
    load()
    const timer = setInterval(() => {
      if (document.visibilityState === 'visible') load()
    }, REFRESH_MS)
    return () => clearInterval(timer)
  }, [load])

  function toggle(seat) {
    setSelected((prev) => {
      const next = new Map(prev)
      if (next.has(seat.id)) {
        next.delete(seat.id)
      } else if (next.size >= MAX_SEATS) {
        toast(`You can book at most ${MAX_SEATS} seats in one booking.`, 'error')
        return prev
      } else {
        next.set(seat.id, { id: seat.id, label: seat.label })
      }
      return next
    })
  }

  async function checkout() {
    setSubmitting(true)
    try {
      const booking = await api.hold(showId, [...selected.keys()])
      navigate(`/checkout/${booking.id}`)
    } catch (e) {
      if (e.code === 'SEATS_UNAVAILABLE') {
        const taken = new Set(e.details?.seats || [])
        const takenIds = [...selected.values()].filter((s) => taken.has(s.label)).map((s) => s.id)
        removeSeats(takenIds)
        flashSeats(takenIds)
        await load()
      } else if (e.code === 'SHOW_STARTED') {
        await load()
      }
      toast(e.message, 'error')
    } finally {
      setSubmitting(false)
    }
  }

  if (error && !data) {
    return (
      <ErrorState
        message={error.status === 404 ? 'This show does not exist.' : error.message}
        onRetry={error.status === 404 ? undefined : load}
      />
    )
  }
  if (!data) return <Spinner label="Loading seat map…" />

  const { show, theatre, rows } = data
  const closed = show.has_started
  const seats = [...selected.values()].sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true }))

  return (
    <>
      <Link to={`/?theatre=${theatre.id}`} className="back-link">
        ← All shows at {theatre.name}
      </Link>

      <div className="show-header">
        <div className="show-header-main">
          <Poster title={show.movie_name} url={show.poster_url} size="md" className="poster-tilt" />
          <div>
            <p className="eyebrow">Malayalam · Now showing</p>
            <h1>{show.movie_name}</h1>
            <p className="muted">
              {theatre.name} · {theatre.location}
            </p>
          </div>
        </div>
        <div className="show-header-meta">
          <span className="pill">{fmtDateTime(show.starts_at)}</span>
          <span className="pill">{fmtDuration(show.duration_minutes)}</span>
          <span className="pill">{show.available_seats} seats free</span>
        </div>
      </div>

      {closed && (
        <div className="banner banner-error">This show has already started, so booking is closed.</div>
      )}

      <div className="booking-layout">
        <div className="card seatmap-card">
          <SeatMap rows={rows} selected={selected} flash={flash} disabled={closed || submitting} onToggle={toggle} />
        </div>

        <aside className="card summary-card">
          <h3>Your selection</h3>
          {seats.length === 0 ? (
            <p className="muted">Tap the free seats you want. You can pick up to {MAX_SEATS}.</p>
          ) : (
            <>
              <div className="chips">
                {seats.map((s) => (
                  <button key={s.id} className="chip" onClick={() => toggle(s)} title="Remove">
                    {s.label} <span aria-hidden>×</span>
                  </button>
                ))}
              </div>
              <p className="summary-count">
                {seats.length} seat{seats.length > 1 ? 's' : ''} selected
              </p>
            </>
          )}
          <button
            className="btn btn-primary btn-block"
            disabled={seats.length === 0 || closed || submitting}
            onClick={checkout}
          >
            {submitting ? 'Holding seats…' : (<>Continue<span className="hide-sm"> to checkout</span></>)}
          </button>
          {seats.length > 0 && (
            <button className="btn btn-ghost btn-block" onClick={() => setSelected(new Map())} disabled={submitting}>
              Clear selection
            </button>
          )}
          <p className="hint">Seats are held for you for 5 minutes while you check out.</p>
        </aside>
      </div>
    </>
  )
}
