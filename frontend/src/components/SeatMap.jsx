// The seat grid. Purely presentational: the parent owns the selection.
// `flash` is a set of seat ids to highlight briefly (seats someone else just took).

export default function SeatMap({ rows, selected, flash, disabled, onToggle }) {
  const maxSeats = Math.max(...rows.map((r) => r.seats.length))
  const aisleAfter = maxSeats >= 8 ? Math.ceil(maxSeats / 2) : null

  return (
    <div className="seatmap-scroll">
      {/* --cols lets the CSS size each seat so the widest row fits the screen */}
      <div className="seatmap" style={{ '--cols': maxSeats }}>
        <div className="screen">
          <div className="screen-curve" />
          <span>SCREEN</span>
        </div>

        {rows.map((row, rowIndex) => (
          <div className="seat-row" key={row.label} style={{ "--i": rowIndex }}>
            <span className="row-label">{row.label}</span>
            {row.seats.map((seat) => {
              const isSelected = selected.has(seat.id)
              const state = isSelected ? 'selected' : seat.status
              const clickable = !disabled && (seat.status === 'available' || isSelected)
              return (
                <span key={seat.id} className="seat-slot">
                  <button
                    type="button"
                    className={`seat seat-${state} ${flash.has(seat.id) ? 'seat-flash' : ''}`}
                    disabled={!clickable}
                    onClick={() => onToggle(seat)}
                    aria-pressed={isSelected}
                    aria-label={`Seat ${seat.label}, ${state}`}
                    title={`${seat.label} · ${STATE_LABEL[state]}`}
                  >
                    {seat.number}
                  </button>
                  {aisleAfter === seat.number && <span className="aisle" />}
                </span>
              )
            })}
            <span className="row-label">{row.label}</span>
          </div>
        ))}

        <div className="legend">
          <Legend state="available" />
          <Legend state="selected" />
          <Legend state="held" />
          <Legend state="booked" />
        </div>
      </div>
    </div>
  )
}

const STATE_LABEL = {
  available: 'Available',
  selected: 'Your selection',
  held: 'On hold (someone is checking out)',
  booked: 'Booked',
}

function Legend({ state }) {
  return (
    <span className="legend-item">
      <span className={`seat seat-${state} seat-mini`} />
      {state === 'held' ? 'On hold' : STATE_LABEL[state]}
    </span>
  )
}
