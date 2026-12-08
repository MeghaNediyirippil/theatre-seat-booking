import { useEffect, useState } from 'react'

// A movie poster. Shows the real image when `url` loads; otherwise (no URL,
// or the file is missing) draws a generated poster from the title, so the UI
// never shows a broken image.
export default function Poster({ title, url, size = 'md', className = '' }) {
  const [failed, setFailed] = useState(false)
  useEffect(() => setFailed(false), [url])

  const showImage = url && !failed
  return (
    <div className={`poster poster-${size} ${className}`} style={artVars(title)}>
      {showImage ? (
        <img src={url} alt={`${title} poster`} loading="lazy" onError={() => setFailed(true)} />
      ) : (
        <div className={`poster-art poster-variant-${variant(title)}`} aria-label={`${title} poster`} role="img">
          <span className="poster-lang">Malayalam</span>
          <span className="poster-title">{title}</span>
          <span className="poster-foot">In cinemas</span>
        </div>
      )}
    </div>
  )
}

// Stable per-title numbers, so a movie always gets the same artwork.
function hash(text) {
  let h = 0
  for (const ch of text) h = (h * 31 + ch.charCodeAt(0)) >>> 0
  return h
}

const variant = (title) => hash(title) % 3

function artVars(title) {
  const h = hash(title)
  // Stay inside the crimson / wine / rust range of the theme.
  const hue = [348, 356, 4, 12, 340][h % 5]
  return {
    '--poster-hue': hue,
    '--poster-angle': `${(h % 120) + 120}deg`,
  }
}
