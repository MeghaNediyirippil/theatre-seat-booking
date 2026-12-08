# Decisions

This file covers (a) questions and assumptions, (b) the database schema, (c) edge cases and concurrency, (d) what is incomplete, and (e) how AI was used.

---

## (a) Questions I had and the assumptions I made

| Question | Assumption |
|---|---|
| The brief says an admin sets "movie name, date and start time". Do shows have an end time? | **Yes, the admin also gives a duration** (default 150 min). Without an end time you cannot stop two shows overlapping on a theatre's single screen, and that is an obvious mistake to prevent. |
| When must the customer give name and phone: when picking seats, or at checkout? | **At confirm time.** A hold is anonymous. Its secret is the booking's UUID, which only the holder's browser knows. This keeps seat picking fast and fits the "go to checkout" flow in the bonus. |
| What phone formats are valid? | **Indian 10-digit mobile numbers** starting with 6–9. `+91`, a leading `0`, spaces, dashes and brackets are accepted and **normalised to 10 digits**, so "+91 98765-43210" and "9876543210" find the same bookings. |
| How many seats can one booking have? | **At most 10.** This stops one person locking a whole hall. It is a single constant (`MaxSeatsPerBooking`). |
| Until when can you book or cancel? | **Until the show's start time.** After that the seat map is read-only and cancellation is refused. |
| Can a booking be partially cancelled (1 of 3 seats)? | **No.** A booking is cancelled as a whole. Partial cancellation is in "more time" below. |
| If a hold has expired but nobody took the seats yet, may the user still confirm? | **No, an expired hold is expired.** The rule is simple and predictable. The UI sends the user back to the seat map, where the seats are usually still free. |
| Must the seat map update live? | Polling every 5 seconds was judged enough. Holds and the server-side checks make correctness independent of how fresh the map is. |
| Time zones? | All times are stored as `TIMESTAMPTZ` (an absolute instant) and shown in the **browser's local time**. The admin enters local time and the browser converts it to UTC. Seed times use `Asia/Kolkata` (configurable). |
| How should Admin be protected, given "no authentication"? | A **dummy 4-digit PIN screen** in front of the Admin page: any 4 digits unlock it, and it is asked every time Admin is opened. It only stops customers opening Admin by accident. It is not security (nothing is checked and the admin API is open), as the brief allows. Real protection would be a login with a server-checked session. |
| Can the admin edit or delete shows, or create theatres? | Not in scope. Theatres and layouts come from seed data, and the admin only creates shows. A booked show cannot simply be deleted without a refund/notification story, which is out of scope. |
| Should holds show as "taken" to other users? | **Yes.** Held seats are drawn differently ("on hold") and cannot be selected. Otherwise users would keep picking seats that fail at checkout. |

## (b) Database schema

```
theatres (id, name UNIQUE, location)
   │ 1
   │ n
seats    (id, theatre_id → theatres, row_label, seat_number)        UNIQUE (theatre_id, row_label, seat_number)
   │
shows    (id, theatre_id → theatres, movie_name, starts_at, ends_at, duration_minutes)
          EXCLUDE (theatre_id =, tstzrange(starts_at, ends_at) &&)   ← no overlapping shows on one screen
   │ 1
   │ n
bookings (id UUID, show_id → shows, status, customer_name, customer_phone,
          hold_expires_at, created_at, confirmed_at, cancelled_at)
          status ∈ HELD | CONFIRMED | CANCELLED | EXPIRED
   │ 1
   │ n
booking_seats (booking_id → bookings, show_id → shows, seat_id → seats, is_active)
          PRIMARY KEY (booking_id, seat_id)
          UNIQUE (show_id, seat_id) WHERE is_active                   ← the double-booking guarantee
```

Why this shape:

