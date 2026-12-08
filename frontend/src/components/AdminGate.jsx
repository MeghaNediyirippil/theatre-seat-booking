import { useEffect, useRef, useState } from 'react'

// A 4-digit PIN screen in front of the Admin page.
// It is a dummy gate: ANY 4 digits unlock it, and it asks again every time
// Admin is opened (nothing is remembered). The brief allows an open admin
// page and has no authentication, so this only stops customers wandering
// into Admin by accident. It is not security, and the admin API stays open.
const LENGTH = 4

export default function AdminGate({ children }) {
  // Plain component state: leaving Admin unmounts this component, so the
  // next visit starts locked again.
  const [unlocked, setUnlocked] = useState(false)

  if (unlocked) return children(() => setUnlocked(false))
  return <PinPad onSuccess={() => setUnlocked(true)} />
}

function PinPad({ onSuccess }) {
  const [digits, setDigits] = useState(Array(LENGTH).fill(''))
  const [success, setSuccess] = useState(false)
  const inputs = useRef([])

  useEffect(() => inputs.current[0]?.focus(), [])

  function onChange(index, e) {
    const value = e.target.value.replace(/\D/g, '')
    if (!value) return
    // Typing or pasting several digits fills the following boxes too.
    const next = [...digits]
    let i = index
    for (const ch of value) {
      if (i >= LENGTH) break
      next[i++] = ch
    }
    setDigits(next)
    inputs.current[Math.min(i, LENGTH - 1)]?.focus()
    if (next.every(Boolean)) {
      setSuccess(true)
      setTimeout(onSuccess, 450) // let the unlock animation play
    }
  }

  function onKeyDown(index, e) {
    if (e.key === 'Backspace') {
      e.preventDefault()
      const next = [...digits]
      if (next[index]) {
        next[index] = ''
      } else if (index > 0) {
        next[index - 1] = ''
        inputs.current[index - 1]?.focus()
      }
      setDigits(next)
    } else if (e.key === 'ArrowLeft' && index > 0) {
      inputs.current[index - 1]?.focus()
    } else if (e.key === 'ArrowRight' && index < LENGTH - 1) {
      inputs.current[index + 1]?.focus()
    }
  }

  return (
    <div className="pin-wrap">
      <form className={`card pin-card ${success ? 'pin-success' : ''}`} onSubmit={(e) => e.preventDefault()}>
        <div className="pin-lock" aria-hidden>
          <svg viewBox="0 0 24 24" width="30" height="30" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
            <rect x="4" y="11" width="16" height="10" rx="2" />
            <path d={success ? 'M8 11V7a4 4 0 0 1 7.5-2' : 'M8 11V7a4 4 0 0 1 8 0v4'} />
          </svg>
        </div>
        <p className="eyebrow">Admin area</p>
        <h2>Enter admin PIN</h2>
        <p className="muted">Enter any 4-digit PIN to manage shows.</p>

        <div className="pin-inputs" role="group" aria-label="4-digit PIN">
          {digits.map((d, i) => (
            <input
              key={i}
              ref={(el) => (inputs.current[i] = el)}
              className={`pin-input ${d ? 'filled' : ''}`}
              type="password"
              inputMode="numeric"
              autoComplete="off"
              maxLength={LENGTH}
              value={d}
              disabled={success}
              aria-label={`Digit ${i + 1}`}
              onChange={(e) => onChange(i, e)}
              onKeyDown={(e) => onKeyDown(i, e)}
              onFocus={(e) => e.target.select()}
            />
          ))}
        </div>

        <p className="pin-message" role="status">
          {success ? 'Unlocked' : ' '}
        </p>
      </form>
    </div>
  )
}
