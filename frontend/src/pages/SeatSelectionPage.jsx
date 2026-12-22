import { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { motion } from 'framer-motion';
import { createBooking, getShowSeats } from '../api/client';
import { useAuth } from '../context/AuthContext';
import { EASE_IOS_MICRO, SPRING_SHEET } from '../lib/motion';
import GlassCard from '../components/ui/GlassCard';
import Button from '../components/ui/Button';
import Alert from '../components/ui/Alert';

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

  async function loadSeats({ silent = false, isActive = () => true } = {}) {
    if (!silent) {
      setLoading(true);
    }
    try {
      const res = await getShowSeats(showId);
      if (isActive()) {
        setSeats(res.seats || []);
      }
    } catch (err) {
      if (isActive() && !silent) {
        setError(err.message);
      }
    } finally {
      if (isActive() && !silent) {
        setLoading(false);
      }
    }
  }

  useEffect(() => {
    let active = true;
    let eventSource = null;
    let hadError = false;

    async function init() {
      await loadSeats({ isActive: () => active });
      if (!active) return;

      eventSource = new EventSource(`/api/v1/shows/${showId}/seats/stream`);

      eventSource.onerror = () => {
        if (!active) return;
        hadError = true;
      };

      eventSource.onopen = () => {
        if (!active) return;
        if (hadError) {
          // Re-sync once after recovering from an SSE/Redis interruption.
          hadError = false;
          loadSeats({ silent: true, isActive: () => active });
        }
      };

      eventSource.addEventListener('seat_update', (event) => {
        if (!active) return;
        let payload;
        try {
          payload = JSON.parse(event.data);
        } catch {
          return;
        }
        if (
          !payload ||
          payload.show_id !== showId ||
          !Array.isArray(payload.seat_ids) ||
          payload.seat_ids.length === 0 ||
          typeof payload.status !== 'string'
        ) {
          return;
        }

        const affectedIds = new Set(payload.seat_ids);
        const nextHeldUntil = payload.status === 'held' ? (payload.held_until ?? null) : null;

        setSeats((prev) =>
          prev.map((seat) =>
            affectedIds.has(seat.seat_id)
              ? { ...seat, status: payload.status, held_until: nextHeldUntil }
              : seat
          )
        );

        if (payload.status !== 'available') {
          setSelectedIds((prev) => prev.filter((id) => !affectedIds.has(id)));
        }
      });
    }

    init();

    return () => {
      active = false;
      if (eventSource) {
        eventSource.close();
      }
    };
  }, [showId]);

  useEffect(() => {
    let earliestExpiryMs = Infinity;
    for (const seat of seats) {
      if (seat.status === 'held' && seat.held_until) {
        const expiresMs = new Date(seat.held_until).getTime();
        if (!Number.isNaN(expiresMs) && expiresMs < earliestExpiryMs) {
          earliestExpiryMs = expiresMs;
        }
      }
    }
    if (!Number.isFinite(earliestExpiryMs)) return undefined;

    const delayMs = Math.max(0, earliestExpiryMs - Date.now()) + 100;
    const timer = setTimeout(() => {
      const now = Date.now();
      setSeats((prev) => {
        let changed = false;
        const next = prev.map((seat) => {
          if (seat.status === 'held' && seat.held_until) {
            const expiresMs = new Date(seat.held_until).getTime();
            if (!Number.isNaN(expiresMs) && expiresMs <= now) {
              changed = true;
              return { ...seat, status: 'available', held_until: null };
            }
          }
          return seat;
        });
        return changed ? next : prev;
      });
    }, delayMs);

    return () => clearTimeout(timer);
  }, [seats]);

  function toggleSeat(seat) {
    if (seat.status !== 'available') return;
    setSelectedIds((prev) =>
      prev.includes(seat.seat_id) ? prev.filter((id) => id !== seat.seat_id) : [...prev, seat.seat_id]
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

  const rowsMap = new Map();
  const classPrices = new Map();
  seats.forEach((seat) => {
    if (!rowsMap.has(seat.row_label)) {
      rowsMap.set(seat.row_label, []);
    }
    rowsMap.get(seat.row_label).push(seat);
    if (seat.seat_type && !classPrices.has(seat.seat_type)) {
      classPrices.set(seat.seat_type, seat.price);
    }
  });
  const seatRows = Array.from(rowsMap.entries());

  return (
    <div className="flex-1 flex flex-col pb-32">
      <main className="flex-1 max-w-6xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col gap-6">
        {/* Show Context Header */}
        <GlassCard strong as="section" className="p-5 sm:p-6 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div className="flex flex-col gap-1.5">
            <span className="font-label text-label-sm uppercase tracking-widest text-cyan">
              Interactive Seat Map
            </span>
            <h1 className="font-headline text-headline-md sm:text-headline-lg text-on-surface">
              {movie?.title || 'Select Your Seats'}
            </h1>
            <p className="font-body text-body-md text-on-surface-variant tabular-nums">
              {show
                ? `${show.theatre_name}, ${show.city} · ${show.screen_name} · ${new Date(show.start_time).toLocaleString([], {
                    dateStyle: 'medium',
                    timeStyle: 'short',
                  })}`
                : `Show ID: ${showId}`}
            </p>
          </div>
          <Button
            as={Link}
            to={movie ? `/movies/${movie.id}/shows` : '/movies'}
            variant="secondary"
            size="sm"
          >
            <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
              arrow_back
            </span>
            <span>Change Showtime</span>
          </Button>
        </GlassCard>

        {/* Legend & Class Pricing */}
        <GlassCard as="section" aria-label="Seat legend" className="px-5 py-4 flex flex-col lg:flex-row lg:items-center justify-between gap-4">
          <div className="flex flex-wrap items-center gap-5">
            <div className="flex items-center gap-2">
              <span className="w-5 h-5 rounded-[6px] border border-emerald-400/60 bg-white/[0.04] inline-block" />
              <span className="font-label text-label-md text-on-surface">Available</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="w-5 h-5 rounded-[6px] bg-primary border border-primary-soft shadow-violet-glow inline-block" />
              <span className="font-label text-label-md text-on-surface">Selected</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="w-5 h-5 rounded-[6px] bg-warning-container border border-warning/60 inline-block" />
              <span className="font-label text-label-md text-on-surface">Occupied (Held)</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="w-5 h-5 rounded-[6px] bg-white/[0.03] border border-white/10 opacity-40 inline-block" />
              <span className="font-label text-label-md text-on-surface-variant">Unavailable (Booked)</span>
            </div>
          </div>

          {classPrices.size > 0 && (
            <div className="flex flex-wrap items-center gap-2 pt-3 lg:pt-0 border-t lg:border-t-0 border-white/10">
              {Array.from(classPrices.entries()).map(([cls, price]) => (
                <span
                  key={cls}
                  className="rounded-full bg-white/[0.05] border border-white/10 px-3 py-1 font-mono text-mono-sm text-on-surface-variant capitalize"
                >
                  {cls}: <strong className="text-on-surface">₹{price}</strong>
                </span>
              ))}
            </div>
          )}
        </GlassCard>

        {error && <Alert type="error">{error}</Alert>}

        {/* Seat Map Container */}
        <GlassCard strong as="section" className="p-6 sm:p-10 flex flex-col items-center gap-9 overflow-x-auto">
          {/* Cinema Screen Visualization */}
          <div className="w-full max-w-2xl flex flex-col items-center gap-2.5">
            <div className="w-full relative">
              <svg viewBox="0 0 400 36" className="w-full h-9 overflow-visible" aria-hidden="true">
                <defs>
                  <linearGradient id="cinemaScreenGrad" x1="0%" y1="0%" x2="100%" y2="0%">
                    <stop offset="0%" stopColor="#8B5CF6" />
                    <stop offset="50%" stopColor="#67E8F9" />
                    <stop offset="100%" stopColor="#8B5CF6" />
                  </linearGradient>
                </defs>
                <path
                  d="M 14 28 Q 200 2 386 28"
                  fill="none"
                  stroke="url(#cinemaScreenGrad)"
                  strokeWidth="4.5"
                  strokeLinecap="round"
                />
                <path
                  d="M 28 33 Q 200 11 372 33"
                  fill="none"
                  stroke="rgba(103, 232, 249, 0.22)"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                />
              </svg>
              <div
                aria-hidden="true"
                className="pointer-events-none mx-auto w-3/4 h-6 -mt-3 bg-gradient-to-b from-cyan/15 to-transparent blur-md"
              />
            </div>
            <span className="font-label text-label-sm tracking-[0.28em] text-on-surface-variant uppercase">
              SCREEN THIS WAY
            </span>
          </div>

          {loading ? (
            <div className="w-full max-w-lg h-56 rounded-lg bg-white/[0.04] animate-pulse" />
          ) : seatRows.length === 0 ? (
            <p className="font-body text-body-md text-on-surface-variant">No seats configured for this show.</p>
          ) : (
            <div className="flex flex-col gap-3 min-w-[440px]">
              {seatRows.map(([rowLabel, rowSeats]) => (
                <div key={rowLabel} className="flex items-center gap-3">
                  <span className="w-8 font-mono text-mono-sm text-on-surface-variant text-center shrink-0">
                    {rowLabel}
                  </span>
                  <div className="flex items-center gap-2">
                    {rowSeats.map((seat, idx) => {
                      const isSelected = selectedIds.includes(seat.seat_id);
                      const isBooked = seat.status === 'booked';
                      const isHeld = seat.status === 'held';
                      const midpoint = Math.floor(rowSeats.length / 2);

                      let btnClass =
                        'bg-white/[0.04] border border-emerald-400/55 text-emerald-200 hover:border-cyan hover:bg-cyan/15 hover:text-on-surface';
                      if (isBooked) {
                        btnClass =
                          'bg-white/[0.03] border border-white/10 text-on-surface-variant opacity-35 cursor-not-allowed';
                      } else if (isHeld) {
                        btnClass =
                          'bg-warning-container border border-warning/55 text-on-warning-container cursor-not-allowed';
                      } else if (isSelected) {
                        btnClass =
                          'bg-primary border border-primary-soft text-on-primary shadow-violet-glow scale-105';
                      }

                      return (
                        <div key={seat.id} className="flex items-center gap-2">
                          {rowSeats.length >= 6 && idx === midpoint && <span className="w-6 shrink-0" />}
                          <button
                            type="button"
                            disabled={seat.status !== 'available'}
                            aria-pressed={isSelected}
                            onClick={() => toggleSeat(seat)}
                            title={
                              isHeld && seat.held_until
                                ? `${seat.row_label}${seat.seat_number} · ${seat.seat_type} · ₹${seat.price} · Held until ${new Date(seat.held_until).toLocaleTimeString([], { timeStyle: 'short' })}`
                                : `${seat.row_label}${seat.seat_number} · ${seat.seat_type} · ₹${seat.price}`
                            }
                            className={`w-9 h-9 rounded-[8px] font-mono text-mono-sm tabular-nums transition-[transform,background-color,border-color,box-shadow,color] ease-ios-micro duration-state-change active:scale-[0.97] disabled:active:scale-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-cyan ${btnClass}`}
                          >
                            {seat.seat_number}
                          </button>
                        </div>
                      );
                    })}
                  </div>
                  <span className="ml-3 font-label text-label-sm text-on-surface-variant capitalize whitespace-nowrap">
                    {rowSeats[0]?.seat_type} · ₹{rowSeats[0]?.price}
                  </span>
                </div>
              ))}
            </div>
          )}
        </GlassCard>
      </main>

      {/* Sticky Glassmorphic Booking Summary Bar (portaled so route transforms never offset fixed positioning) */}
      {createPortal(
        <motion.footer
          initial={{ opacity: 0, y: 28 }}
          animate={{
            opacity: 1,
            y: 0,
            transition: {
              opacity: { duration: 0.24, ease: EASE_IOS_MICRO },
              y: SPRING_SHEET,
            },
          }}
          className="fixed bottom-0 inset-x-0 z-40 px-4 sm:px-6 pb-3 pointer-events-none"
        >
          <div className="max-w-6xl mx-auto cb-glass-strong rounded-lg px-5 py-4 flex flex-col sm:flex-row items-center justify-between gap-4 pointer-events-auto">
            <div className="flex flex-wrap items-center gap-5 w-full sm:w-auto">
              <div className="flex flex-col">
                <span className="font-label text-label-sm text-on-surface-variant uppercase">
                  Selected Seats ({selectedSeats.length})
                </span>
                <span className="font-mono text-title-md text-on-surface tabular-nums">
                  {selectedSeats.length === 0
                    ? 'Tap available seats to select'
                    : selectedSeats.map((s) => `${s.row_label}${s.seat_number}`).join(', ')}
                </span>
              </div>
              <div className="h-9 w-px bg-white/10 hidden sm:block" />
              <div className="flex flex-col">
                <span className="font-label text-label-sm text-on-surface-variant uppercase">Total Price</span>
                <span className="font-headline text-title-lg text-cyan tabular-nums">
                  ₹{totalAmount.toLocaleString('en-IN')}
                </span>
              </div>
            </div>

            <Button
              size="lg"
              loading={submitting}
              disabled={selectedIds.length === 0 || submitting}
              onClick={handleProceed}
              className="w-full sm:w-auto"
            >
              <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
                confirmation_number
              </span>
              <span>{submitting ? 'Locking Seats...' : 'Continue to Checkout'}</span>
            </Button>
          </div>
        </motion.footer>,
        document.body
      )}
    </div>
  );
}
