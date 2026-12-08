import { useEffect, useRef, useState } from 'react'

// A simple 4-digit PIN screen in front of the Admin page.
// This is a UI gate only (the brief allows an open admin page and has no
// authentication): it keeps customers from wandering into Admin by accident.
// It is NOT security: the PIN ships in the frontend bundle and the admin API
// itself is open. The demo PIN is 1234 (override with VITE_ADMIN_PIN at build time).
const ADMIN_PIN = import.meta.env.VITE_ADMIN_PIN || '1234'
const STORAGE_KEY = 'adminUnlocked'
const LENGTH = 4

export const lockAdmin = () => sessionStorage.removeItem(STORAGE_KEY)

export default function AdminGate({ children }) {
  // sessionStorage: stays unlocked while the tab is open, locked again in a new tab.
  const [unlocked, setUnlocked] = useState(() => sessionStorage.getItem(STORAGE_KEY) === 'yes')

  if (unlocked) return children(() => {
    lockAdmin()
    setUnlocked(false)
  })

  return (
    <PinPad
      onSuccess={() => {
        sessionStorage.setItem(STORAGE_KEY, 'yes')
        setUnlocked(true)
      }}
    />
  )
}

function PinPad({ onSuccess }) {
  const [digits, setDigits] = useState(Array(LENGTH).fill(''))
  const [error, setError] = useState('')
  const [shake, setShake] = useState(false)
  const [success, setSuccess] = useState(false)
  const inputs = useRef([])

  useEffect(() => inputs.current[0]?.focus(), [])

  function check(next) {
    const pin = next.join('')
    if (pin.length < LENGTH) return
    if (pin === ADMIN_PIN) {
      setSuccess(true)
      setTimeout(onSuccess, 450) // let the unlock animation play
    } else {
      setError('Incorrect PIN. Please try again.')
      setShake(true)
      setTimeout(() => {
        setShake(false)
        setDigits(Array(LENGTH).fill(''))
        inputs.current[0]?.focus()
      }, 450)
    }
  }

  function setDigit(index, value) {
    const next = [...digits]
    next[index] = value
    setDigits(next)
    setError('')
    return next
  }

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
    setError('')
    inputs.current[Math.min(i, LENGTH - 1)]?.focus()
    check(next)
  }

  function onKeyDown(index, e) {
    if (e.key === 'Backspace') {
      e.preventDefault()
      if (digits[index]) setDigit(index, '')
      else if (index > 0) {
        setDigit(index - 1, '')
        inputs.current[index - 1]?.focus()
      }
    } else if (e.key === 'ArrowLeft' && index > 0) {
      inputs.current[index - 1]?.focus()
    } else if (e.key === 'ArrowRight' && index < LENGTH - 1) {
      inputs.current[index + 1]?.focus()
    }
  }

  return (
    <div className="pin-wrap">
      <form className={`card pin-card ${shake ? 'pin-shake' : ''} ${success ? 'pin-success' : ''}`} onSubmit={(e) => e.preventDefault()}>
        <div className="pin-lock" aria-hidden>
          <svg viewBox="0 0 24 24" width="30" height="30" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
            <rect x="4" y="11" width="16" height="10" rx="2" />
            <path className="pin-shackle" d={success ? 'M8 11V7a4 4 0 0 1 7.5-2' : 'M8 11V7a4 4 0 0 1 8 0v4'} />
          </svg>
        </div>
        <p className="eyebrow">Admin area</p>
        <h2>Enter admin PIN</h2>
        <p className="muted">Enter the 4-digit PIN to manage shows.</p>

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
              aria-label={`Digit ${i + 1}`}
              aria-invalid={!!error}
              onChange={(e) => onChange(i, e)}
              onKeyDown={(e) => onKeyDown(i, e)}
              onFocus={(e) => e.target.select()}
            />
          ))}
        </div>

        <p className={`pin-message ${error ? 'is-error' : ''}`} role="alert">
          {success ? 'Unlocked' : error || ' '}
        </p>
        <p className="hint">Demo PIN: see README.</p>
      </form>
    </div>
  )
}
