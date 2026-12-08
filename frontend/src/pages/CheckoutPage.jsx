import { useEffect, useState } from 'react';
import { Link, useLocation, useParams } from 'react-router-dom';
import { cancelBooking, confirmBooking, getBookingById } from '../api/client';
import StatusBadge from '../components/StatusBadge';

export default function CheckoutPage() {
  const { id: bookingId } = useParams();
  const location = useLocation();

  const [booking, setBooking] = useState(location.state?.booking || null);
  const [secondsLeft, setSecondsLeft] = useState(0);
  const [loading, setLoading] = useState(!location.state?.booking);
  const [actionLoading, setActionLoading] = useState(false);
  const [error, setError] = useState('');

  const movie = location.state?.movie;
  const show = location.state?.show;
  const selectedSeats = location.state?.selectedSeats;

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
    return () => { active = false; };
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
      // Reload booking so EXPIRED state is reflected if hold timed out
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

  if (loading) {
    return (
      <main className="flex-1 max-w-3xl w-full mx-auto px-4 sm:px-6 py-10">
        <div className="h-72 rounded-md bg-surface-container border border-outline-variant animate-pulse" />
      </main>
    );
  }

  if (!booking) {
    return (
      <main className="flex-1 max-w-3xl w-full mx-auto px-4 sm:px-6 py-10 flex flex-col gap-4">
        <div className="rounded-md bg-danger-container border border-danger/40 p-5 text-on-danger-container">
          {error || 'Booking not found.'}
        </div>
        <Link to="/" className="font-label text-label-md text-primary hover:underline">
          Back to Movies
        </Link>
      </main>
    );
  }

  const isPending = booking.status === 'PENDING';
  const isTimerZero = isPending && booking.expires_at && secondsLeft === 0;

  return (
    <main className="flex-1 max-w-3xl w-full mx-auto px-4 sm:px-6 py-10 flex flex-col gap-6">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div className="flex flex-col gap-1">
          <h1 className="font-headline text-headline-lg text-on-surface">Booking Checkout</h1>
          <p className="font-mono text-body-sm text-on-surface-variant">Booking ID: {booking.id}</p>
        </div>
        <StatusBadge value={booking.status} />
      </div>

      {/* Live 5-Minute Hold Countdown Banner */}
      {isPending && !isTimerZero && (
        <section className="rounded-md bg-warning-container border border-warning/40 p-4 flex items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <span className="material-symbols-outlined text-headline-md text-on-warning-container" aria-hidden="true">
              timer
            </span>
            <div className="flex flex-col">
              <span className="font-label text-label-lg text-on-warning-container">Seats held for 5 minutes</span>
              <span className="font-body text-body-sm text-on-warning-container/90">
                Complete confirmation before {new Date(booking.expires_at).toLocaleTimeString()}
              </span>
            </div>
          </div>
          <div className="px-4 py-2 rounded bg-surface/60 border border-warning/40">
            <span className="font-mono text-mono-lg text-on-warning-container tabular-nums">
              {formatCountdown(secondsLeft)}
            </span>
          </div>
        </section>
      )}

      {/* Confirmed Banner */}
      {booking.status === 'CONFIRMED' && (
        <section className="rounded-md bg-success-container border border-success/40 p-4 flex items-center gap-3">
          <span className="material-symbols-outlined text-headline-md text-on-success-container" aria-hidden="true">
            check_circle
          </span>
          <div className="flex flex-col">
            <span className="font-label text-label-lg text-on-success-container">Booking confirmed!</span>
            <span className="font-body text-body-sm text-on-success-container/90">
              Your seats are locked and ready for showtime.
            </span>
          </div>
        </section>
      )}

      {/* Expired Banner */}
      {(booking.status === 'EXPIRED' || isTimerZero) && (
        <section className="rounded-md bg-danger-container border border-danger/40 p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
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
          <Link
            to={`/shows/${booking.show_id}/seats`}
            className="shrink-0 rounded bg-surface-container border border-outline-variant px-4 py-2 text-on-surface font-label text-label-md"
          >
            Select Seats
          </Link>
        </section>
      )}

      {error && (
        <div className="rounded-md bg-danger-container border border-danger/40 p-4 font-body text-body-md text-on-danger-container">
          {error}
        </div>
      )}

      {/* Booking Summary Card */}
      <section className="rounded-md bg-surface-container border border-outline-variant p-6 flex flex-col gap-5">
        <div className="flex items-center justify-between border-b border-outline-variant pb-4">
          <div>
            <h2 className="font-headline text-title-lg text-on-surface">
              {movie?.title || 'Movie Ticket Reservation'}
            </h2>
            <p className="font-body text-body-md text-on-surface-variant">
              {show
                ? `${show.theatre_name}, ${show.city} · ${show.screen_name}`
                : `Show ID: ${booking.show_id}`}
            </p>
          </div>
          <StatusBadge value={booking.status} />
        </div>

        <dl className="grid grid-cols-1 sm:grid-cols-2 gap-4 text-body-md">
          <div>
            <dt className="font-label text-label-sm text-on-surface-variant uppercase">Seats</dt>
            <dd className="font-mono text-title-md text-on-surface mt-1">
              {selectedSeats
                ? selectedSeats.map((s) => `${s.row_label}${s.seat_number}`).join(', ')
                : `${booking.seat_ids?.length || 0} Seat(s)`}
            </dd>
          </div>
          <div>
            <dt className="font-label text-label-sm text-on-surface-variant uppercase">Total Amount</dt>
            <dd className="font-headline text-headline-md text-on-surface tabular-nums mt-1">
              ₹{Number(booking.total_amount).toLocaleString('en-IN')}
            </dd>
          </div>
          <div>
            <dt className="font-label text-label-sm text-on-surface-variant uppercase">Created At</dt>
            <dd className="font-body text-body-md text-on-surface-variant mt-1">
              {new Date(booking.created_at).toLocaleString()}
            </dd>
          </div>
        </dl>

        <div className="flex flex-wrap items-center justify-between gap-3 pt-4 border-t border-outline-variant">
          <Link
            to="/bookings"
            className="font-label text-label-md text-on-surface-variant hover:text-on-surface"
          >
            View All My Bookings
          </Link>

          <div className="flex flex-wrap items-center gap-3">
            {(booking.status === 'PENDING' || booking.status === 'CONFIRMED') && (
              <button
                type="button"
                disabled={actionLoading}
                onClick={handleCancel}
                className="rounded bg-surface-container-high hover:bg-danger-container border border-outline-variant hover:border-danger/40 text-on-surface hover:text-on-danger-container px-5 py-2.5 font-label text-label-md transition-colors duration-state-change disabled:opacity-50"
              >
                Cancel Booking
              </button>
            )}

            {isPending && (
              <button
                type="button"
                disabled={actionLoading}
                onClick={handleConfirm}
                className="rounded bg-primary hover:bg-primary-hover text-on-primary px-6 py-2.5 font-label text-label-lg transition-colors duration-state-change disabled:opacity-50"
              >
                {actionLoading ? 'Processing...' : 'Confirm Booking'}
              </button>
            )}
          </div>
        </div>
      </section>
    </main>
  );
}
