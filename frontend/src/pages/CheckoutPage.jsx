import { useEffect, useState } from 'react';
import { Link, useLocation, useParams } from 'react-router-dom';
import { cancelBooking, confirmBooking, getBookingById } from '../api/client';
import MoviePoster from '../components/MoviePoster';
import StatusBadge from '../components/StatusBadge';
import GlassCard from '../components/ui/GlassCard';
import Button from '../components/ui/Button';
import Alert from '../components/ui/Alert';

export default function CheckoutPage() {
  const { id: bookingId } = useParams();
  const location = useLocation();

  const [booking, setBooking] = useState(location.state?.booking || null);
  const [secondsLeft, setSecondsLeft] = useState(0);
  const [loading, setLoading] = useState(!location.state?.booking);
  const [actionLoading, setActionLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    setLoading(true);
    getBookingById(bookingId)
      .then((res) => {
        if (active) setBooking(res);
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
  }, [bookingId]);

  useEffect(() => {
    if (!booking || booking.status !== 'PENDING' || !booking.expires_at) {
      setSecondsLeft(0);
      return undefined;
    }

    function updateTimer() {
      const diff = Math.max(0, Math.floor((new Date(booking.expires_at).getTime() - Date.now()) / 1000));
      setSecondsLeft(diff);
    }

    updateTimer();
    const timer = setInterval(updateTimer, 1000);
    return () => clearInterval(timer);
  }, [booking]);

  async function handleConfirm() {
    setError('');
    setActionLoading(true);
    try {
      const updated = await confirmBooking(bookingId);
      setBooking(updated);
    } catch (err) {
      setError(err.message);
      try {
        const latest = await getBookingById(bookingId);
        setBooking(latest);
      } catch (_) {}
    } finally {
      setActionLoading(false);
    }
  }

  async function handleCancel() {
    setError('');
    setActionLoading(true);
    try {
      const updated = await cancelBooking(bookingId);
      setBooking(updated);
    } catch (err) {
      setError(err.message);
    } finally {
      setActionLoading(false);
    }
  }

  function formatCountdown(secs) {
    const mins = String(Math.floor(secs / 60)).padStart(2, '0');
    const rem = String(secs % 60).padStart(2, '0');
    return `${mins}:${rem}`;
  }

  if (loading && !booking) {
    return (
      <main className="flex-1 max-w-5xl w-full mx-auto px-4 sm:px-6 py-10">
        <div className="h-80 rounded-lg cb-glass animate-pulse" />
      </main>
    );
  }

  if (!booking) {
    return (
      <main className="flex-1 max-w-3xl w-full mx-auto px-4 sm:px-6 py-10 flex flex-col gap-4">
        <Alert type="error">{error || 'Booking not found.'}</Alert>
        <Link to="/movies" className="font-label text-label-md text-primary-soft hover:underline">
          Back to Movies
        </Link>
      </main>
    );
  }

  const isPending = booking.status === 'PENDING';
  const isTimerZero = isPending && booking.expires_at && secondsLeft === 0;
  const isUrgent = isPending && !isTimerZero && secondsLeft <= 60;

  const movieTitle = booking.movie_title || location.state?.movie?.title || 'Movie Ticket Reservation';
  const posterUrl = booking.movie_poster_url || location.state?.movie?.poster_url;
  const language = booking.movie_language || location.state?.movie?.language;
  const theatreLine = booking.theatre_name
    ? `${booking.theatre_name}${booking.city ? `, ${booking.city}` : ''}${booking.screen_name ? ` · ${booking.screen_name}` : ''}`
    : location.state?.show
    ? `${location.state.show.theatre_name}, ${location.state.show.city} · ${location.state.show.screen_name}`
    : '';
  const showStart = booking.show_start_time || location.state?.show?.start_time;
  const seatDetails = booking.seats && booking.seats.length > 0 ? booking.seats : location.state?.selectedSeats;

  return (
    <main className="flex-1 max-w-5xl w-full mx-auto px-4 sm:px-6 py-8 sm:py-10 flex flex-col gap-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div className="flex flex-col gap-1">
          <span className="font-label text-label-sm uppercase tracking-widest text-cyan">
            Checkout & Reservation
          </span>
          <h1 className="font-headline text-headline-lg text-on-surface">Booking Summary</h1>
          <p className="font-mono text-body-sm text-on-surface-variant">
            Reference #{booking.id.slice(0, 8).toUpperCase()}
          </p>
        </div>
        <StatusBadge value={booking.status} />
      </div>

      {/* Live 5-Minute Hold Countdown Banner */}
      {isPending && !isTimerZero && (
        <GlassCard
          className={`p-4 sm:p-5 flex items-center justify-between gap-4 border ${
            isUrgent
              ? 'bg-danger-container border-danger/40'
              : 'bg-warning-container border-warning/35'
          }`}
        >
          <div className="flex items-center gap-3.5">
            <span
              className={`material-symbols-outlined text-headline-md ${
                isUrgent ? 'text-on-danger-container' : 'text-on-warning-container'
              }`}
              aria-hidden="true"
            >
              timer
            </span>
            <div className="flex flex-col">
              <span
                className={`font-label text-label-lg ${
                  isUrgent ? 'text-on-danger-container' : 'text-on-warning-container'
                }`}
              >
                Seats held for 5 minutes
              </span>
              <span className="font-body text-body-sm text-on-surface-variant">
                Confirm before {new Date(booking.expires_at).toLocaleTimeString([], { timeStyle: 'short' })} to keep your seats.
              </span>
            </div>
          </div>
          <div className="px-4 py-2 rounded-sm bg-bg-primary/70 border border-white/15">
            <span
              className={`font-mono text-mono-lg tabular-nums ${
                isUrgent ? 'text-on-danger-container' : 'text-on-warning-container'
              }`}
            >
              {formatCountdown(secondsLeft)}
            </span>
          </div>
        </GlassCard>
      )}

      {booking.status === 'CONFIRMED' && (
        <Alert type="success">
          <div className="flex flex-col">
            <strong className="font-label text-label-lg">Booking confirmed!</strong>
            <span className="text-body-sm opacity-90">
              Your seats are locked and ready for showtime.
            </span>
          </div>
        </Alert>
      )}

      {(booking.status === 'EXPIRED' || isTimerZero) && (
        <GlassCard className="p-4 sm:p-5 bg-danger-container border-danger/35 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <span className="material-symbols-outlined text-headline-md text-on-danger-container" aria-hidden="true">
              error
            </span>
            <div className="flex flex-col">
              <span className="font-label text-label-lg text-on-danger-container">Seat hold expired</span>
              <span className="font-body text-body-sm text-on-danger-container/90">
                Your 5-minute reservation window elapsed. Please select seats again.
              </span>
            </div>
          </div>
          <Button as={Link} to={`/shows/${booking.show_id}/seats`} variant="secondary" size="sm">
            Select Seats Again
          </Button>
        </GlassCard>
      )}

      {error && <Alert type="error">{error}</Alert>}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        {/* Left: Movie, Theatre & Selected Seats */}
        <GlassCard strong as="section" className="lg:col-span-7 p-6 flex flex-col gap-6">
          <div className="flex items-start gap-4 pb-5 border-b border-white/10">
            <div className="w-16 sm:w-20 shrink-0 aspect-[2/3] rounded-sm overflow-hidden border border-white/15">
              <MoviePoster title={movieTitle} language={language} posterUrl={posterUrl} compact />
            </div>
            <div className="flex flex-col gap-1">
              <h2 className="font-headline text-title-lg text-on-surface">{movieTitle}</h2>
              {theatreLine && <p className="font-body text-body-md text-on-surface-variant">{theatreLine}</p>}
              {showStart && (
                <p className="font-mono text-body-sm text-cyan tabular-nums mt-1">
                  {new Date(showStart).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })}
                </p>
              )}
            </div>
          </div>

          <div className="flex flex-col gap-3">
            <span className="font-label text-label-sm uppercase tracking-wider text-on-surface-variant">
              Selected Seats
            </span>
            {seatDetails && seatDetails.length > 0 ? (
              <div className="flex flex-col gap-2">
                {seatDetails.map((s) => (
                  <div
                    key={s.seat_id}
                    className="rounded-sm bg-white/[0.04] border border-white/10 px-4 py-2.5 flex items-center justify-between"
                  >
                    <div className="flex items-center gap-3">
                      <span className="font-mono text-label-lg text-on-surface">
                        {s.row_label}{s.seat_number}
                      </span>
                      {s.seat_type && (
                        <span className="rounded-full bg-white/[0.06] border border-white/10 px-2.5 py-0.5 font-label text-label-sm text-on-surface-variant capitalize">
                          {s.seat_type}
                        </span>
                      )}
                    </div>
                    {s.price !== undefined && (
                      <span className="font-mono text-label-md text-on-surface tabular-nums">
                        ₹{Number(s.price).toLocaleString('en-IN')}
                      </span>
                    )}
                  </div>
                ))}
              </div>
            ) : (
              <p className="font-mono text-title-md text-on-surface">
                {booking.seat_ids?.length || 0} Seat(s)
              </p>
            )}
          </div>
        </GlassCard>

        {/* Right: Price Breakdown & Confirmation Actions */}
        <GlassCard strong as="section" className="lg:col-span-5 p-6 flex flex-col gap-5">
          <h2 className="font-headline text-title-lg text-on-surface">Price Breakdown</h2>

          <dl className="flex flex-col gap-3 text-body-md">
            <div className="flex items-center justify-between">
              <dt className="text-on-surface-variant">
                Tickets ({seatDetails?.length || booking.seat_ids?.length || 0})
              </dt>
              <dd className="font-mono text-on-surface tabular-nums">
                ₹{Number(booking.total_amount).toLocaleString('en-IN')}
              </dd>
            </div>
            <div className="flex items-center justify-between">
              <dt className="text-on-surface-variant">Booking Status</dt>
              <dd>
                <StatusBadge value={booking.status} />
              </dd>
            </div>
            <div className="flex items-center justify-between">
              <dt className="text-on-surface-variant">Booked On</dt>
              <dd className="font-body text-body-sm text-on-surface-variant tabular-nums">
                {new Date(booking.created_at).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })}
              </dd>
            </div>
            <div className="pt-4 border-t border-white/10 flex items-center justify-between">
              <dt className="font-label text-label-lg text-on-surface">Total Payable</dt>
              <dd className="font-headline text-headline-md text-cyan tabular-nums">
                ₹{Number(booking.total_amount).toLocaleString('en-IN')}
              </dd>
            </div>
          </dl>

          <div className="flex flex-col gap-2.5 pt-2">
            {isPending && (
              <Button
                size="lg"
                loading={actionLoading}
                disabled={actionLoading || isTimerZero}
                onClick={handleConfirm}
                className="w-full"
              >
                {actionLoading ? 'Processing...' : 'Confirm Booking'}
              </Button>
            )}

            {(booking.status === 'PENDING' || booking.status === 'CONFIRMED') && (
              <Button
                variant="danger"
                size="md"
                disabled={actionLoading}
                onClick={handleCancel}
                className="w-full"
              >
                Cancel Booking
              </Button>
            )}

            <Button as={Link} to="/bookings" variant="ghost" size="sm" className="w-full mt-1">
              View All My Bookings
            </Button>
          </div>
        </GlassCard>
      </div>
    </main>
  );
}
