import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { motion } from 'framer-motion';
import { getMovies, getMovieShows } from '../api/client';
import { useAuth } from '../context/AuthContext';
import { SPRING_PILL } from '../lib/motion';
import MoviePoster from '../components/MoviePoster';
import GlassCard from '../components/ui/GlassCard';
import Button from '../components/ui/Button';
import Alert from '../components/ui/Alert';

function toLocalDateKey(input) {
  const d = input instanceof Date ? input : new Date(input);
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

function addDays(date, days) {
  const next = new Date(date);
  next.setDate(next.getDate() + days);
  return next;
}

export default function ShowtimesPage() {
  const { id: movieId } = useParams();
  const { city, cities, setCity } = useAuth();
  const cityOptions = ['All', ...cities];

  const [movie, setMovie] = useState(null);
  const [shows, setShows] = useState([]);
  const [dateFilter, setDateFilter] = useState('4days');
  const [customDate, setCustomDate] = useState('');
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

    return () => {
      active = false;
    };
  }, [movieId, city]);

  const todayStart = new Date();
  todayStart.setHours(0, 0, 0, 0);
  const todayKey = toLocalDateKey(todayStart);
  const tomorrowKey = toLocalDateKey(addDays(todayStart, 1));

  const upcomingShows = shows.filter((s) => new Date(s.start_time) >= todayStart);
  const effectiveShows = upcomingShows.length > 0 ? upcomingShows : shows;

  const defaultWindowEnd = addDays(todayStart, 4);
  const hasShowInTodayWindow = effectiveShows.some((s) => {
    const d = new Date(s.start_time);
    return d >= todayStart && d < defaultWindowEnd;
  });

  let startDate = todayStart;
  if (!hasShowInTodayWindow && effectiveShows.length > 0) {
    startDate = new Date(effectiveShows[0].start_time);
    startDate.setHours(0, 0, 0, 0);
  }

  const defaultDays = Array.from({ length: 4 }, (_, idx) => addDays(startDate, idx));
  const defaultDayKeys = defaultDays.map((d) => toLocalDateKey(d));
  const defaultDaySet = new Set(defaultDayKeys);

  const showCountByDate = new Map();
  effectiveShows.forEach((s) => {
    const k = toLocalDateKey(s.start_time);
    showCountByDate.set(k, (showCountByDate.get(k) || 0) + 1);
  });

  const extraDateKeys = Array.from(showCountByDate.keys())
    .filter((k) => !defaultDaySet.has(k))
    .sort();
  const hasMoreDates = extraDateKeys.length > 0;

  const filteredShows = effectiveShows.filter((s) => {
    const key = toLocalDateKey(s.start_time);
    if (dateFilter === '4days') return defaultDaySet.has(key);
    if (dateFilter === 'all') return true;
    return key === dateFilter;
  });

  const theatresMap = new Map();
  filteredShows.forEach((show) => {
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
    return `${fmt(startIso)} – ${fmt(endIso)}`;
  }

  function formatDate(iso) {
    return new Date(iso).toLocaleDateString([], { weekday: 'short', month: 'short', day: 'numeric' });
  }

  function formatDayPillLabel(d) {
    const key = toLocalDateKey(d);
    if (key === todayKey) return 'Today';
    if (key === tomorrowKey) return 'Tomorrow';
    return d.toLocaleDateString([], { weekday: 'short', month: 'short', day: 'numeric' });
  }

  return (
    <main className="flex-1 max-w-7xl w-full mx-auto px-4 sm:px-6 py-8 sm:py-10 flex flex-col gap-8">
      <div className="flex items-center gap-2 text-on-surface-variant">
        <Link
          to="/movies"
          className="inline-flex items-center gap-1.5 hover:text-on-surface transition-colors duration-state-change font-label text-label-md"
        >
          <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
            arrow_back
          </span>
          <span>Back to Movies</span>
        </Link>
        <span>/</span>
        <span className="font-body text-body-md text-on-surface truncate">{movie?.title || 'Showtimes'}</span>
      </div>

      {/* Movie Header Card */}
      {movie && (
        <GlassCard strong as="section" className="relative overflow-hidden p-6 sm:p-8 flex flex-col md:flex-row gap-6 sm:gap-8 items-start">
          <div
            aria-hidden="true"
            className="pointer-events-none absolute -top-24 -right-24 w-72 h-72 rounded-full bg-primary/20 blur-[100px]"
          />
          <div className="relative z-10 w-32 sm:w-44 shrink-0 aspect-[2/3] rounded-md overflow-hidden border border-white/15 shadow-glass">
            <MoviePoster title={movie.title} language={movie.language} posterUrl={movie.poster_url} />
          </div>
          <div className="relative z-10 flex-1 flex flex-col gap-3.5">
            <div className="flex flex-wrap items-center gap-2">
              <span className="rounded-full bg-primary-container border border-primary/35 text-on-primary-container px-3 py-1 font-label text-label-sm">
                {movie.language}
              </span>
              <span className="rounded-full bg-white/[0.06] border border-white/10 text-on-surface-variant px-3 py-1 font-mono text-label-sm tabular-nums">
                {movie.duration_minutes} min
              </span>
              {movie.release_date && (
                <span className="rounded-full bg-white/[0.06] border border-white/10 text-on-surface-variant px-3 py-1 font-mono text-label-sm tabular-nums">
                  Released {movie.release_date.slice(0, 10)}
                </span>
              )}
              {movie.rating && (
                <span className="rounded-full bg-cyan/10 border border-cyan/30 text-cyan px-3 py-1 font-mono text-label-sm">
                  {movie.rating}
                </span>
              )}
            </div>
            <h1 className="font-display text-display-lg-mobile sm:text-headline-lg text-on-surface">{movie.title}</h1>
            {movie.description && (
              <p className="font-body text-body-lg text-on-surface-variant max-w-prose leading-relaxed">
                {movie.description}
              </p>
            )}
          </div>
        </GlassCard>
      )}

      {/* City & Date Filters */}
      <GlassCard as="section" aria-label="Showtime filters" className="p-5 flex flex-col gap-4">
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
                    layoutId="showtimes-city-pill"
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

        <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-3 pt-4 border-t border-white/10">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-label text-label-md text-on-surface-variant mr-1">Date:</span>

            <button
              type="button"
              onClick={() => {
                setDateFilter('4days');
                setCustomDate('');
              }}
              className={`relative px-3.5 py-1.5 rounded-full font-label text-label-md transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97] ${
                dateFilter === '4days'
                  ? 'text-on-primary'
                  : 'bg-white/[0.04] border border-white/10 text-on-surface-variant hover:text-on-surface'
              }`}
            >
              {dateFilter === '4days' && (
                <motion.span
                  layoutId="showtimes-date-pill"
                  transition={SPRING_PILL}
                  className="absolute inset-0 rounded-full bg-primary shadow-violet-glow"
                  aria-hidden="true"
                />
              )}
              <span className="relative z-10">Next 4 Days</span>
            </button>

            {defaultDays.map((d) => {
              const key = toLocalDateKey(d);
              const count = showCountByDate.get(key) || 0;
              const isSelected = dateFilter === key;
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() => {
                    setDateFilter(key);
                    setCustomDate('');
                  }}
                  className={`relative px-3.5 py-1.5 rounded-full font-label text-label-md transition-[transform,color,background-color,border-color,opacity] ease-ios-micro duration-state-change active:scale-[0.97] inline-flex items-center gap-1.5 ${
                    isSelected
                      ? 'text-on-primary'
                      : count > 0
                      ? 'bg-white/[0.05] border border-white/15 text-on-surface hover:border-cyan/50'
                      : 'bg-white/[0.02] border border-white/5 text-on-surface-variant opacity-55 hover:opacity-100'
                  }`}
                >
                  {isSelected && (
                    <motion.span
                      layoutId="showtimes-date-pill"
                      transition={SPRING_PILL}
                      className="absolute inset-0 rounded-full bg-primary shadow-violet-glow"
                      aria-hidden="true"
                    />
                  )}
                  <span className="relative z-10">{formatDayPillLabel(d)}</span>
                  <span className="relative z-10 font-mono text-label-sm opacity-80">({count})</span>
                </button>
              );
            })}

            {hasMoreDates && (
              <button
                type="button"
                onClick={() => {
                  setDateFilter('all');
                  setCustomDate('');
                }}
                className={`relative px-3.5 py-1.5 rounded-full font-label text-label-md transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97] ${
                  dateFilter === 'all'
                    ? 'text-on-primary'
                    : 'bg-white/[0.04] border border-white/10 text-on-surface-variant hover:text-on-surface'
                }`}
              >
                {dateFilter === 'all' && (
                  <motion.span
                    layoutId="showtimes-date-pill"
                    transition={SPRING_PILL}
                    className="absolute inset-0 rounded-full bg-primary shadow-violet-glow"
                    aria-hidden="true"
                  />
                )}
                <span className="relative z-10">All Upcoming ({effectiveShows.length})</span>
              </button>
            )}
          </div>

          {hasMoreDates && (
            <div className="flex flex-wrap items-center gap-2.5">
              <span className="rounded-full bg-primary-container border border-primary/35 text-on-primary-container px-2.5 py-1 font-label text-label-sm">
                +{extraDateKeys.length} more {extraDateKeys.length === 1 ? 'date' : 'dates'}
              </span>
              <label className="flex items-center gap-2">
                <span className="font-label text-label-sm text-on-surface-variant">Select Date:</span>
                <input
                  type="date"
                  min={toLocalDateKey(startDate)}
                  value={customDate}
                  onChange={(e) => {
                    const val = e.target.value;
                    setCustomDate(val);
                    setDateFilter(val || '4days');
                  }}
                  className="rounded-sm bg-bg-secondary/90 border border-white/15 text-on-surface px-3 py-1.5 text-body-sm font-mono focus:border-primary focus:ring-2 focus:ring-primary/25 focus:outline-none"
                />
              </label>
            </div>
          )}
        </div>
      </GlassCard>

      {error && <Alert type="error">{error}</Alert>}

      {/* Theatres & Showtimes */}
      {loading ? (
        <div className="flex flex-col gap-4">
          {[1, 2].map((n) => (
            <div key={n} className="h-44 rounded-lg cb-glass animate-pulse" />
          ))}
        </div>
      ) : theatres.length === 0 ? (
        <GlassCard className="p-12 text-center flex flex-col items-center gap-3">
          <span className="material-symbols-outlined text-headline-lg text-primary-soft" aria-hidden="true">
            schedule
          </span>
          <h2 className="font-headline text-title-lg text-on-surface">No showtimes scheduled</h2>
          <p className="font-body text-body-md text-on-surface-variant max-w-md">
            No shows found for this movie{city !== 'All' ? ` in ${city}` : ''}
            {dateFilter !== '4days' && dateFilter !== 'all' ? ` on ${dateFilter}` : ' in the selected 4-day window'}.
          </p>
          {hasMoreDates && dateFilter === '4days' && (
            <Button variant="secondary" size="sm" onClick={() => setDateFilter('all')} className="mt-1">
              Show All Upcoming Dates
            </Button>
          )}
        </GlassCard>
      ) : (
        <section aria-label="Available theatres and showtimes" className="flex flex-col gap-5">
          {theatres.map((theatre) => (
            <GlassCard key={theatre.theatre_id} as="article" className="p-6 flex flex-col gap-5">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2 pb-4 border-b border-white/10">
                <div className="flex flex-col gap-1">
                  <h2 className="font-headline text-title-lg text-on-surface">{theatre.theatre_name}</h2>
                  <p className="font-body text-body-md text-on-surface-variant inline-flex items-center gap-1.5">
                    <span className="material-symbols-outlined text-[16px] text-cyan" aria-hidden="true">
                      location_on
                    </span>
                    <span>
                      {theatre.theatre_address} · {theatre.city}
                    </span>
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  <span className="rounded-full bg-white/[0.06] border border-white/10 px-3 py-1 font-label text-label-sm text-on-surface-variant">
                    {theatre.screens.size} {theatre.screens.size === 1 ? 'Screen' : 'Screens'}
                  </span>
                </div>
              </div>

              <div className="flex flex-col gap-4">
                {Array.from(theatre.screens.values()).map((screen) => (
                  <div key={screen.screen_id} className="flex flex-col sm:flex-row sm:items-center gap-4">
                    <div className="w-48 shrink-0 flex items-center gap-2">
                      <span className="w-2 h-2 rounded-full bg-primary-soft" aria-hidden="true" />
                      <span className="font-label text-label-lg text-on-surface">{screen.screen_name}</span>
                    </div>
                    <div className="flex flex-wrap items-center gap-3">
                      {screen.items.map((show) => (
                        <Link
                          key={show.id}
                          to={`/shows/${show.id}/seats`}
                          state={{ movie, show }}
                          className="group px-4 py-2.5 rounded bg-white/[0.04] hover:bg-primary border border-cyan/35 hover:border-primary-soft text-on-surface transition-[transform,background-color,border-color,box-shadow] ease-ios-micro duration-state-change active:scale-[0.97] hover:shadow-violet-glow flex flex-col items-center min-w-[132px]"
                        >
                          <span className="font-mono text-label-md tabular-nums">
                            {formatTimeRange(show.start_time, show.end_time)}
                          </span>
                          <span className="font-body text-body-sm text-on-surface-variant group-hover:text-on-primary/90">
                            {formatDate(show.start_time)}
                          </span>
                        </Link>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            </GlassCard>
          ))}
        </section>
      )}
    </main>
  );
}
