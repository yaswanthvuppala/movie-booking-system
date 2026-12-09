import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { getMovies } from '../api/client';
import { useAuth } from '../context/AuthContext';
import MoviePoster from '../components/MoviePoster';

const CITIES = ['All', 'Bangalore', 'Mumbai', 'Delhi', 'Hyderabad'];

export default function HomePage() {
  const { city, setCity } = useAuth();
  const [movies, setMovies] = useState([]);
  const [selectedLang, setSelectedLang] = useState('All');
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError('');

    getMovies(city)
      .then((res) => {
        if (active) setMovies(res.movies || []);
      })
      .catch((err) => {
        if (active) setError(err.message);
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => { active = false; };
  }, [city]);

  const languages = ['All', ...new Set(movies.map((m) => m.language).filter(Boolean))];

  const filteredMovies = movies.filter((m) => {
    const matchesLang = selectedLang === 'All' || m.language === selectedLang;
    const matchesSearch = !search.trim() || m.title.toLowerCase().includes(search.trim().toLowerCase());
    return matchesLang && matchesSearch;
  });

  const featured = filteredMovies[0] || movies[0];

  return (
    <main className="flex-1 max-w-7xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col gap-8">
      {/* Hero Banner */}
      <section className="relative rounded-lg overflow-hidden border border-outline-variant bg-gradient-to-r from-surface-container-low via-surface-container to-primary-container/40 min-h-[280px] flex items-end justify-between gap-6">
        <div className="relative z-10 p-6 sm:p-10 max-w-2xl flex flex-col gap-4">
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex items-center gap-1.5 rounded-full bg-primary-container text-on-primary-container border border-primary/40 px-3 py-1 font-label text-label-sm uppercase">
              <span className="w-1.5 h-1.5 rounded-full bg-primary" aria-hidden="true" />
              NOW SHOWING
            </span>
            {featured && (
              <span className="rounded-full bg-surface-container/90 border border-outline-variant text-on-surface-variant px-3 py-1 font-label text-label-sm tabular-nums">
                {featured.language} · {featured.duration_minutes} min
              </span>
            )}
          </div>

          <h1 className="font-display text-display-lg-mobile sm:text-display-lg text-on-surface">
            {featured ? featured.title : 'Discover Movies in Your City'}
          </h1>

          <p className="font-body text-body-lg text-on-surface-variant max-w-prose">
            {featured?.description || 'Browse live showtimes, pick your exact seats, and lock your booking in seconds.'}
          </p>

          {featured && (
            <div className="flex flex-wrap items-center gap-3 pt-1">
              <Link
                to={`/movies/${featured.id}/shows`}
                className="inline-flex items-center justify-center gap-2 rounded bg-primary hover:bg-primary-hover text-on-primary px-5 py-2.5 font-label text-label-lg transition-colors duration-state-change"
              >
                <span className="material-symbols-outlined text-title-md" aria-hidden="true">confirmation_number</span>
                <span>Book Tickets</span>
              </Link>
            </div>
          )}
        </div>

        {featured?.poster_url && (
          <div className="hidden md:block shrink-0 w-44 aspect-[2/3] m-6 rounded-md overflow-hidden border border-outline-variant shadow-lg">
            <MoviePoster title={featured.title} language={featured.language} posterUrl={featured.poster_url} />
          </div>
        )}
      </section>

      {/* City Filter Bar + Language Pills + Search */}
      <section aria-label="Filter movies" className="flex flex-col gap-4 bg-surface-container border border-outline-variant rounded-md p-4">
        <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-4">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-label text-label-md text-on-surface-variant mr-1">City:</span>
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

          <div className="relative w-full lg:w-64">
            <span className="material-symbols-outlined text-title-md text-on-surface-variant absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none">
              search
            </span>
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search movies..."
              className="w-full rounded bg-surface border border-outline-variant text-on-surface placeholder-on-surface-variant pl-10 pr-3.5 py-2 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
            />
          </div>
        </div>

        {languages.length > 1 && (
          <div className="flex flex-wrap items-center gap-2 pt-2 border-t border-outline-variant">
            <span className="font-label text-label-md text-on-surface-variant mr-1">Language:</span>
            {languages.map((lang) => (
              <button
                key={lang}
                type="button"
                onClick={() => setSelectedLang(lang)}
                className={`px-3 py-1 rounded-full font-label text-label-sm transition-colors duration-state-change ${
                  selectedLang === lang
                    ? 'bg-surface-container-high border border-primary text-on-surface'
                    : 'bg-surface border border-outline-variant text-on-surface-variant hover:text-on-surface'
                }`}
              >
                {lang}
              </button>
            ))}
          </div>
        )}
      </section>

      {error && (
        <div className="rounded-md bg-danger-container border border-danger/40 p-4 font-body text-body-md text-on-danger-container">
          {error}
        </div>
      )}

      {/* Movies Grid */}
      {loading ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
          {[1, 2, 3, 4].map((n) => (
            <div key={n} className="h-96 rounded-md bg-surface-container border border-outline-variant animate-pulse" />
          ))}
        </div>
      ) : filteredMovies.length === 0 ? (
        <div className="rounded-md bg-surface-container border border-outline-variant p-10 text-center flex flex-col items-center gap-2">
          <span className="material-symbols-outlined text-headline-lg text-on-surface-variant">theaters</span>
          <p className="font-headline text-title-lg text-on-surface">No movies found</p>
          <p className="font-body text-body-md text-on-surface-variant">
            Try switching to "All Cities" or ask a Platform Admin / Partner to add movies and shows.
          </p>
        </div>
      ) : (
        <section className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
          {filteredMovies.map((movie) => (
            <article
              key={movie.id}
              className="rounded-md bg-surface-container border border-outline-variant overflow-hidden flex flex-col hover:border-outline transition-colors duration-state-change"
            >
              <div className="aspect-[2/3] border-b border-outline-variant">
                <MoviePoster title={movie.title} language={movie.language} posterUrl={movie.poster_url} />
              </div>

              <div className="p-4 flex-1 flex flex-col justify-between gap-4">
                <div className="flex flex-col gap-1.5">
                  <h2 className="font-headline text-title-md text-on-surface line-clamp-1">{movie.title}</h2>
                  <p className="font-body text-body-sm text-on-surface-variant tabular-nums">
                    {movie.duration_minutes} min
                    {movie.release_date ? ` · ${movie.release_date.slice(0, 10)}` : ''}
                  </p>
                  {movie.description && (
                    <p className="font-body text-body-sm text-on-surface-variant line-clamp-2 pt-1">
                      {movie.description}
                    </p>
                  )}
                </div>

                <Link
                  to={`/movies/${movie.id}/shows`}
                  className="w-full inline-flex items-center justify-center gap-2 rounded bg-primary hover:bg-primary-hover text-on-primary py-2.5 font-label text-label-md transition-colors duration-state-change"
                >
                  <span className="material-symbols-outlined text-body-lg" aria-hidden="true">confirmation_number</span>
                  <span>Book Tickets</span>
                </Link>
              </div>
            </article>
          ))}
        </section>
      )}
    </main>
  );
}