- **One row per physical seat (`seats`)** instead of `rows × cols` numbers on the theatre. Different layouts are just different rows. Bookings point to real seat ids that foreign keys check, and later gaps, aisles or seat types would only need extra columns.
- **The layout belongs to the theatre**, because each theatre has exactly one screen. A separate `screens` table would add a join for a case the brief rules out.
- **A hold is a booking in state `HELD`**, not a separate table. Hold → confirm is then a status change on one row, and the double-booking rule below covers held and confirmed seats the same way. `hold_expires_at` is only set while `HELD` (checked by a `CHECK` constraint).
- **`booking_seats.is_active` plus a partial unique index** is the heart of the design. `UNIQUE (show_id, seat_id) WHERE is_active` means **the database itself refuses to store two live bookings for the same seat of the same show**, whatever the application code does. Cancelling or expiring a booking sets `is_active = false`. The seat is free again, but the history stays (who had it, when it was cancelled). `show_id` is copied into `booking_seats` (it is also on `bookings`) only so this index can exist. An index cannot span two tables.
- **Booking ids are UUIDs** (`gen_random_uuid()`) because, without login, the id is what lets you confirm or release a hold. Sequential ids would let anyone guess other people's holds. Customers see a short **reference** (first 8 hex characters).
- **Exclusion constraint on shows** (needs the `btree_gist` extension): overlapping shows in the same theatre are rejected by Postgres, not only by an application-level check that two admins could race past.
- **Posters (`shows.poster_url`, migration 002)** are an optional URL or site path. I kept them on `shows` rather than adding a `movies` table, to keep the change small. To avoid re-entering a poster for every show, creating a show without a poster copies the newest poster of the same movie name. The clean version would be a `movies (id, title, poster_url, language, runtime)` table with `shows.movie_id`. That is the first refactor I'd do with more time. Only `http(s)://` URLs and `/paths` are accepted, so a `javascript:` or `data:` URL cannot be injected. If an image is missing or fails to load, the UI draws a generated poster from the title.
- **Constraints as documentation:** `CHECK`s on status values, positive seat numbers, `ends_at > starts_at`, "a confirmed booking has a name and phone", and a non-empty movie name.
- **Indexes** match the queries: `shows (theatre_id, starts_at)` for listing shows, `bookings (customer_phone)` for "my bookings", `bookings (show_id)`, a partial index on `hold_expires_at WHERE status = 'HELD'` for the expiry sweep, and the partial unique index, which also serves the seat map lookup.
- **Migrations** are plain SQL files embedded in the Go binary and applied at startup, in order, in a transaction, under a Postgres advisory lock (safe if two backends start at once). They are recorded in `schema_migrations`.

## (c) Edge cases and how each is handled

### Concurrency (the core requirement)

**Two (or 1,000) users try to book the same seat at the same time.** Two layers protect this:

1. **Serialise per show.** `Hold()` starts a transaction with `SELECT … FROM shows WHERE id = $1 FOR UPDATE`. Every hold for the same show queues on that row lock, so the "are these seats free? → insert" sequence runs one at a time per show. Holds for *different* shows run in parallel. For a theatre-sized seat map (≤ a few hundred seats) this is simple and fast, and it makes check-then-insert correct.
2. **Database guarantee.** Even if (1) had a bug, the partial unique index `booking_seats_one_active_per_seat` would make the second insert fail. That error (`23505`) is mapped to the same friendly 409.

The loser gets **409 `SEATS_UNAVAILABLE`** with the exact seats that were taken (`details.seats`). The UI removes those seats from the selection, flashes them red and reloads the map. A booking is **all-or-nothing**: if 1 of 3 seats is taken, none are held.

Proven by tests: `TestConcurrentHoldsForSameSeat` (30 goroutines, one seat → exactly 1 winner, 29 conflicts) and `TestConcurrentOverlappingSelectionsNeverDoubleBook` (40 goroutines with random overlapping multi-seat picks → no seat active twice, no partial bookings).

**Confirm and cancel race on the same booking** (e.g. double click, two tabs). Both lock the booking row (`SELECT … FOR UPDATE OF b`) and re-check the status inside the transaction, so they cannot interleave.

**Expiry sweeper vs. a user confirming at the last second.** The sweeper uses `FOR UPDATE SKIP LOCKED`, so it skips a hold that a request is working on, instead of waiting or deadlocking. Confirm itself checks `hold_expires_at <= now()` under its row lock.

**Clock skew.** Every time comparison uses the database's `now()`, never the app server's or browser's clock. The checkout countdown is corrected by the offset between the browser clock and `server_time` from the API.

### Booking flow edge cases

