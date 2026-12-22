import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { motion } from 'framer-motion';
import { cancelBooking, getMyBookings } from '../api/client';
import { SPRING_PILL } from '../lib/motion';
import MoviePoster from '../components/MoviePoster';
import StatusBadge from '../components/StatusBadge';
import GlassCard from '../components/ui/GlassCard';
import Button from '../components/ui/Button';
import Alert from '../components/ui/Alert';
import Modal from '../components/ui/Modal';

function getShowTimeState(b) {
  const now = Date.now();
  const endMs = b?.show_end_time ? new Date(b.show_end_time).getTime() : NaN;
  const startMs = b?.show_start_time ? new Date(b.show_start_time).getTime() : NaN;
  if (!Number.isNaN(endMs) && endMs <= now) return 'completed';
  if (!Number.isNaN(startMs) && startMs <= now) return 'started';
  return 'upcoming';
}

function isUpcomingBooking(b) {
  if (b.status === 'EXPIRED' || b.status === 'CANCELLED' || b.status === 'FAILED') {
    return false;
  }
  return getShowTimeState(b) === 'upcoming';
}

export default function MyBookingsPage() {
  const [bookings, setBookings] = useState([]);
  const [filter, setFilter] = useState('all');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [cancelTarget, setCancelTarget] = useState(null);
  const [cancelling, setCancelling] = useState(false);

  useEffect(() => {
    let active = true;
    getMyBookings()
      .then((res) => {
        if (active) setBookings(res.bookings || []);
      })
      .catch((err) => {
        if (active) setError(err.message);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  function formatSeatList(b) {
    if (b.seats && b.seats.length > 0) {
      return b.seats.map((s) => `${s.row_label}${s.seat_number}`).join(', ');
    }
    return `${b.seat_ids?.length || 0} Seat(s)`;
  }

  async function confirmCancel() {
    if (!cancelTarget) return;
    if (getShowTimeState(cancelTarget) !== 'upcoming') {
      setError('Cannot cancel a booking after the show has started or completed.');
      setCancelTarget(null);
      return;
    }
    setError('');
    setCancelling(true);
    try {
      const updated = await cancelBooking(cancelTarget.id);
      setBookings((prev) => prev.map((b) => (b.id === updated.id ? updated : b)));
      setCancelTarget(null);
    } catch (err) {
      setError(err.message);
      setCancelTarget(null);
    } finally {
      setCancelling(false);
    }
  }

  const upcomingBookings = bookings.filter(isUpcomingBooking);
  const pastBookings = bookings.filter((b) => !isUpcomingBooking(b));
  const visibleBookings =
    filter === 'upcoming' ? upcomingBookings : filter === 'past' ? pastBookings : bookings;

  return (
    <main className="flex-1 max-w-5xl w-full mx-auto px-4 sm:px-6 py-8 sm:py-10 flex flex-col gap-6">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div className="flex flex-col gap-1">
          <span className="font-label text-label-sm uppercase tracking-widest text-cyan">
            Reservations
          </span>
          <h1 className="font-headline text-headline-lg text-on-surface">My Bookings</h1>
          <p className="font-body text-body-md text-on-surface-variant">
            Review your active holds, confirmed tickets, and past cinema reservations.
          </p>
        </div>
        <Button as={Link} to="/movies" size="sm">
          <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
            movie
          </span>
          <span>Browse Movies</span>
        </Button>
      </div>

      {/* Filter Tabs */}
      {!loading && bookings.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          {[
            { key: 'all', label: `All (${bookings.length})` },
            { key: 'upcoming', label: `Upcoming (${upcomingBookings.length})` },
            { key: 'past', label: `Past (${pastBookings.length})` },
          ].map((tab) => {
            const isActive = filter === tab.key;
            return (
              <button
                key={tab.key}
                type="button"
                onClick={() => setFilter(tab.key)}
                className={`relative px-4 py-1.5 rounded-full font-label text-label-md transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97] ${
                  isActive
                    ? 'text-on-primary'
                    : 'bg-white/[0.04] border border-white/10 text-on-surface-variant hover:text-on-surface hover:bg-white/[0.08]'
                }`}
              >
                {isActive && (
                  <motion.span
                    layoutId="bookings-filter-pill"
                    transition={SPRING_PILL}
                    className="absolute inset-0 rounded-full bg-primary shadow-violet-glow"
                    aria-hidden="true"
                  />
                )}
                <span className="relative z-10">{tab.label}</span>
              </button>
            );
          })}
        </div>
      )}

      {error && <Alert type="error">{error}</Alert>}

      {loading ? (
        <div className="flex flex-col gap-3">
          {[1, 2, 3].map((n) => (
            <div key={n} className="h-32 rounded-lg cb-glass animate-pulse" />
          ))}
        </div>
      ) : bookings.length === 0 ? (
        <GlassCard className="p-12 text-center flex flex-col items-center gap-3">
          <span className="material-symbols-outlined text-headline-lg text-primary-soft" aria-hidden="true">
            confirmation_number
          </span>
          <h2 className="font-headline text-title-lg text-on-surface">No bookings yet</h2>
          <p className="font-body text-body-md text-on-surface-variant">
            Pick a movie and select your seats to create your first reservation.
          </p>
          <Button as={Link} to="/movies" variant="secondary" size="sm" className="mt-1">
            Explore Movies
          </Button>
        </GlassCard>
      ) : visibleBookings.length === 0 ? (
        <GlassCard className="p-10 text-center flex flex-col items-center gap-2">
          <p className="font-headline text-title-md text-on-surface">
            No {filter} bookings found
          </p>
          <Button variant="secondary" size="sm" onClick={() => setFilter('all')} className="mt-2">
            Show All Bookings
          </Button>
        </GlassCard>
      ) : (
        <div className="flex flex-col gap-4">
          {visibleBookings.map((b) => {
            const showTimeState = getShowTimeState(b);
            const canCancel = (b.status === 'PENDING' || b.status === 'CONFIRMED') && showTimeState === 'upcoming';
            return (
              <GlassCard
                key={b.id}
                interactive
                as="article"
                className="p-5 flex flex-col md:flex-row md:items-center justify-between gap-4"
              >
                <div className="flex items-start sm:items-center gap-4">
                  <div className="w-16 shrink-0 aspect-[2/3] rounded-sm overflow-hidden border border-white/15">
                    <MoviePoster
                      title={b.movie_title || 'Movie'}
                      language={b.movie_language}
                      posterUrl={b.movie_poster_url}
                      compact
                    />
                  </div>

                  <div className="flex flex-col gap-1.5">
                    <div className="flex flex-wrap items-center gap-2.5">
                      <h2 className="font-headline text-title-lg text-on-surface">
                        {b.movie_title || 'Movie Ticket Reservation'}
                      </h2>
                      <StatusBadge value={b.status} />
                    </div>

                    {b.theatre_name && (
                      <p className="font-body text-body-md text-on-surface-variant">
                        {b.theatre_name}
                        {b.city ? `, ${b.city}` : ''}
                        {b.screen_name ? ` · ${b.screen_name}` : ''}
                      </p>
                    )}

                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 font-body text-body-sm text-on-surface-variant tabular-nums">
                      {b.show_start_time && (
                        <span>
                          {new Date(b.show_start_time).toLocaleString([], {
                            dateStyle: 'medium',
                            timeStyle: 'short',
                          })}
                        </span>
                      )}
                      <span>·</span>
                      <span className="font-mono text-on-surface">Seats: {formatSeatList(b)}</span>
                      <span>·</span>
                      <span className="font-mono text-cyan">
                        ₹{Number(b.total_amount).toLocaleString('en-IN')}
                      </span>
                      <span>·</span>
                      <span className="font-mono text-mono-sm opacity-75">
                        #{b.id.slice(0, 8).toUpperCase()}
                      </span>
                    </div>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-2.5 shrink-0">
                  {canCancel ? (
                    <Button
                      variant="danger"
                      size="sm"
                      onClick={() => setCancelTarget(b)}
                    >
                      Cancel
                    </Button>
                  ) : (b.status === 'PENDING' || b.status === 'CONFIRMED') && showTimeState !== 'upcoming' ? (
                    <span className="rounded-full bg-white/[0.05] border border-white/10 px-3 py-1 font-label text-label-sm text-on-surface-variant">
                      {showTimeState === 'completed' ? 'Show Completed' : 'Show Started'}
                    </span>
                  ) : null}
                  <Button as={Link} to={`/bookings/${b.id}`} variant="secondary" size="sm">
                    {b.status === 'PENDING' ? 'Complete Checkout' : 'View Details'}
                  </Button>
                </div>
              </GlassCard>
            );
          })}
        </div>
      )}

      <Modal
        open={Boolean(cancelTarget)}
        onClose={() => !cancelling && setCancelTarget(null)}
        title="Cancel Booking?"
        subtitle={cancelTarget?.movie_title || 'Movie Reservation'}
        footer={
          <>
            <Button variant="secondary" size="sm" disabled={cancelling} onClick={() => setCancelTarget(null)}>
              Keep Booking
            </Button>
            <Button variant="danger" size="sm" loading={cancelling} onClick={confirmCancel}>
              {cancelling ? 'Cancelling...' : 'Confirm Cancellation'}
            </Button>
          </>
        }
      >
        <p>
          Are you sure you want to cancel reservation{' '}
          <span className="font-mono text-on-surface">#{cancelTarget?.id?.slice(0, 8).toUpperCase()}</span>? Your held or
          booked seats will be released immediately.
        </p>
      </Modal>
    </main>
  );
}
