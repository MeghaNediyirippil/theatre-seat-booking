import { useCallback, useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api } from '../api.js'
import { dayLabel, fmtDuration, fmtTime } from '../format.js'
import { ErrorState, Spinner } from '../components/common.jsx'

// Step 1 of booking: pick a theatre, then one of its upcoming shows.
export default function Home() {
  const [params, setParams] = useSearchParams()
  const [theatres, setTheatres] = useState(null)
  const [shows, setShows] = useState(null)
  const [error, setError] = useState('')

  const selectedId = Number(params.get('theatre')) || theatres?.[0]?.id

  const loadTheatres = useCallback(() => {
    setError('')
    api.theatres().then(setTheatres).catch((e) => setError(e.message))
  }, [])

  useEffect(loadTheatres, [loadTheatres])

  useEffect(() => {
    if (!selectedId) return
    setShows(null)
    api.shows(selectedId).then(setShows).catch((e) => setError(e.message))
  }, [selectedId])

  if (error) return <ErrorState message={error} onRetry={loadTheatres} />
  if (!theatres) return <Spinner />

  const selected = theatres.find((t) => t.id === selectedId)
  const byDay = groupByDay(shows || [])

  return (
    <>
      <section className="hero">
        <h1>Pick a theatre, grab your seats.</h1>
        <p className="muted">Choose a theatre and a show to see the live seat map.</p>
      </section>

      <div className="theatre-tabs" role="tablist">
        {theatres.map((t) => (
          <button
            key={t.id}
            role="tab"
            aria-selected={t.id === selectedId}
            className={`theatre-card ${t.id === selectedId ? 'active' : ''}`}
            onClick={() => setParams({ theatre: t.id })}
          >
            <span className="theatre-name">{t.name}</span>
            <span className="theatre-loc">{t.location}</span>
            <span className="theatre-meta">
              {t.total_seats} seats · {t.upcoming_shows} upcoming show{t.upcoming_shows === 1 ? '' : 's'}
            </span>
          </button>
        ))}
      </div>

      {selected && (
        <section>
          <h2 className="section-title">Shows at {selected.name}</h2>
          {!shows && <Spinner label="Loading shows…" />}
          {shows && shows.length === 0 && (
            <div className="empty-state">
              <p>No upcoming shows at this theatre yet.</p>
              <Link to="/admin" className="btn btn-secondary">
                Add one in Admin
              </Link>
            </div>
          )}
          {byDay.map(([day, list]) => (
            <div key={day} className="day-group">
              <h3 className="day-label">{day}</h3>
              <div className="show-grid">
                {list.map((s) => (
                  <ShowCard key={s.id} show={s} />
                ))}
              </div>
            </div>
          ))}
        </section>
      )}
    </>
  )
}

function ShowCard({ show }) {
  const soldOut = show.available_seats <= 0
  const pctLeft = show.available_seats / show.total_seats
  const level = soldOut ? 'none' : pctLeft < 0.2 ? 'low' : 'ok'
  const label = soldOut
    ? 'Sold out'
    : pctLeft < 0.2
      ? `Filling fast · ${show.available_seats} left`
      : `${show.available_seats} of ${show.total_seats} seats left`

  const body = (
    <>
      <div className="show-time">{fmtTime(show.starts_at)}</div>
      <div className="show-movie">{show.movie_name}</div>
      <div className="show-meta">{fmtDuration(show.duration_minutes)}</div>
      <div className={`availability availability-${level}`}>
        <div className="availability-bar">
          <div style={{ width: `${Math.max(0, 1 - pctLeft) * 100}%` }} />
        </div>
        <span>{label}</span>
      </div>
    </>
  )

  return soldOut ? (
    <div className="show-card disabled" aria-disabled="true">
      {body}
    </div>
  ) : (
    <Link to={`/shows/${show.id}`} className="show-card">
      {body}
    </Link>
  )
}

function groupByDay(shows) {
  const groups = new Map()
  for (const s of shows) {
    const key = dayLabel(s.starts_at)
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key).push(s)
  }
  return [...groups.entries()]
}
