import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { getMyBookings } from '../api/client';
import MoviePoster from '../components/MoviePoster';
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

  function formatSeatList(b) {
    if (b.seats && b.seats.length > 0) {
      return b.seats.map((s) => `${s.row_label}${s.seat_number}`).join(', ');
    }
    return `${b.seat_ids?.length || 0} Seat(s)`;
  }

  return (
    <main className="flex-1 max-w-5xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col gap-6">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h1 className="font-headline text-headline-lg text-on-surface">My Bookings</h1>
          <p className="font-body text-body-md text-on-surface-variant">
            Review your active holds, confirmed tickets, and past reservations.
          </p>
        </div>
        <Link to="/" className="cb-btn-primary px-4 py-2 text-label-md">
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
            <div key={n} className="h-28 cb-card animate-pulse" />
          ))}
        </div>
      ) : bookings.length === 0 ? (
        <div className="cb-card p-10 text-center flex flex-col items-center gap-2">
          <span className="material-symbols-outlined text-headline-lg text-on-surface-variant">confirmation_number</span>
          <p className="font-headline text-title-lg text-on-surface">No bookings yet</p>
          <p className="font-body text-body-md text-on-surface-variant">Pick a movie and select your seats to create a booking.</p>
        </div>
      ) : (
        <div className="flex flex-col gap-4">
          {bookings.map((b) => (
            <article
              key={b.id}
              className="cb-card p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4 hover:border-outline transition-colors duration-state-change"
            >
              <div className="flex items-start sm:items-center gap-4">
                <div className="w-14 shrink-0 aspect-[2/3] rounded overflow-hidden border border-outline-variant">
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
                      {b.theatre_name}{b.city ? `, ${b.city}` : ''}{b.screen_name ? ` · ${b.screen_name}` : ''}
                    </p>
                  )}

                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 font-body text-body-sm text-on-surface-variant tabular-nums">
                    {b.show_start_time && (
                      <span>{new Date(b.show_start_time).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })}</span>
                    )}
                    <span>·</span>
                    <span className="font-mono text-on-surface">Seats: {formatSeatList(b)}</span>
                    <span>·</span>
                    <span className="font-label text-on-surface">₹{Number(b.total_amount).toLocaleString('en-IN')}</span>
                    <span>·</span>
                    <span className="font-mono text-mono-sm opacity-75">Ref #{b.id.slice(0, 8).toUpperCase()}</span>
                  </div>
                </div>
              </div>

              <Link to={`/bookings/${b.id}`} className="cb-btn-secondary shrink-0">
                View Details
              </Link>
            </article>
          ))}
        </div>
      )}
    </main>
  );
}
