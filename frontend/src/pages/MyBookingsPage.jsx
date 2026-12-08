import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { getMyBookings } from '../api/client';
import StatusBadge from '../components/StatusBadge';

export default function MyBookingsPage() {
  const [bookings, setBookings] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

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
    return () => { active = false; };
  }, []);

  return (
    <main className="flex-1 max-w-5xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col gap-6">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h1 className="font-headline text-headline-lg text-on-surface">My Bookings</h1>
          <p className="font-body text-body-md text-on-surface-variant">
            Review your active holds, confirmed tickets, and past reservations.
          </p>
        </div>
        <Link
          to="/"
          className="rounded bg-primary hover:bg-primary-hover text-on-primary px-4 py-2 font-label text-label-md transition-colors duration-state-change"
        >
          Browse Movies
        </Link>
      </div>

      {error && (
        <div className="rounded-md bg-danger-container border border-danger/40 p-4 text-on-danger-container">
          {error}
        </div>
      )}

      {loading ? (
        <div className="flex flex-col gap-3">
          {[1, 2, 3].map((n) => (
            <div key={n} className="h-24 rounded-md bg-surface-container border border-outline-variant animate-pulse" />
          ))}
        </div>
      ) : bookings.length === 0 ? (
        <div className="rounded-md bg-surface-container border border-outline-variant p-10 text-center flex flex-col items-center gap-2">
          <span className="material-symbols-outlined text-headline-lg text-on-surface-variant">confirmation_number</span>
          <p className="font-headline text-title-lg text-on-surface">No bookings yet</p>
          <p className="font-body text-body-md text-on-surface-variant">Pick a movie and select your seats to create a booking.</p>
        </div>
      ) : (
        <div className="flex flex-col gap-4">
          {bookings.map((b) => (
            <article
              key={b.id}
              className="rounded-md bg-surface-container border border-outline-variant p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4"
            >
              <div className="flex flex-col gap-1.5">
                <div className="flex items-center gap-3">
                  <span className="font-mono text-body-sm text-on-surface">{b.id}</span>
                  <StatusBadge value={b.status} />
                </div>
                <p className="font-body text-body-sm text-on-surface-variant tabular-nums">
                  {b.seat_ids?.length || 0} Seat(s) · ₹{Number(b.total_amount).toLocaleString('en-IN')} ·{' '}
                  {new Date(b.created_at).toLocaleString()}
                </p>
              </div>

              <Link
                to={`/bookings/${b.id}`}
                className="inline-flex items-center justify-center rounded bg-surface-container-high hover:bg-surface border border-outline-variant text-on-surface px-4 py-2 font-label text-label-md transition-colors duration-state-change"
              >
                View Details
              </Link>
            </article>
          ))}
        </div>
      )}
    </main>
  );
}
