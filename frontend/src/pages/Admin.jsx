import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api.js'
import { fmtDateTime, fmtDuration, fmtTime } from '../format.js'
import { ErrorState, Spinner } from '../components/common.jsx'
import { useToast } from '../components/Toast.jsx'
import Poster from '../components/Poster.jsx'

// Admin screen (open page, no login, as allowed by the brief): create shows
// for a theatre and see how each show is selling.
export default function Admin({ onLock }) {
  const toast = useToast()
  const [theatres, setTheatres] = useState(null)
  const [theatreId, setTheatreId] = useState(null)
  const [shows, setShows] = useState(null)
  const [error, setError] = useState('')

  const [form, setForm] = useState({ movie: '', date: todayISO(), time: '19:00', duration: 150, poster: '' })
  const [formError, setFormError] = useState('')
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    api
      .theatres()
      .then((list) => {
        setTheatres(list)
        setTheatreId(list[0]?.id ?? null)
      })
      .catch((e) => setError(e.message))
  }, [])

  const loadShows = useCallback(() => {
    if (!theatreId) return
    api.shows(theatreId, true).then(setShows).catch((e) => setError(e.message))
  }, [theatreId])

  useEffect(() => {
    setShows(null)
    loadShows()
  }, [loadShows])

  const set = (key) => (e) => setForm((f) => ({ ...f, [key]: e.target.value }))

  async function submit(e) {
    e.preventDefault()
    setFormError('')
    if (!form.movie.trim()) return setFormError('Please enter the movie name.')
    if (!form.date || !form.time) return setFormError('Please choose a date and start time.')
    // The admin types local time; send it as an absolute instant (UTC).
    const startsAt = new Date(`${form.date}T${form.time}`)
    if (startsAt <= new Date()) return setFormError('The start time must be in the future.')

    setSaving(true)
    try {
      const show = await api.createShow(theatreId, {
        movie_name: form.movie,
        starts_at: startsAt.toISOString(),
        duration_minutes: Number(form.duration),
        poster_url: form.poster.trim(),
      })
      toast(`Added "${show.movie_name}" on ${fmtDateTime(show.starts_at)}.`, 'success')
      setForm((f) => ({ ...f, movie: '', poster: '' }))
      loadShows()
    } catch (err) {
      const clash = err.details?.conflicting_show
      setFormError(
        clash
          ? `${err.message} It runs ${fmtDateTime(clash.starts_at)} – ${fmtTime(clash.ends_at)}.`
          : err.message,
      )
    } finally {
      setSaving(false)
    }
  }

  if (error) return <ErrorState message={error} />
  if (!theatres) return <Spinner />

  return (
    <>
      <div className="page-head">
        <div>
          <p className="eyebrow">Admin</p>
          <h1>Manage shows</h1>
        </div>
        <div className="page-head-actions">
          <label className="field inline">
            <span>Theatre</span>
            <select value={theatreId ?? ''} onChange={(e) => setTheatreId(Number(e.target.value))}>
              {theatres.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name} ({t.rows} rows × {t.seats_per_row})
                </option>
              ))}
            </select>
          </label>
          {onLock && (
            <button className="btn btn-secondary" onClick={onLock} title="Lock the admin area">
              🔒 Lock
            </button>
          )}
        </div>
      </div>

      <div className="admin-grid">
        <form className="card form-card" onSubmit={submit} noValidate>
          <h3>Add a show</h3>
          <label className="field">
            <span>Movie name</span>
            <input value={form.movie} onChange={set('movie')} maxLength={200} placeholder="e.g. Thudarum" />
          </label>
          <div className="field-row">
            <label className="field">
              <span>Date</span>
              <input type="date" value={form.date} min={todayISO()} onChange={set('date')} />
            </label>
            <label className="field">
              <span>Start time</span>
              <input type="time" value={form.time} onChange={set('time')} />
            </label>
          </div>
          <label className="field">
            <span>Duration (minutes)</span>
            <input type="number" min={30} max={300} step={5} value={form.duration} onChange={set('duration')} />
          </label>
          <label className="field">
            <span>Poster image URL (optional)</span>
            <input
              value={form.poster}
              onChange={set('poster')}
              maxLength={1000}
              placeholder="https://… or /posters/movie.jpg"
            />
            <small className="muted">Leave empty to reuse this movie's existing poster.</small>
          </label>
          {form.movie.trim() && (
            <div className="poster-preview">
              <Poster title={form.movie.trim()} url={form.poster.trim() || null} size="thumb" />
              <span className="muted small">Preview</span>
            </div>
          )}
          <p className="hint">
            Times are in your local timezone. Shows in the same theatre cannot overlap (one screen).
          </p>
          {formError && <div className="banner banner-error">{formError}</div>}
          <button className="btn btn-primary btn-block" disabled={saving}>
            {saving ? 'Saving…' : 'Add show'}
          </button>
        </form>

        <div className="card table-card">
          <h3>Schedule</h3>
          {!shows ? (
            <Spinner />
          ) : shows.length === 0 ? (
            <p className="muted">No shows yet for this theatre.</p>
          ) : (
            <div className="table-scroll">
              <table className="table">
                <thead>
                  <tr>
                    <th>When</th>
                    <th>Movie</th>
                    <th className="num">Booked</th>
                    <th className="num">On hold</th>
                    <th className="num">Free</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {shows.map((s) => (
                    <tr key={s.id} className={s.has_started ? 'row-muted' : ''}>
                      <td data-label="When">
                        {fmtDateTime(s.starts_at)}
                        <div className="muted small">{fmtDuration(s.duration_minutes)}</div>
                      </td>
                      <td data-label="Movie">
                        <Link to={`/shows/${s.id}`} className="table-movie">
                          <Poster title={s.movie_name} url={s.poster_url} size="mini" />
                          {s.movie_name}
                        </Link>
                      </td>
                      <td className="num" data-label="Booked">{s.booked_seats}</td>
                      <td className="num" data-label="On hold">{s.held_seats}</td>
                      <td className="num" data-label="Free">{s.available_seats}</td>
                      <td data-label="Status">{showState(s)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>
    </>
  )
}

function showState(s) {
  if (new Date(s.ends_at) <= Date.now()) return <span className="badge badge-expired">Ended</span>
  if (s.has_started) return <span className="badge badge-held">Running</span>
  if (s.available_seats === 0) return <span className="badge badge-cancelled">Sold out</span>
  return <span className="badge badge-confirmed">On sale</span>
}

function todayISO() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
