import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { getMovies, getMovieShows } from '../api/client';
import { useAuth } from '../context/AuthContext';
import MoviePoster from '../components/MoviePoster';

const CITIES = ['All', 'Bangalore', 'Mumbai', 'Delhi', 'Hyderabad'];

export default function ShowtimesPage() {
  const { id: movieId } = useParams();
  const { city, setCity } = useAuth();

  const [movie, setMovie] = useState(null);
  const [shows, setShows] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError('');

    Promise.all([getMovies(), getMovieShows(movieId, city)])
      .then(([moviesRes, showsRes]) => {
        if (!active) return;
        const found = (moviesRes.movies || []).find((m) => m.id === movieId) || null;
        setMovie(found);
        setShows(showsRes.shows || []);
      })
      .catch((err) => {
        if (active) setError(err.message);
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => { active = false; };
  }, [movieId, city]);

  // Group shows by theatre_id, then by screen_id
  const theatresMap = new Map();
  shows.forEach((show) => {
    if (!theatresMap.has(show.theatre_id)) {
      theatresMap.set(show.theatre_id, {
        theatre_id: show.theatre_id,
        theatre_name: show.theatre_name,
        theatre_address: show.theatre_address,
        city: show.city,
        screens: new Map(),
      });
    }
    const theatre = theatresMap.get(show.theatre_id);
    if (!theatre.screens.has(show.screen_id)) {
      theatre.screens.set(show.screen_id, {
        screen_id: show.screen_id,
        screen_name: show.screen_name,
        items: [],
      });
    }
    theatre.screens.get(show.screen_id).items.push(show);
  });

  const theatres = Array.from(theatresMap.values());

  function formatTimeRange(startIso, endIso) {
    const fmt = (iso) =>
      new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false });
    return `${fmt(startIso)} - ${fmt(endIso)}`;
  }

  function formatDate(iso) {
    return new Date(iso).toLocaleDateString([], { weekday: 'short', month: 'short', day: 'numeric' });
  }

  return (
    <main className="flex-1 max-w-7xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col gap-8">
      <div className="flex items-center gap-2 text-on-surface-variant">
        <Link to="/" className="inline-flex items-center gap-1.5 hover:text-on-surface transition-colors duration-state-change font-label text-label-md">
          <span className="material-symbols-outlined text-body-lg" aria-hidden="true">arrow_back</span>
          <span>Back to Movies</span>
        </Link>
        <span>/</span>
        <span className="font-body text-body-md text-on-surface">{movie?.title || 'Showtimes'}</span>
      </div>

      {movie && (
        <section className="rounded-md bg-surface-container border border-outline-variant p-6 flex flex-col md:flex-row gap-6 items-start">
          <div className="w-32 sm:w-40 shrink-0 aspect-[2/3] rounded overflow-hidden border border-outline-variant">
            <MoviePoster title={movie.title} language={movie.language} posterUrl={movie.poster_url} />
          </div>
          <div className="flex-1 flex flex-col gap-3">
            <div className="flex flex-wrap items-center gap-2">
              <span className="rounded-full bg-surface-container-high border border-outline-variant text-on-surface px-3 py-1 font-label text-label-sm">
                {movie.language}
              </span>
              <span className="rounded-full bg-surface-container-high border border-outline-variant text-on-surface-variant px-3 py-1 font-label text-label-sm tabular-nums">
                {movie.duration_minutes} min
              </span>
              {movie.release_date && (
                <span className="rounded-full bg-surface-container-high border border-outline-variant text-on-surface-variant px-3 py-1 font-label text-label-sm tabular-nums">
                  Released {movie.release_date.slice(0, 10)}
                </span>
              )}
            </div>
            <h1 className="font-headline text-headline-lg text-on-surface">{movie.title}</h1>
            {movie.description && (
              <p className="font-body text-body-lg text-on-surface-variant max-w-prose">{movie.description}</p>
            )}
          </div>
        </section>
      )}

      {/* City Filter */}
      <section className="flex flex-wrap items-center justify-between gap-4 bg-surface-container border border-outline-variant rounded-md p-4">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-label text-label-md text-on-surface-variant mr-1">Filter by City:</span>
          {CITIES.map((c) => (
            <button
              key={c}
              type="button"
              onClick={() => setCity(c)}
              className={`px-3.5 py-1.5 rounded-full font-label text-label-md transition-colors duration-state-change ${
                city === c
                  ? 'bg-primary text-on-primary'
                  : 'bg-surface border border-outline-variant text-on-surface-variant hover:text-on-surface'
              }`}
            >
              {c === 'All' ? 'All Cities' : c}
            </button>
          ))}
        </div>
      </section>

      {error && (
        <div className="rounded-md bg-danger-container border border-danger/40 p-4 font-body text-body-md text-on-danger-container">
          {error}
        </div>
      )}

      {loading ? (
        <div className="flex flex-col gap-4">
          {[1, 2].map((n) => (
            <div key={n} className="h-40 rounded-md bg-surface-container border border-outline-variant animate-pulse" />
          ))}
        </div>
      ) : theatres.length === 0 ? (
        <div className="rounded-md bg-surface-container border border-outline-variant p-10 text-center flex flex-col items-center gap-2">
          <span className="material-symbols-outlined text-headline-lg text-on-surface-variant">schedule</span>
          <p className="font-headline text-title-lg text-on-surface">No showtimes scheduled</p>
          <p className="font-body text-body-md text-on-surface-variant">
            No shows found for this movie{city !== 'All' ? ` in ${city}` : ''}.
          </p>
        </div>
      ) : (
        <section className="flex flex-col gap-5">
          {theatres.map((theatre) => (
            <article
              key={theatre.theatre_id}
              className="rounded-md bg-surface-container border border-outline-variant p-6 flex flex-col gap-5"
            >
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2 pb-4 border-b border-outline-variant">
                <div>
                  <h2 className="font-headline text-title-lg text-on-surface">{theatre.theatre_name}</h2>
                  <p className="font-body text-body-md text-on-surface-variant">
                    {theatre.theatre_address} · {theatre.city}
                  </p>
                </div>
                <span className="font-label text-label-md text-on-surface-variant">
                  {theatre.screens.size} {theatre.screens.size === 1 ? 'Screen' : 'Screens'}
                </span>
              </div>

              <div className="flex flex-col gap-4">
                {Array.from(theatre.screens.values()).map((screen) => (
                  <div key={screen.screen_id} className="flex flex-col sm:flex-row sm:items-center gap-4">
                    <div className="w-48 shrink-0 font-label text-label-lg text-on-surface">
                      {screen.screen_name}
                    </div>
                    <div className="flex flex-wrap items-center gap-3">
                      {screen.items.map((show) => (
                        <Link
                          key={show.id}
                          to={`/shows/${show.id}/seats`}
                          state={{ movie, show }}
                          className="px-4 py-2 rounded bg-surface hover:bg-primary hover:border-primary border border-success/50 text-on-surface transition-colors duration-state-change flex flex-col items-center"
                        >
                          <span className="font-label text-label-md tabular-nums">
                            {formatTimeRange(show.start_time, show.end_time)}
                          </span>
                          <span className="font-body text-body-sm text-on-surface-variant">
                            {formatDate(show.start_time)}
                          </span>
                        </Link>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            </article>
          ))}
        </section>
      )}
    </main>
  );
}
