import { NavLink, Route, Routes, Link } from 'react-router-dom'
import Home from './pages/Home.jsx'
import ShowPage from './pages/ShowPage.jsx'
import Checkout from './pages/Checkout.jsx'
import MyBookings from './pages/MyBookings.jsx'
import Admin from './pages/Admin.jsx'

export default function App() {
  return (
    <div className="app">
      <header className="topbar">
        <div className="topbar-inner">
          <Link to="/" className="brand">
            <img src="/favicon.svg" alt="" width="28" height="28" />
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

      <main className="container">
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/shows/:showId" element={<ShowPage />} />
          <Route path="/checkout/:bookingId" element={<Checkout />} />
          <Route path="/my-bookings" element={<MyBookings />} />
          <Route path="/admin" element={<Admin />} />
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
    </div>
  )
}
