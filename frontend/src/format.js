// Dates come from the API in UTC (ISO 8601) and are shown in the user's local time.

export const fmtDay = (iso) =>
  new Date(iso).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' })

export const fmtTime = (iso) =>
  new Date(iso).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })

export const fmtDateTime = (iso) => `${fmtDay(iso)}, ${fmtTime(iso)}`

export const fmtDuration = (minutes) => {
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  return h ? `${h}h${m ? ` ${m}m` : ''}` : `${m}m`
}

// "Today", "Tomorrow" or the date, for grouping shows by day.
export function dayLabel(iso) {
  const d = new Date(iso)
  const today = new Date()
  const tomorrow = new Date()
  tomorrow.setDate(today.getDate() + 1)
  if (d.toDateString() === today.toDateString()) return 'Today'
  if (d.toDateString() === tomorrow.toDateString()) return 'Tomorrow'
  return d.toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long' })
}

export const seatList = (seats) => seats.map((s) => s.label).join(', ')

// Remember the last phone used so "My bookings" can be pre-filled.
export const lastPhone = {
  get: () => localStorage.getItem('lastPhone') || '',
  set: (p) => localStorage.setItem('lastPhone', p),
}
