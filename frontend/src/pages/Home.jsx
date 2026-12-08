import { useCallback, useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api } from '../api.js'
import { dayLabel, fmtDuration, fmtTime } from '../format.js'
import { ErrorState, Spinner } from '../components/common.jsx'
import Poster from '../components/Poster.jsx'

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
  const movies = uniqueMovies(shows || [])

  return (
    <>
      <section className="hero">
        <div className="hero-bg-word" aria-hidden>
          Cinema
        </div>
        <div className="hero-content">
          <p className="hero-kicker">
            <span>Malayalam</span>
            <span>New</span>
            <span>Releases</span>
          </p>
          <h1 className="hero-title">
            Now <em>Showing</em>
          </h1>
          <p className="hero-sub">Pick a theatre, choose a show and grab your seats on the live seat map.</p>
        </div>
        {movies.length > 0 && <PosterMarquee movies={movies} />}
      </section>

      <div className="theatre-tabs" role="tablist">
        {theatres.map((t, i) => (
          <button
            key={t.id}
            role="tab"
            aria-selected={t.id === selectedId}
            className={`theatre-card stagger ${t.id === selectedId ? 'active' : ''}`}
            style={{ '--i': i }}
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
          <h2 className="section-title">
            Shows at <span className="script">{selected.name}</span>
          </h2>
          {!shows && <Spinner label="Loading shows…" />}
          {shows && shows.length === 0 && (
            <div className="empty-state">
              <p>No upcoming shows at this theatre yet.</p>
              <Link to="/admin" className="btn btn-secondary">
                Add one in Admin
              </Link>
            </div>
          )}
          {/* key on theatre id: switching theatre replays the card animation */}
          <div key={selectedId}>
            {byDay.map(([day, list]) => (
              <div key={day} className="day-group">
                <h3 className="day-label">{day}</h3>
                <div className="show-grid">
                  {list.map((s, i) => (
                    <ShowCard key={s.id} show={s} index={i} />
                  ))}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}
    </>
  )
}

// An endless, slowly scrolling strip of posters. The list is rendered twice
// so the CSS animation can loop without a visible jump.
function PosterMarquee({ movies }) {
  const strip = movies.length < 6 ? [...movies, ...movies, ...movies] : movies
  return (
    <div className="marquee" aria-hidden>
      <div className="marquee-track">
        {[...strip, ...strip].map((m, i) => (
          <Poster key={i} title={m.movie_name} url={m.poster_url} size="sm" className="marquee-poster" />
        ))}
      </div>
    </div>
  )
}

function ShowCard({ show, index }) {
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
      <Poster title={show.movie_name} url={show.poster_url} size="thumb" />
      <div className="show-info">
        <div className="show-time">{fmtTime(show.starts_at)}</div>
        <div className="show-movie">{show.movie_name}</div>
        <div className="show-meta">{fmtDuration(show.duration_minutes)} · Malayalam</div>
        <div className={`availability availability-${level}`}>
          <div className="availability-bar">
            <div style={{ width: `${Math.max(0, 1 - pctLeft) * 100}%` }} />
          </div>
          <span>{label}</span>
        </div>
      </div>
    </>
  )

  const style = { '--i': index }
  return soldOut ? (
    <div className="show-card stagger disabled" style={style} aria-disabled="true">
      {body}
    </div>
  ) : (
    <Link to={`/shows/${show.id}`} className="show-card stagger" style={style}>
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

function uniqueMovies(shows) {
  const seen = new Map()
  for (const s of shows) if (!seen.has(s.movie_name)) seen.set(s.movie_name, s)
  return [...seen.values()]
}
