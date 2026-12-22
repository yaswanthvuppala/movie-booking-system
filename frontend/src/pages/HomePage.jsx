import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { motion } from 'framer-motion';
import { getMovies } from '../api/client';
import { useAuth } from '../context/AuthContext';
import { SPRING_PILL } from '../lib/motion';
import MoviePoster from '../components/MoviePoster';
import GlassCard from '../components/ui/GlassCard';
import Button from '../components/ui/Button';
import Alert from '../components/ui/Alert';

export default function HomePage() {
  const { city, cities, setCity } = useAuth();
  const cityOptions = ['All', ...cities];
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

    return () => {
      active = false;
    };
  }, [city]);

  const languages = ['All', ...new Set(movies.map((m) => m.language).filter(Boolean))];

  const filteredMovies = movies.filter((m) => {
    const matchesLang = selectedLang === 'All' || m.language === selectedLang;
    const matchesSearch = !search.trim() || m.title.toLowerCase().includes(search.trim().toLowerCase());
    return matchesLang && matchesSearch;
  });

  const featured = filteredMovies[0] || movies[0];
  const hasActiveFilters = city !== 'All' || selectedLang !== 'All' || search.trim() !== '';

  function resetFilters() {
    setCity('All');
    setSelectedLang('All');
    setSearch('');
  }

  return (
    <main className="flex-1 max-w-7xl w-full mx-auto px-4 sm:px-6 py-8 sm:py-10 flex flex-col gap-8">
      {/* Page Header */}
      <div className="flex flex-col sm:flex-row sm:items-end justify-between gap-4">
        <div className="flex flex-col gap-1.5">
          <span className="font-label text-label-sm uppercase tracking-widest text-cyan">
            Explore Movies
          </span>
          <h1 className="font-headline text-headline-lg text-on-surface">
            Now Showing{city !== 'All' ? ` in ${city}` : ''}
          </h1>
        </div>
        <p className="font-mono text-mono-sm text-on-surface-variant">
          {loading ? 'Loading catalog...' : `${filteredMovies.length} ${filteredMovies.length === 1 ? 'movie' : 'movies'} found`}
        </p>
      </div>

      {/* Featured Spotlight */}
      <GlassCard strong className="relative overflow-hidden p-6 sm:p-8 flex flex-col md:flex-row items-start md:items-center justify-between gap-8">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-20 -left-16 w-72 h-72 rounded-full bg-primary/20 blur-[90px]"
        />
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -bottom-24 right-10 w-64 h-64 rounded-full bg-cyan/10 blur-[90px]"
        />

        <div className="relative z-10 max-w-2xl flex flex-col gap-4">
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex items-center gap-1.5 rounded-full bg-primary-container border border-primary/40 text-on-primary-container px-3 py-1 font-label text-label-sm uppercase">
              <span className="w-1.5 h-1.5 rounded-full bg-cyan" aria-hidden="true" />
              Featured Release
            </span>
            {featured && (
              <span className="rounded-full bg-white/[0.06] border border-white/10 text-on-surface-variant px-3 py-1 font-label text-label-sm tabular-nums">
                {featured.language} · {featured.duration_minutes} min
              </span>
            )}
            {featured?.rating && (
              <span className="rounded-full bg-cyan/10 border border-cyan/30 text-cyan px-3 py-1 font-mono text-label-sm">
                {featured.rating}
              </span>
            )}
          </div>

          <h2 className="font-display text-display-lg-mobile sm:text-display-lg text-on-surface">
            {featured ? featured.title : 'Discover Movies in Your City'}
          </h2>

          <p className="font-body text-body-lg text-on-surface-variant max-w-prose">
            {featured?.description || 'Browse live showtimes, pick your exact seats, and lock your booking in seconds.'}
          </p>

          {featured && (
            <div className="flex flex-wrap items-center gap-3 pt-1">
              <Button as={Link} to={`/movies/${featured.id}/shows`} size="lg">
                <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
                  confirmation_number
                </span>
                <span>Book Tickets</span>
              </Button>
            </div>
          )}
        </div>

        {featured && (
          <Link
            to={`/movies/${featured.id}/shows`}
            className="hidden md:block relative z-10 shrink-0 w-44 aspect-[2/3] rounded-md overflow-hidden border border-white/15 shadow-glass group transition-transform ease-ios-micro duration-surface-enter hover:-translate-y-0.5 active:scale-[0.97]"
          >
            <MoviePoster title={featured.title} language={featured.language} posterUrl={featured.poster_url} />
          </Link>
        )}
      </GlassCard>

      {/* Glassmorphic City Filter, Language Pills & Search */}
      <GlassCard as="section" aria-label="Filter movies" className="p-5 flex flex-col gap-4">
        <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-4">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-label text-label-md text-on-surface-variant mr-1 inline-flex items-center gap-1">
              <span className="material-symbols-outlined text-[16px] text-cyan" aria-hidden="true">
                location_on
              </span>
              City:
            </span>
            {cityOptions.map((c) => {
              const isSelected = city === c;
              return (
                <button
                  key={c}
                  type="button"
                  onClick={() => setCity(c)}
                  className={`relative px-3.5 py-1.5 rounded-full font-label text-label-md transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97] ${
                    isSelected
                      ? 'text-on-primary'
                      : 'bg-white/[0.04] border border-white/10 text-on-surface-variant hover:text-on-surface hover:bg-white/[0.08]'
                  }`}
                >
                  {isSelected && (
                    <motion.span
                      layoutId="home-city-pill"
                      transition={SPRING_PILL}
                      className="absolute inset-0 rounded-full bg-primary shadow-violet-glow border border-primary-soft/30"
                      aria-hidden="true"
                    />
                  )}
                  <span className="relative z-10">{c === 'All' ? 'All Cities' : c}</span>
                </button>
              );
            })}
          </div>

          <div className="relative w-full lg:w-72">
            <span
              className="material-symbols-outlined text-[18px] text-on-surface-variant absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none"
              aria-hidden="true"
            >
              search
            </span>
            <input
              id="movie-search"
              name="search"
              type="text"
              aria-label="Search movies"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search movies by title..."
              className="cb-input pl-10 pr-9"
            />
            {search && (
              <button
                type="button"
                aria-label="Clear search"
                onClick={() => setSearch('')}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 text-on-surface-variant hover:text-on-surface p-1"
              >
                <span className="material-symbols-outlined text-[16px]" aria-hidden="true">close</span>
              </button>
            )}
          </div>
        </div>

        {languages.length > 1 && (
          <div className="flex flex-wrap items-center gap-2 pt-3 border-t border-white/10">
            <span className="font-label text-label-md text-on-surface-variant mr-1">Language:</span>
            {languages.map((lang) => {
              const isSelected = selectedLang === lang;
              return (
                <button
                  key={lang}
                  type="button"
                  onClick={() => setSelectedLang(lang)}
                  className={`relative px-3.5 py-1 rounded-full font-label text-label-sm transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97] ${
                    isSelected
                      ? 'text-cyan'
                      : 'bg-white/[0.04] border border-white/10 text-on-surface-variant hover:text-on-surface hover:bg-white/[0.08]'
                  }`}
                >
                  {isSelected && (
                    <motion.span
                      layoutId="home-lang-pill"
                      transition={SPRING_PILL}
                      className="absolute inset-0 rounded-full bg-cyan/15 border border-cyan/40 backdrop-blur-md"
                      aria-hidden="true"
                    />
                  )}
                  <span className="relative z-10">{lang}</span>
                </button>
              );
            })}
          </div>
        )}
      </GlassCard>

      {error && <Alert type="error">{error}</Alert>}

      {/* Movies Grid */}
      {loading ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
          {[1, 2, 3, 4].map((n) => (
            <div key={n} className="h-[430px] rounded-lg cb-glass animate-pulse" />
          ))}
        </div>
      ) : filteredMovies.length === 0 ? (
        <GlassCard className="p-12 text-center flex flex-col items-center gap-3">
          <span className="material-symbols-outlined text-headline-lg text-primary-soft" aria-hidden="true">
            theaters
          </span>
          <h2 className="font-headline text-title-lg text-on-surface">No movies found</h2>
          <p className="font-body text-body-md text-on-surface-variant max-w-md">
            Try switching to All Cities, clearing your search query, or checking back when new showtimes are scheduled.
          </p>
          {hasActiveFilters && (
            <Button variant="secondary" size="sm" onClick={resetFilters} className="mt-2">
              Reset Filters
            </Button>
          )}
        </GlassCard>
      ) : (
        <section aria-label="Movies catalog" className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
          {filteredMovies.map((movie) => (
            <GlassCard
              key={movie.id}
              interactive
              as="article"
              className="overflow-hidden flex flex-col group"
            >
              <div className="aspect-[2/3] border-b border-white/10 overflow-hidden">
                <MoviePoster title={movie.title} language={movie.language} posterUrl={movie.poster_url} />
              </div>

              <div className="p-5 flex-1 flex flex-col justify-between gap-4">
                <div className="flex flex-col gap-1.5">
                  <h2 className="font-headline text-title-md text-on-surface line-clamp-1 group-hover:text-primary-soft transition-colors">
                    {movie.title}
                  </h2>
                  <p className="font-body text-body-sm text-on-surface-variant tabular-nums">
                    {movie.duration_minutes} min
                    {movie.release_date ? ` · ${movie.release_date.slice(0, 10)}` : ''}
                    {movie.rating ? ` · ${movie.rating}` : ''}
                  </p>
                  {movie.description && (
                    <p className="font-body text-body-sm text-on-surface-variant/90 line-clamp-2 pt-1">
                      {movie.description}
                    </p>
                  )}
                </div>

                <Button as={Link} to={`/movies/${movie.id}/shows`} size="sm" className="w-full">
                  <span className="material-symbols-outlined text-[17px]" aria-hidden="true">
                    confirmation_number
                  </span>
                  <span>Book Tickets</span>
                </Button>
              </div>
            </GlassCard>
          ))}
        </section>
      )}
    </main>
  );
}
