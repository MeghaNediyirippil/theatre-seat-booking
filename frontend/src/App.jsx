import { NavLink, Route, Routes, Link, useLocation } from 'react-router-dom'
import Home from './pages/Home.jsx'
import ShowPage from './pages/ShowPage.jsx'
import Checkout from './pages/Checkout.jsx'
import MyBookings from './pages/MyBookings.jsx'
import Admin from './pages/Admin.jsx'
import AdminGate from './components/AdminGate.jsx'

export default function App() {
  const location = useLocation()

  return (
    <div className="app">
      {/* Slow-drifting blurred glows behind everything (pure decoration). */}
      <div className="bg-glow bg-glow-1" aria-hidden />
      <div className="bg-glow bg-glow-2" aria-hidden />

      <header className="topbar">
        <div className="topbar-inner">
          <Link to="/" className="brand">
            <img src="/favicon.svg" alt="" width="30" height="30" />
            <span>Marquee</span>
          </Link>
          <nav className="nav">
            <NavLink to="/" end>
              Shows
            </NavLink>
            <NavLink to="/my-bookings">My bookings</NavLink>
            <NavLink to="/admin">Admin</NavLink>
          </nav>
        </div>
      </header>

      {/* Keyed by path, so every page change replays the entrance animation. */}
      <main className="container page-enter" key={location.pathname}>
        <Routes location={location}>
          <Route path="/" element={<Home />} />
          <Route path="/shows/:showId" element={<ShowPage />} />
          <Route path="/checkout/:bookingId" element={<Checkout />} />
          <Route path="/my-bookings" element={<MyBookings />} />
          <Route path="/admin" element={<AdminGate>{(lock) => <Admin onLock={lock} />}</AdminGate>} />
          <Route
            path="*"
            element={
              <div className="empty-state">
                <h2>Page not found</h2>
                <Link to="/" className="btn btn-primary">
                  Back to shows
                </Link>
              </div>
            }
          />
        </Routes>
      </main>

      <footer className="footer">
        <span>Marquee</span>
        <span className="muted">Malayalam new releases · Book in seconds</span>
      </footer>
    </div>
  )
}