| Edge case | Handling | Response |
|---|---|---|
| No seats selected | Rejected before touching the DB; button disabled in UI | 400 |
| More than 10 seats | Rejected; UI stops at 10 with a toast | 400 |
| Same seat twice in one request | Rejected | 400 |
| Seat id from another theatre / non-existent seat | Rejected (seat must belong to the show's theatre) | 400 |
| Show does not exist | | 404 |
| Seat already booked or held by someone else | Lists the exact seats; UI unselects + highlights them | 409 `SEATS_UNAVAILABLE` |
| Seat map is stale (someone took my selected seat) | Map refreshes every 5 s; seats that are taken are removed from my selection with a message | — |
| Show already started | Hold, confirm and cancel all refused; seat map shows "booking closed" | 422 `SHOW_STARTED` |
| Hold expired before confirm | Refused; UI countdown shows the "hold expired" screen and offers "pick seats again" | 410 `HOLD_EXPIRED` |
| Expired hold's seats | Free **immediately**: seat-map reads treat expired holds as available, and a new hold on the show expires stale holds in the same transaction. A background sweeper (every 15 s) tidies up the rest. | — |
| User leaves checkout | "Release seats and go back" frees them at once; otherwise they free when the hold expires | 200 |
| Confirm clicked twice / request retried | Idempotent: same phone → returns the confirmed booking again | 200 |
| Confirm a booking already confirmed by a different phone | | 409 `ALREADY_CONFIRMED` |
| Confirm a hold that was released | | 409 `HOLD_RELEASED` |
| Page refresh during checkout | The booking id is in the URL; the page reloads the hold with the same countdown | — |
| Invalid name (empty / 1 char / > 100) | Trimmed and validated server-side (and in the UI) | 400 |
| Invalid phone | Normalised and validated (see assumptions) | 400 |
| Cancel with the wrong phone number | Refused | 403 `PHONE_MISMATCH` |
| Cancel twice | | 409 `ALREADY_CANCELLED` |
| Cancel after show started | | 422 `SHOW_STARTED` |
| Malformed booking id in URL | Validated as UUID before querying | 404 |
| Malformed JSON / huge body | Rejected (64 KiB limit) | 400 |
| Backend unreachable | Frontend shows "Cannot reach the server" with Retry | — |
| Sold-out show | Shown as "Sold out" and not clickable | — |

### Admin edge cases

| Edge case | Handling | Response |
|---|---|---|
| Show overlaps another in the same theatre | Rejected by the exclusion constraint; message names the clashing show and its times | 409 `SHOW_OVERLAP` |
| Two admins create overlapping shows at the same moment | Still only one succeeds: the DB constraint is atomic | 409 |
| Start time in the past / > 1 year ahead | Rejected | 400 |
| Empty movie name, duration outside 30–300 min, bad date | Rejected | 400 |
| Theatre does not exist | | 404 |

### Startup edge cases

- **DB not ready:** Compose waits on the Postgres healthcheck (`depends_on: condition: service_healthy`), and the backend also retries connecting for ~60 s.
- **Two backends starting at once:** migrations and seeding take Postgres advisory locks.
- **Restarting days later:** seeding adds fresh shows whenever no upcoming show exists, so the app is never empty.

## (d) What is incomplete, known issues, and what I would do with more time

Being honest about the gaps:

- **No authentication (by design of the brief).** As a result, anyone who knows a phone number can see and cancel that number's bookings. With more time I'd verify the phone with an OTP before showing or cancelling bookings.
- **No abuse protection on holds.** A script could keep holding and releasing seats to block a show. Fixes: rate-limit holds per IP/device and cap active holds per client.
- **Live updates are polling (5 s),** not WebSockets/SSE. Correctness does not depend on it (the server re-checks everything), but a user can still click a seat that was taken 3 seconds ago and get the "just taken" message. Server-Sent Events per show would fix this.
- **Per-show lock.** All holds for one show queue on the show row. For a theatre this is fine (each hold takes milliseconds). For a stadium-scale on-sale I would lock only the requested seat rows instead, or put a queue in front.
- **Admin is minimal:** shows cannot be edited or deleted, and theatres/layouts cannot be created from the UI (seeded only). The admin also does not see who booked.
- **No partial cancellation** (cancel 1 of 3 seats).
- **Posters are static files** in `frontend/public/posters/` (official promotional posters, used for this demo only). They belong to the films' producers. A real product would load them from a licensed source or a CDN managed by the admin.
- **Poster data is per show, not per movie** (see schema section). Renaming a movie or changing its poster means updating every show of it.
- **The "5 minutes" in UI text is hard-coded.** If `HOLD_DURATION_SECONDS` is changed, the countdown (which uses the real expiry) is correct, but two help texts still say 5 minutes.
- **Seat layout is a plain grid.** No gaps, wheelchair spaces or seat categories. The frontend just draws an aisle in the middle of wide rows.
- **Tests cover the booking engine** (unit + DB integration + concurrency) but not the HTTP handlers, the catalog/admin service, or the frontend. Next I'd add handler tests with `httptest` and a Playwright test for the two-browser race.
- **No pagination** on "my bookings" or the admin schedule (fine at this data size).
- Times are shown in the browser's timezone. A user booking a theatre in another timezone would see their own local time, not the theatre's.

## (e) How I used AI

I used **Claude (Claude Code)** as a pair programmer for this project: to scaffold the Go packages, React pages and Docker setup, and to draft parts of the documentation. I reviewed the generated code, ran it, and tested every flow myself. I can explain every part of it.

Things the AI got wrong, and how they were fixed:

1. **A crash path when reading bookings.** The first version of `scanBooking` built the short reference with `b.ID[:8]` *before* checking the scan error. On a failed scan the ID is an empty string, and slicing it panics. Fixed by returning the error first.
2. **A duplicate "seat taken" toast on the seat map.** After a 409 at checkout, the code removed the taken seats with `setSelected(...)` and immediately reloaded the map. The reload read the selection from a ref that React had not updated yet, saw the same seats again, and showed a second toast. Fixed with a `removeSeats` helper that updates the ref synchronously as well as the state.
3. **A hard-coded duration in an API message.** The hold-expired error said "Your 5-minute hold has expired" although the duration is configurable (`HOLD_DURATION_SECONDS`). Changed to a neutral message.
4. **Default database port clashed.** The compose file first published Postgres on host port 5432, which was already in use on my machine (and often is on reviewers' machines, if they run a local Postgres). Moved the default to 5433. The app itself talks to the DB over the internal Docker network, so nothing else changed.

<!-- TODO (before submitting): add your own notes here in your own words, e.g. something you changed after reviewing, or a decision you disagreed with. -->
