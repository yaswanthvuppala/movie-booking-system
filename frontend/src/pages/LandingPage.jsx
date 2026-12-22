import { useEffect, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { getMovies } from '../api/client';
import { useAuth } from '../context/AuthContext';
import MoviePoster from '../components/MoviePoster';
import GlassCard from '../components/ui/GlassCard';
import Button from '../components/ui/Button';
import Alert from '../components/ui/Alert';

const WHY_FEATURES = [
  {
    icon: 'bolt',
    title: 'Effortless Booking',
    description:
      'Move from browsing showtimes to reserving your seats in just a few focused clicks with zero clutter.',
    accent: 'text-primary-soft bg-primary-container border-primary/30',
  },
  {
    icon: 'event_seat',
    title: 'Real-Time Seat Selection',
    description:
      'Interactive theatre seat maps reflect live availability and hold your chosen seats while you confirm.',
    accent: 'text-cyan bg-cyan/10 border-cyan/30',
  },
  {
    icon: 'location_on',
    title: 'Discover Nearby Theatres',
    description:
      'Filter movies and upcoming showtimes by city to find screens and schedules near you immediately.',
    accent: 'text-primary-soft bg-primary-container border-primary/30',
  },
  {
    icon: 'verified_user',
    title: 'Secure Booking Experience',
    description:
      'Protected seat locks, clear reservation status, and instant booking records under your CineBook account.',
    accent: 'text-cyan bg-cyan/10 border-cyan/30',
  },
];

const HOW_IT_WORKS_STEPS = [
  {
    step: '01',
    icon: 'movie_filter',
    title: 'Discover a Movie',
    description: 'Browse active releases in your city, filter by language, and pick what fits your evening.',
  },
  {
    step: '02',
    icon: 'chair',
    title: 'Select Theatre and Seats',
    description: 'Choose a convenient showtime and pick exact seats directly from the live cinema floor map.',
  },
  {
    step: '03',
    icon: 'confirmation_number',
    title: 'Confirm Your Booking',
    description: 'Review your summary during your 5-minute seat hold and lock in your confirmed reservation.',
  },
];

export default function LandingPage() {
  const { city, cities } = useAuth();
  const location = useLocation();
  const [movies, setMovies] = useState([]);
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

  useEffect(() => {
    if (!location.hash) return;
    const id = location.hash.replace('#', '');
    const target = document.getElementById(id);
    if (target) {
      target.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }, [location.hash]);

  function scrollToHowItWorks() {
    const el = document.getElementById('how-it-works');
    if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }

  const featuredMovies = movies.slice(0, 4);
  const heroPrimaryMovie = movies[0] || null;
  const heroSecondaryMovie = movies[1] || null;

  return (
    <main className="flex-1 flex flex-col">
      {/* Section B: Hero */}
      <section className="relative overflow-hidden pt-10 pb-16 sm:pt-14 sm:pb-24">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-24 left-1/2 -translate-x-1/2 w-[780px] h-[360px] rounded-full bg-primary/20 blur-[120px]"
        />
        <div
          aria-hidden="true"
          className="pointer-events-none absolute top-24 right-[8%] w-72 h-72 rounded-full bg-cyan/10 blur-[100px]"
        />

        <div className="relative max-w-7xl mx-auto px-4 sm:px-6 grid grid-cols-1 lg:grid-cols-12 gap-12 items-center">
          {/* Left Copy */}
          <div className="lg:col-span-7 flex flex-col gap-6">
            <div className="inline-flex items-center gap-2 w-fit rounded-full cb-glass px-3.5 py-1.5">
              <span className="w-2 h-2 rounded-full bg-cyan shadow-cyan-glow" aria-hidden="true" />
              <span className="font-label text-label-sm uppercase tracking-wider text-on-surface-variant">
                {city !== 'All' ? `Now Booking in ${city}` : `Now Booking Across ${cities.length} Cities`}
              </span>
            </div>

            <h1 className="font-display text-display-xl text-on-surface tracking-tight">
              Your Next Movie Night{' '}
              <span className="bg-gradient-to-r from-primary-soft via-on-surface to-cyan bg-clip-text text-transparent">
                Starts Here.
              </span>
            </h1>

            <p className="font-body text-body-lg text-on-surface-variant max-w-xl leading-relaxed">
              Discover the latest movies, explore nearby theatres, choose your favourite seats, and book your cinema experience effortlessly.
            </p>

            <div className="flex flex-wrap items-center gap-3.5 pt-2">
              <Button as={Link} to="/movies" size="lg">
                <span>Explore Movies</span>
                <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
                  arrow_forward
                </span>
              </Button>
              <Button variant="secondary" size="lg" onClick={scrollToHowItWorks}>
                <span className="material-symbols-outlined text-[20px] text-cyan" aria-hidden="true">
                  play_circle
                </span>
                <span>How It Works</span>
              </Button>
            </div>

            {/* Subtle glass metrics */}
            <div className="grid grid-cols-3 gap-3 sm:gap-4 pt-4 max-w-lg">
              <GlassCard className="p-3.5 rounded-md">
                <p className="font-mono text-title-lg text-on-surface tabular-nums">
                  {loading ? '—' : movies.length}
                </p>
                <p className="font-body text-body-sm text-on-surface-variant">
                  {city !== 'All' ? `Shows in ${city}` : 'Movies Listed'}
                </p>
              </GlassCard>
              <GlassCard className="p-3.5 rounded-md">
                <p className="font-mono text-title-lg text-cyan tabular-nums">{cities.length}</p>
                <p className="font-body text-body-sm text-on-surface-variant">Active Cities</p>
              </GlassCard>
              <GlassCard className="p-3.5 rounded-md">
                <p className="font-mono text-title-lg text-primary-soft tabular-nums">5 min</p>
                <p className="font-body text-body-sm text-on-surface-variant">Seat Hold Lock</p>
              </GlassCard>
            </div>
          </div>

          {/* Right: Cinematic Movie Poster Composition */}
          <div className="lg:col-span-5 relative flex items-center justify-center min-h-[410px] sm:min-h-[480px] pt-6 pb-10">
            <div
              aria-hidden="true"
              className="absolute inset-6 rounded-full bg-gradient-to-tr from-primary/25 via-transparent to-cyan/20 blur-3xl"
            />

            {/* Secondary backdrop poster card */}
            <div className="hidden sm:block absolute right-2 top-8 w-44 aspect-[2/3] rounded-lg overflow-hidden border border-white/15 shadow-glass rotate-6 opacity-80">
              {heroSecondaryMovie ? (
                <MoviePoster
                  title={heroSecondaryMovie.title}
                  language={heroSecondaryMovie.language}
                  posterUrl={heroSecondaryMovie.poster_url}
                />
              ) : (
                <div className="w-full h-full bg-gradient-to-br from-surface-elevated via-bg-secondary to-primary/20 p-4 flex flex-col justify-end">
                  <span className="font-label text-label-sm text-cyan uppercase">Live Showtimes</span>
                  <span className="font-headline text-title-md text-on-surface">Multiple Screens</span>
                </div>
              )}
            </div>

            {/* Primary focal poster card */}
            <div className="relative z-10 w-64 sm:w-72 aspect-[2/3] rounded-xl overflow-hidden border border-white/20 shadow-glass -rotate-2 animate-float-slow group transition-transform ease-ios-micro duration-surface-enter active:scale-[0.97]">
              {heroPrimaryMovie ? (
                <Link to={`/movies/${heroPrimaryMovie.id}/shows`} className="block w-full h-full">
                  <MoviePoster
                    title={heroPrimaryMovie.title}
                    language={heroPrimaryMovie.language}
                    posterUrl={heroPrimaryMovie.poster_url}
                    compact={!heroPrimaryMovie.poster_url}
                  />
                  <div className="absolute inset-x-0 bottom-0 p-4 bg-gradient-to-t from-bg-primary via-bg-primary/85 to-transparent">
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-primary/90 px-2.5 py-0.5 font-label text-label-sm text-on-primary mb-2">
                      Featured
                    </span>
                    <p className="font-headline text-title-md text-on-surface line-clamp-1">
                      {heroPrimaryMovie.title}
                    </p>
                    <p className="font-body text-body-sm text-on-surface-variant">
                      {heroPrimaryMovie.duration_minutes} min · Book Tickets
                    </p>
                  </div>
                </Link>
              ) : (
                <div className="w-full h-full bg-gradient-to-br from-primary/30 via-surface to-bg-secondary p-6 flex flex-col justify-between">
                  <span className="w-10 h-10 rounded-sm bg-white/10 border border-white/15 flex items-center justify-center text-cyan">
                    <span className="material-symbols-outlined text-[22px]" aria-hidden="true">theaters</span>
                  </span>
                  <div className="pb-4">
                    <p className="font-headline text-headline-md text-on-surface">Cinema Reimagined</p>
                    <p className="font-body text-body-sm text-on-surface-variant mt-1">
                      Browse live shows and reserve your seats in real time.
                    </p>
                  </div>
                </div>
              )}
            </div>

            {/* Floating Glass Info Card 1 (Top-left badge, clear of text) */}
            <GlassCard
              strong
              className="hidden sm:flex items-center gap-2.5 px-3.5 py-2 rounded-full absolute left-0 top-4 z-20"
            >
              <span className="w-2.5 h-2.5 rounded-full bg-cyan shadow-cyan-glow" aria-hidden="true" />
              <span className="font-mono text-mono-sm text-on-surface">Real-Time Availability</span>
            </GlassCard>

            {/* Floating Glass Info Card 2 (Bottom-right outside text area) */}
            <GlassCard
              strong
              className="hidden sm:flex items-center gap-3 px-4 py-3 rounded-md absolute right-0 bottom-0 z-20 max-w-[235px]"
            >
              <span className="w-9 h-9 rounded-sm bg-success-container border border-success/35 text-on-success-container flex items-center justify-center shrink-0">
                <span className="material-symbols-outlined text-[19px]" aria-hidden="true">
                  event_seat
                </span>
              </span>
              <div className="flex flex-col">
                <span className="font-label text-label-md text-on-surface">Live Seat Floor</span>
                <span className="font-body text-body-sm text-on-surface-variant">Instant lock protection</span>
              </div>
            </GlassCard>
          </div>
        </div>
      </section>

      {/* Section C: Featured Movies */}
      <section id="featured-movies" className="max-w-7xl w-full mx-auto px-4 sm:px-6 py-14 flex flex-col gap-8">
        <div className="flex flex-col sm:flex-row sm:items-end justify-between gap-4">
          <div className="flex flex-col gap-2">
            <span className="font-label text-label-sm uppercase tracking-widest text-cyan">
              Curated Now Showing
            </span>
            <h2 className="font-headline text-headline-lg text-on-surface">Stories Worth Watching</h2>
          </div>
          <Button as={Link} to="/movies" variant="secondary" size="sm">
            <span>View All Movies</span>
            <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
              arrow_forward
            </span>
          </Button>
        </div>

        {error && <Alert type="error">{error}</Alert>}

        {loading ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
            {[1, 2, 3, 4].map((n) => (
              <div key={n} className="h-[420px] rounded-lg cb-glass animate-pulse" />
            ))}
          </div>
        ) : featuredMovies.length === 0 ? (
          <GlassCard className="p-10 text-center flex flex-col items-center gap-3">
            <span className="material-symbols-outlined text-headline-lg text-primary-soft" aria-hidden="true">
              theaters
            </span>
            <h3 className="font-headline text-title-lg text-on-surface">No movies available yet</h3>
            <p className="font-body text-body-md text-on-surface-variant max-w-md">
              {city !== 'All'
                ? `No active screenings were found in ${city}. Try switching to All Cities or check back soon.`
                : 'Movies added by platform administrators will appear here automatically.'}
            </p>
            <Button as={Link} to="/movies" variant="secondary" size="sm" className="mt-1">
              Browse Movie Discovery
            </Button>
          </GlassCard>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
            {featuredMovies.map((movie) => (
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
                    <h3 className="font-headline text-title-md text-on-surface line-clamp-1 group-hover:text-primary-soft transition-colors">
                      {movie.title}
                    </h3>
                    <div className="flex flex-wrap items-center gap-2 font-body text-body-sm text-on-surface-variant tabular-nums">
                      <span>{movie.language}</span>
                      <span>·</span>
                      <span>{movie.duration_minutes} min</span>
                      {movie.rating && (
                        <>
                          <span>·</span>
                          <span className="text-cyan font-mono">{movie.rating}</span>
                        </>
                      )}
                    </div>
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
          </div>
        )}
      </section>

      {/* Section D: Why CineBook */}
      <section id="why-cinebook" className="max-w-7xl w-full mx-auto px-4 sm:px-6 py-14 flex flex-col gap-8">
        <div className="flex flex-col gap-2 max-w-2xl">
          <span className="font-label text-label-sm uppercase tracking-widest text-primary-soft">
            Why CineBook
          </span>
          <h2 className="font-headline text-headline-lg text-on-surface">
            Built for Fast, Confident Cinema Reservations
          </h2>
          <p className="font-body text-body-md text-on-surface-variant">
            Every detail from theatre discovery to seat locking is designed to stay clear, responsive, and reliable.
          </p>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-5">
          {WHY_FEATURES.map((item) => (
            <GlassCard key={item.title} interactive className="p-6 flex flex-col gap-4">
              <span className={`w-11 h-11 rounded border flex items-center justify-center ${item.accent}`}>
                <span className="material-symbols-outlined text-[22px]" aria-hidden="true">
                  {item.icon}
                </span>
              </span>
              <div className="flex flex-col gap-1.5">
                <h3 className="font-headline text-title-md text-on-surface">{item.title}</h3>
                <p className="font-body text-body-md text-on-surface-variant leading-relaxed">
                  {item.description}
                </p>
              </div>
            </GlassCard>
          ))}
        </div>
      </section>

      {/* Section E: How It Works */}
      <section id="how-it-works" className="max-w-7xl w-full mx-auto px-4 sm:px-6 py-14 flex flex-col gap-8">
        <div className="flex flex-col gap-2 max-w-2xl">
          <span className="font-label text-label-sm uppercase tracking-widest text-cyan">
            How It Works
          </span>
          <h2 className="font-headline text-headline-lg text-on-surface">
            Three Simple Steps to Your Seat
          </h2>
        </div>

        <div className="relative grid grid-cols-1 md:grid-cols-3 gap-6">
          <div
            aria-hidden="true"
            className="hidden md:block absolute top-11 left-[16%] right-[16%] h-px bg-gradient-to-r from-primary/50 via-cyan/50 to-primary/50"
          />
          {HOW_IT_WORKS_STEPS.map((s) => (
            <GlassCard key={s.step} className="relative p-6 flex flex-col gap-4">
              <div className="flex items-center justify-between">
                <span className="w-11 h-11 rounded-full bg-bg-secondary border border-primary/40 text-primary-soft flex items-center justify-center shadow-violet-glow">
                  <span className="material-symbols-outlined text-[22px]" aria-hidden="true">
                    {s.icon}
                  </span>
                </span>
                <span className="font-mono text-title-md text-cyan/90">{s.step}</span>
              </div>
              <div className="flex flex-col gap-1.5">
                <h3 className="font-headline text-title-lg text-on-surface">{s.title}</h3>
                <p className="font-body text-body-md text-on-surface-variant leading-relaxed">
                  {s.description}
                </p>
              </div>
            </GlassCard>
          ))}
        </div>
      </section>

      {/* Section F: Final CTA */}
      <section className="max-w-7xl w-full mx-auto px-4 sm:px-6 pt-6 pb-20">
        <GlassCard strong className="relative overflow-hidden p-8 sm:p-12 flex flex-col lg:flex-row lg:items-center justify-between gap-8">
          <div
            aria-hidden="true"
            className="pointer-events-none absolute -right-20 -bottom-24 w-80 h-80 rounded-full bg-primary/25 blur-[90px]"
          />
          <div className="relative flex flex-col gap-3 max-w-2xl">
            <h2 className="font-headline text-headline-lg sm:text-display-lg text-on-surface">
              Make Your Next Movie Night Unforgettable.
            </h2>
            <p className="font-body text-body-lg text-on-surface-variant">
              Browse live releases, compare showtimes across nearby screens, and reserve your preferred seats in seconds.
            </p>
          </div>
          <div className="relative shrink-0">
            <Button as={Link} to="/movies" size="lg">
              <span>Explore Movies</span>
              <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
                arrow_forward
              </span>
            </Button>
          </div>
        </GlassCard>
      </section>
    </main>
  );
}
