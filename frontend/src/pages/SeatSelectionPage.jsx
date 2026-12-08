import { useEffect, useState } from 'react';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { createBooking, getShowSeats } from '../api/client';
import { useAuth } from '../context/AuthContext';

export default function SeatSelectionPage() {
  const { id: showId } = useParams();
  const location = useLocation();
  const navigate = useNavigate();
  const { user } = useAuth();

  const movie = location.state?.movie;
  const show = location.state?.show;

  const [seats, setSeats] = useState([]);
  const [selectedIds, setSelectedIds] = useState([]);
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  async function loadSeats() {
    setLoading(true);
    try {
      const res = await getShowSeats(showId);
      setSeats(res.seats || []);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    loadSeats();
  }, [showId]);

  function toggleSeat(seat) {
    if (seat.status !== 'available') return;
    setSelectedIds((prev) =>
      prev.includes(seat.seat_id)
        ? prev.filter((id) => id !== seat.seat_id)
        : [...prev, seat.seat_id]
    );
  }

  const selectedSeats = seats.filter((s) => selectedIds.includes(s.seat_id));
  const totalAmount = selectedSeats.reduce((sum, s) => sum + s.price, 0);

  async function handleProceed() {
    if (!user) {
      navigate('/auth');
      return;
    }
    if (user.role !== 'CUSTOMER') {
      setError('Only CUSTOMER accounts can book tickets.');
      return;
    }

    setError('');
    setSubmitting(true);
    try {
      const booking = await createBooking(showId, selectedIds);
      navigate(`/bookings/${booking.id}`, { state: { booking, movie, show, selectedSeats } });
    } catch (err) {
      setError(err.message);
      setSelectedIds([]);
      await loadSeats();
    } finally {
      setSubmitting(false);
    }
  }

  // Group seats by row_label preserving the ordered API output
  const rowsMap = new Map();
  seats.forEach((seat) => {
    if (!rowsMap.has(seat.row_label)) {
      rowsMap.set(seat.row_label, []);
    }
    rowsMap.get(seat.row_label).push(seat);
  });
  const seatRows = Array.from(rowsMap.entries());

  return (
    <div className="flex-1 flex flex-col pb-28">
      <main className="flex-1 max-w-6xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col gap-8">
        {/* Show Context Header */}
        <section className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 bg-surface-container border border-outline-variant rounded-md p-5">
          <div className="flex flex-col gap-1">
            <h1 className="font-headline text-headline-md text-on-surface">
              {movie?.title || 'Select Your Seats'}
            </h1>
            <p className="font-body text-body-md text-on-surface-variant tabular-nums">
              {show
                ? `${show.theatre_name}, ${show.city} · ${show.screen_name} · ${new Date(show.start_time).toLocaleString()}`
                : `Show ID: ${showId}`}
            </p>
          </div>
          <Link
            to={movie ? `/movies/${movie.id}/shows` : '/'}
            className="inline-flex items-center gap-1.5 text-on-surface-variant hover:text-on-surface font-label text-label-md transition-colors duration-state-change"
          >
            <span className="material-symbols-outlined text-body-lg" aria-hidden="true">arrow_back</span>
            <span>Change Showtime</span>
          </Link>
        </section>

        {/* Seat Legend */}
        <section aria-label="Seat legend" className="flex flex-wrap items-center justify-center gap-6 bg-surface-container border border-outline-variant rounded-md px-5 py-3.5">
          <div className="flex items-center gap-2">
            <span className="w-5 h-5 rounded-sm border-2 border-success bg-surface inline-block" />
            <span className="font-label text-label-md text-on-surface">Available</span>
          </div>
          <div className="flex items-center gap-2">
            <span className="w-5 h-5 rounded-sm bg-primary border border-primary inline-block" />
            <span className="font-label text-label-md text-on-surface">Selected</span>
          </div>
          <div className="flex items-center gap-2">
            <span className="w-5 h-5 rounded-sm bg-warning-container border border-warning inline-block" />
            <span className="font-label text-label-md text-on-surface">Held</span>
          </div>
          <div className="flex items-center gap-2">
            <span className="w-5 h-5 rounded-sm bg-muted-container border border-outline-variant opacity-50 inline-block" />
            <span className="font-label text-label-md text-on-surface-variant">Booked</span>
          </div>
        </section>

        {error && (
          <div className="rounded-md bg-danger-container border border-danger/40 p-4 font-body text-body-md text-on-danger-container">
            {error}
          </div>
        )}

        {/* Seat Map Container */}
        <section className="rounded-md bg-surface-container border border-outline-variant p-6 sm:p-8 flex flex-col items-center gap-8 overflow-x-auto">
          <div className="w-full max-w-xl flex flex-col items-center gap-2">
            <svg viewBox="0 0 400 32" className="w-full h-8 overflow-visible" aria-hidden="true">
              <path d="M 16 26 Q 200 2 384 26" fill="none" stroke="#E11D48" strokeWidth="4" strokeLinecap="round" />
              <path d="M 28 30 Q 200 10 372 30" fill="none" stroke="#334155" strokeWidth="1.5" strokeLinecap="round" />
            </svg>
            <span className="font-label text-label-sm tracking-widest text-on-surface-variant uppercase">
              SCREEN THIS WAY
            </span>
          </div>

          {loading ? (
            <div className="w-full max-w-lg h-48 rounded bg-surface-container-low animate-pulse" />
          ) : seatRows.length === 0 ? (
            <p className="font-body text-body-md text-on-surface-variant">No seats configured for this show.</p>
          ) : (
            <div className="flex flex-col gap-3 min-w-[420px]">
              {seatRows.map(([rowLabel, rowSeats]) => (
                <div key={rowLabel} className="flex items-center gap-3">
                  <span className="w-7 font-mono text-mono-sm text-on-surface-variant text-center shrink-0">
                    {rowLabel}
                  </span>
                  <div className="flex items-center gap-2">
                    {rowSeats.map((seat, idx) => {
                      const isSelected = selectedIds.includes(seat.seat_id);
                      const isBooked = seat.status === 'booked';
                      const isHeld = seat.status === 'held';
                      const midpoint = Math.floor(rowSeats.length / 2);

                      let btnClass =
                        'bg-surface border-2 border-success text-on-success-container hover:bg-success-container';
                      if (isBooked) {
                        btnClass = 'bg-muted-container border border-outline-variant text-on-muted-container opacity-50 cursor-not-allowed';
                      } else if (isHeld) {
                        btnClass = 'bg-warning-container border border-warning text-on-warning-container cursor-not-allowed';
                      } else if (isSelected) {
                        btnClass = 'bg-primary border border-primary text-on-primary';
                      }

                      return (
                        <div key={seat.id} className="flex items-center gap-2">
                          {rowSeats.length >= 6 && idx === midpoint && <span className="w-5 shrink-0" />}
                          <button
                            type="button"
                            disabled={seat.status !== 'available'}
                            onClick={() => toggleSeat(seat)}
                            title={`${seat.row_label}${seat.seat_number} · ${seat.seat_type} · ₹${seat.price}`}
                            className={`w-9 h-9 rounded-sm font-mono text-mono-sm tabular-nums transition-colors duration-state-change ${btnClass}`}
                          >
                            {seat.seat_number}
                          </button>
                        </div>
                      );
                    })}
                  </div>
                  <span className="ml-2 font-label text-label-sm text-on-surface-variant capitalize">
                    {rowSeats[0]?.seat_type} · ₹{rowSeats[0]?.price}
                  </span>
                </div>
              ))}
            </div>
          )}
        </section>
      </main>

      {/* Sticky Bottom Summary Bar */}
      <footer className="fixed bottom-0 inset-x-0 z-40 bg-surface-container-low border-t border-outline-variant">
        <div className="max-w-7xl mx-auto px-4 sm:px-6 py-4 flex flex-col sm:flex-row items-center justify-between gap-4">
          <div className="flex flex-wrap items-center gap-6">
            <div className="flex flex-col">
              <span className="font-label text-label-sm text-on-surface-variant uppercase">Selected Seats</span>
              <span className="font-mono text-title-md text-on-surface tabular-nums">
                {selectedSeats.length === 0
                  ? 'None selected'
                  : `${selectedSeats.map((s) => `${s.row_label}${s.seat_number}`).join(', ')} (${selectedSeats.length} ${
                      selectedSeats.length === 1 ? 'Seat' : 'Seats'
                    })`}
              </span>
            </div>
            <div className="h-8 w-px bg-outline-variant hidden sm:block" />
            <div className="flex flex-col">
              <span className="font-label text-label-sm text-on-surface-variant uppercase">Total Amount</span>
              <span className="font-headline text-title-lg text-on-surface tabular-nums">
                ₹{totalAmount.toLocaleString('en-IN')}
              </span>
            </div>
          </div>

          <button
            type="button"
            disabled={selectedIds.length === 0 || submitting}
            onClick={handleProceed}
            className="w-full sm:w-auto inline-flex items-center justify-center gap-2 rounded bg-primary hover:bg-primary-hover text-on-primary px-6 py-3 font-label text-label-lg transition-colors duration-state-change disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <span className="material-symbols-outlined text-title-md" aria-hidden="true">confirmation_number</span>
            <span>{submitting ? 'Holding Seats...' : 'Hold Seats & Proceed'}</span>
          </button>
        </div>
      </footer>
    </div>
  );
}
