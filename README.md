# Marquee: Theatre Seat Booking

A small full-stack app for booking theatre seats: browse theatres and shows, pick seats on a live seat map, hold them for 5 minutes while checking out, confirm, then look up or cancel bookings by phone number. An admin page creates shows.

- **Backend:** Go 1.23 (standard library `net/http` + [pgx](https://github.com/jackc/pgx))
- **Frontend:** React 18 + Vite, plain CSS
- **Database:** PostgreSQL 16
- **Run:** Docker Compose (three services: `db`, `backend`, `frontend`)

Design choices, edge cases and known gaps are in **[DECISIONS.md](DECISIONS.md)**.

## Run it

Requirements: Docker with Docker Compose v2.

```bash
docker compose up --build
```

That is the only command. Postgres starts first. The backend waits for its healthcheck, then creates the tables (migrations) and seed data. Then the frontend starts.

| What | URL |
|---|---|
| **App** | http://localhost:5173 |
| **Admin screen** | http://localhost:5173/admin. Enter **any 4-digit PIN** (asked every time) |
| **API** | http://localhost:8080/api (e.g. http://localhost:8080/api/theatres) |
| **Health check** | http://localhost:8080/api/health |
| PostgreSQL | `localhost:5433`, user/password/db `theatre` |

To stop: `docker compose down`. To also wipe the database: `docker compose down -v`.

### Port already in use?

Every host port can be changed without editing any file:

```bash
FRONTEND_PORT=3000 BACKEND_PORT=8090 DB_PORT=5434 docker compose up --build
```

You can also copy `.env.example` to `.env` and edit it. All settings have working defaults in `docker-compose.yml`, so no `.env` is needed.

## Try it

The seed data has **3 Kerala theatres with different layouts** (10×10, 8×14, 6×8) showing new-release Malayalam films, for today and the next 3 days. The first show at each theatre already has some booked seats.

> Seed data is only inserted into an empty database. If you ran an older version before, reset it once with `docker compose down -v`.

### Movie posters

Every film shows a generated poster (title artwork in the theme colours) by default. To use real posters, drop images into [`frontend/public/posters/`](frontend/public/posters/README.md) using the file names listed there (e.g. `thudarum.jpg`), then run `docker compose up --build`. For shows created in Admin you can also paste any poster image URL. Later shows of the same movie reuse it automatically.

1. **Book:** open the app → pick a theatre → pick a show → click seats → *Continue to checkout* → enter name and phone → *Confirm*.
2. **My bookings:** use the phone number you booked with, or the demo number **`9876543210`**.
3. **Cancel:** on *My bookings*, *Cancel booking*. The seats become free again at once.
4. **Admin:** `/admin` → enter any 4 digits → pick a theatre → add a show. Try one that overlaps an existing show to see the rejection.
5. **Concurrency:** open the same show in two browser windows and pick the same seat in both. Click *Continue* in one, then in the other. The second gets a clear "seat just taken" message and the seat is highlighted. Seat maps also refresh every 5 seconds.
6. **Hold expiry:** to see expiry without waiting 5 minutes, start with `HOLD_DURATION_SECONDS=30 docker compose up --build`.

## Running the tests

The booking logic is tested against a real PostgreSQL (row locks and unique indexes are what make booking safe, so mocking the DB would test nothing useful). This includes tests with 30–40 goroutines racing for the same seats.

```bash
docker compose --profile test run --rm backend-tests
```

This starts `db` if needed and runs `go test ./...` in a container. Each test creates and drops its own temporary database, so your app data is not touched.

With Go installed locally, run them directly instead:

```bash
docker compose up -d db
cd backend
TEST_DATABASE_URL="postgres://theatre:theatre@localhost:5433/theatre?sslmode=disable" go test ./...
```

## Local development (without Docker for the app)

```bash
docker compose up -d db                       # database only
cd backend && DATABASE_URL="postgres://theatre:theatre@localhost:5433/theatre?sslmode=disable" go run ./cmd/server
cd frontend && npm install && npm run dev     # http://localhost:5173, proxies /api to :8080
```

## API

All responses are JSON. Errors always look like:

```json
{ "error": { "code": "SEATS_UNAVAILABLE", "message": "Sorry, these seats were just taken by someone else: E5. Please choose other seats.", "details": { "seats": ["E5"] } } }
```

| Method & path | Purpose | Success |
|---|---|---|
| `GET /api/theatres` | List theatres with layout and upcoming show count | 200 |
| `GET /api/theatres/{id}` | One theatre | 200 |
| `GET /api/theatres/{id}/shows[?include_past=true]` | Shows with live seat counts | 200 |
| `POST /api/theatres/{id}/shows` | **Admin:** create show `{movie_name, starts_at (RFC 3339), duration_minutes, poster_url?}` | 201 |
| `GET /api/shows/{id}` | Seat map: every seat with `available` / `held` / `booked` | 200 |
| `POST /api/shows/{id}/holds` | Hold seats for 5 min `{seat_ids: [..]}` → booking in `HELD` state | 201 |
| `GET /api/bookings/{id}` | One booking (status, seats, hold expiry) | 200 |
| `POST /api/bookings/{id}/confirm` | Confirm a hold `{name, phone}` | 200 |
| `POST /api/bookings/{id}/cancel` | Cancel a booking `{phone}`, or release a hold (no phone needed) | 200 |
| `GET /api/bookings?phone=…` | Look up bookings by phone | 200 |

Error status codes: `400` invalid input · `403` phone does not match · `404` not found · `409` seat taken / show overlap / already confirmed or cancelled · `410` hold expired · `422` show already started · `500` unexpected.

## Project layout

```
backend/
  cmd/server/main.go            wiring: config → DB → migrations → seed → HTTP server
  internal/db/                  connection retry + embedded SQL migrations
  internal/db/migrations/       001_init.sql (the whole schema)
  internal/booking/             core engine: hold, confirm, cancel, expiry (+ tests)
  internal/catalog/             theatres, shows, seat map, admin show creation
  internal/api/                 HTTP routes, JSON responses, error mapping
  internal/seed/                demo data
frontend/
  src/pages/                    Home, ShowPage (seat map), Checkout, MyBookings, Admin
  src/components/               SeatMap, Toast, shared bits
  src/api.js                    fetch wrapper with typed errors
  nginx.conf                    serves the build, proxies /api → backend
docker-compose.yml
```
