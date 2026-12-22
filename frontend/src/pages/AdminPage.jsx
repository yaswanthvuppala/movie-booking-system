import { useEffect, useState } from 'react';
import { AnimatePresence, motion } from 'framer-motion';
import {
  createAdminCity,
  createAdminMovie,
  getAdminTheatres,
  getMovies,
  loginUser,
  updateTheatreStatus,
  uploadMoviePoster,
} from '../api/client';
import { useAuth } from '../context/AuthContext';
import { PANEL_VARIANTS, SPRING_PILL } from '../lib/motion';
import MoviePoster from '../components/MoviePoster';
import StatusBadge from '../components/StatusBadge';
import GlassCard from '../components/ui/GlassCard';
import Button from '../components/ui/Button';
import Input from '../components/ui/Input';
import Alert from '../components/ui/Alert';
import Modal from '../components/ui/Modal';

export default function AdminPage() {
  const { user, saveAuth, cities, refreshCities } = useAuth();
  const isAdmin = user?.role === 'PLATFORM_ADMIN';

  // Dedicated /a/admin login state
  const [adminEmail, setAdminEmail] = useState('');
  const [adminPassword, setAdminPassword] = useState('');
  const [loginError, setLoginError] = useState('');
  const [loginLoading, setLoginLoading] = useState(false);

  const [tab, setTab] = useState('approvals');
  const [theatres, setTheatres] = useState([]);
  const [movies, setMovies] = useState([]);
  const [message, setMessage] = useState({ type: '', text: '' });

  // Approvals search & filter + suspend modal
  const [theatreSearch, setTheatreSearch] = useState('');
  const [theatreStatusFilter, setTheatreStatusFilter] = useState('ALL');
  const [suspendTarget, setSuspendTarget] = useState(null);

  // Create Movie modal + catalog search
  const [movieModalOpen, setMovieModalOpen] = useState(false);
  const [movieSearch, setMovieSearch] = useState('');
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [durationMinutes, setDurationMinutes] = useState('148');
  const [language, setLanguage] = useState('English');
  const [releaseDate, setReleaseDate] = useState('');
  const [posterUrl, setPosterUrl] = useState('');
  const [posterFile, setPosterFile] = useState(null);
  const [posterInputKey, setPosterInputKey] = useState(0);
  const [creatingMovie, setCreatingMovie] = useState(false);
  const [uploadingMovieId, setUploadingMovieId] = useState(null);

  // Add City form state
  const [newCityName, setNewCityName] = useState('');
  const [citySubmitting, setCitySubmitting] = useState(false);

  async function handleAdminLogin(e) {
    e.preventDefault();
    setLoginError('');
    setLoginLoading(true);
    try {
      const data = await loginUser(adminEmail, adminPassword);
      if (data.user?.role !== 'PLATFORM_ADMIN') {
        setLoginError('Access denied: administrator credentials are required.');
        setLoginLoading(false);
        return;
      }
      saveAuth(data);
      setAdminPassword('');
    } catch (err) {
      setLoginError(err.message);
    } finally {
      setLoginLoading(false);
    }
  }

  async function loadAdminData() {
    try {
      const [tRes, mRes] = await Promise.all([getAdminTheatres(), getMovies()]);
      setTheatres(tRes.theatres || []);
      setMovies(mRes.movies || []);
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    }
  }

  useEffect(() => {
    if (isAdmin) {
      loadAdminData();
      refreshCities();
    }
  }, [isAdmin, refreshCities]);

  if (!isAdmin) {
    return (
      <main className="relative flex-1 flex items-center justify-center px-4 py-12 overflow-hidden">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-24 left-1/2 -translate-x-1/2 w-96 h-96 rounded-full bg-primary/20 blur-[130px]"
        />
        <GlassCard strong as="section" className="relative w-full max-w-md p-7 sm:p-9 flex flex-col gap-6">
          <div className="flex flex-col items-center gap-2.5 text-center">
            <span className="w-12 h-12 rounded-full bg-primary-container border border-primary/40 text-primary-soft flex items-center justify-center shadow-violet-glow">
              <span className="material-symbols-outlined text-headline-md" aria-hidden="true">
                admin_panel_settings
              </span>
            </span>
            <h1 className="font-headline text-headline-md text-on-surface">Admin Portal Sign In</h1>
            <p className="font-body text-body-md text-on-surface-variant">
              Restricted to CineBook platform administrators.
            </p>
          </div>

          {user && (
            <Alert type="warning">
              Currently signed in as <strong>{user.email}</strong> ({user.role}). Sign in with an administrator account to switch sessions.
            </Alert>
          )}

          {loginError && <Alert type="error">{loginError}</Alert>}

          <form onSubmit={handleAdminLogin} className="flex flex-col gap-5">
            <Input
              label="Admin Email"
              name="email"
              autoComplete="email"
              icon="mail"
              type="email"
              required
              value={adminEmail}
              onChange={(e) => setAdminEmail(e.target.value)}
              placeholder="admin@cinebook.in"
            />

            <Input
              label="Password"
              name="password"
              autoComplete="current-password"
              icon="lock"
              type="password"
              allowTogglePassword
              required
              value={adminPassword}
              onChange={(e) => setAdminPassword(e.target.value)}
              placeholder="Enter admin password"
            />

            <Button type="submit" loading={loginLoading} size="lg" className="w-full">
              {loginLoading ? 'Verifying...' : 'Sign In to Admin Console'}
            </Button>
          </form>
        </GlassCard>
      </main>
    );
  }

  async function handleStatusChange(theatreId, status) {
    setMessage({ type: '', text: '' });
    try {
      const updated = await updateTheatreStatus(theatreId, status);
      setTheatres((prev) => prev.map((t) => (t.id === theatreId ? updated : t)));
      setSuspendTarget(null);
      setMessage({ type: 'success', text: `${updated.name} marked as ${updated.status}.` });
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
      setSuspendTarget(null);
    }
  }

  async function handleCreateMovie(e) {
    e.preventDefault();
    setMessage({ type: '', text: '' });
    setCreatingMovie(true);
    try {
      const payload = {
        title,
        description,
        duration_minutes: Number(durationMinutes),
        language,
        ...(releaseDate ? { release_date: releaseDate } : {}),
        ...(posterUrl.trim() ? { poster_url: posterUrl.trim() } : {}),
      };
      let created = await createAdminMovie(payload);
      if (posterFile) {
        try {
          created = await uploadMoviePoster(created.id, posterFile);
        } catch (uploadErr) {
          setMovies((prev) => [created, ...prev]);
          setMovieModalOpen(false);
          setMessage({
            type: 'error',
            text: `Movie "${created.title}" created, but poster upload failed: ${uploadErr.message}`,
          });
          return;
        }
      }
      setMovies((prev) => [created, ...prev]);
      setTitle('');
      setDescription('');
      setReleaseDate('');
      setPosterUrl('');
      setPosterFile(null);
      setPosterInputKey((k) => k + 1);
      setMovieModalOpen(false);
      setMessage({ type: 'success', text: `Movie "${created.title}" added to catalog.` });
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    } finally {
      setCreatingMovie(false);
    }
  }

  async function handlePosterUpload(movieId, file) {
    if (!file) return;
    setMessage({ type: '', text: '' });
    setUploadingMovieId(movieId);
    try {
      const updated = await uploadMoviePoster(movieId, file);
      setMovies((prev) => prev.map((m) => (m.id === movieId ? updated : m)));
      setMessage({ type: 'success', text: `Poster updated for "${updated.title}".` });
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    } finally {
      setUploadingMovieId(null);
    }
  }

  async function handleAddCity(e) {
    e.preventDefault();
    const trimmed = newCityName.trim();
    if (!trimmed) return;
    setMessage({ type: '', text: '' });
    setCitySubmitting(true);
    try {
      const created = await createAdminCity(trimmed);
      setNewCityName('');
      await refreshCities();
      setMessage({ type: 'success', text: `City "${created.name}" added and available across CineBook.` });
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    } finally {
      setCitySubmitting(false);
    }
  }

  const pendingCount = theatres.filter((t) => t.status === 'PENDING_APPROVAL').length;
  const activeCount = theatres.filter((t) => t.status === 'ACTIVE').length;

  const filteredTheatres = theatres.filter((t) => {
    const matchesStatus = theatreStatusFilter === 'ALL' || t.status === theatreStatusFilter;
    const q = theatreSearch.trim().toLowerCase();
    const matchesQuery =
      !q ||
      t.name.toLowerCase().includes(q) ||
      t.city.toLowerCase().includes(q) ||
      (t.address || '').toLowerCase().includes(q);
    return matchesStatus && matchesQuery;
  });

  const filteredMovies = movies.filter((m) => {
    const q = movieSearch.trim().toLowerCase();
    return !q || m.title.toLowerCase().includes(q) || (m.language || '').toLowerCase().includes(q);
  });

  const sidebarBtn = (id, icon, label, badge = null) => {
    const isActive = tab === id;
    return (
      <button
        type="button"
        onClick={() => {
          setTab(id);
          setMessage({ type: '', text: '' });
        }}
        className={`relative flex items-center justify-between gap-3 px-4 py-2.5 rounded text-left transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97] whitespace-nowrap ${
          isActive
            ? 'text-on-surface'
            : 'text-on-surface-variant hover:text-on-surface hover:bg-white/[0.05]'
        }`}
      >
        {isActive && (
          <motion.span
            layoutId="admin-sidebar-pill"
            transition={SPRING_PILL}
            className="absolute inset-0 rounded bg-primary-container border border-primary/40 shadow-sm"
            aria-hidden="true"
          />
        )}
        <span className="relative z-10 flex items-center gap-3">
          <span
            className={`material-symbols-outlined text-[20px] ${isActive ? 'text-primary-soft' : ''}`}
            aria-hidden="true"
          >
            {icon}
          </span>
          <span className="font-label text-label-md">{label}</span>
        </span>
        {badge !== null && badge > 0 && (
          <span className="relative z-10 rounded-full bg-warning-container border border-warning/40 text-on-warning-container px-2 py-0.5 font-mono text-label-sm">
            {badge}
          </span>
        )}
      </button>
    );
  };

  return (
    <div className="flex-1 max-w-7xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col lg:flex-row gap-8">
      {/* Glassmorphic Sidebar */}
      <aside className="w-full lg:w-64 shrink-0">
        <GlassCard strong className="p-3 lg:p-4 flex lg:flex-col gap-2 overflow-x-auto lg:sticky lg:top-24">
          <span className="hidden lg:block font-label text-label-sm text-cyan uppercase tracking-widest px-3 pb-1">
            Admin Console
          </span>
          {sidebarBtn('approvals', 'verified_user', 'Theatre Approvals', pendingCount)}
          {sidebarBtn('movies', 'movie_edit', 'Movies Catalog')}
          {sidebarBtn('cities', 'location_city', 'Manage Cities')}
        </GlassCard>
      </aside>

      <main className="flex-1 flex flex-col gap-6 min-w-0">
        {/* KPI Summary Cards */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <GlassCard className="p-4">
            <span className="font-label text-label-sm uppercase text-on-surface-variant">Pending Approvals</span>
            <p className="font-mono text-headline-md text-on-warning-container tabular-nums mt-0.5">
              {pendingCount}
            </p>
          </GlassCard>
          <GlassCard className="p-4">
            <span className="font-label text-label-sm uppercase text-on-surface-variant">Active Theatres</span>
            <p className="font-mono text-headline-md text-on-success-container tabular-nums mt-0.5">
              {activeCount}
            </p>
          </GlassCard>
          <GlassCard className="p-4">
            <span className="font-label text-label-sm uppercase text-on-surface-variant">Catalog Movies</span>
            <p className="font-mono text-headline-md text-primary-soft tabular-nums mt-0.5">{movies.length}</p>
          </GlassCard>
          <GlassCard className="p-4">
            <span className="font-label text-label-sm uppercase text-on-surface-variant">Active Cities</span>
            <p className="font-mono text-headline-md text-cyan tabular-nums mt-0.5">{cities.length}</p>
          </GlassCard>
        </div>

        {message.text && <Alert type={message.type}>{message.text}</Alert>}

        <AnimatePresence mode="wait" initial={false}>
        {/* Panel 1: Theatre Approvals */}
        {tab === 'approvals' && (
          <motion.section
            key="admin-approvals"
            variants={PANEL_VARIANTS}
            initial="initial"
            animate="animate"
            exit="exit"
            className="flex flex-col gap-5"
          >
            <div>
              <h1 className="font-headline text-headline-lg text-on-surface">Theatre Approvals</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                Review partner theatre submissions. New theatres require approval before partners can add screens or shows.
              </p>
            </div>

            <GlassCard className="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2">
                {['ALL', 'PENDING_APPROVAL', 'ACTIVE', 'SUSPENDED'].map((st) => {
                  const isActive = theatreStatusFilter === st;
                  return (
                    <button
                      key={st}
                      type="button"
                      onClick={() => setTheatreStatusFilter(st)}
                      className={`relative px-3 py-1.5 rounded-full font-label text-label-sm transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97] ${
                        isActive
                          ? 'text-on-primary'
                          : 'bg-white/[0.04] border border-white/10 text-on-surface-variant hover:text-on-surface'
                      }`}
                    >
                      {isActive && (
                        <motion.span
                          layoutId="admin-status-pill"
                          transition={SPRING_PILL}
                          className="absolute inset-0 rounded-full bg-primary shadow-violet-glow"
                          aria-hidden="true"
                        />
                      )}
                      <span className="relative z-10">{st === 'ALL' ? 'All' : st}</span>
                    </button>
                  );
                })}
              </div>
              <div className="w-full sm:w-64">
                <Input
                  icon="search"
                  placeholder="Search theatres or cities..."
                  value={theatreSearch}
                  onChange={(e) => setTheatreSearch(e.target.value)}
                />
              </div>
            </GlassCard>

            <GlassCard strong className="w-full overflow-x-auto">
              <table className="w-full text-left border-collapse">
                <thead className="bg-bg-secondary/80 border-b border-white/10">
                  <tr>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">Theatre</th>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">City</th>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">Address</th>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">Status</th>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface text-right">Actions</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-white/10">
                  {filteredTheatres.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="px-5 py-10 text-center font-body text-body-md text-on-surface-variant">
                        {theatres.length === 0 ? 'No partner theatres registered yet.' : 'No matching theatres found.'}
                      </td>
                    </tr>
                  ) : (
                    filteredTheatres.map((t) => (
                      <tr key={t.id} className="hover:bg-white/[0.03] transition-colors">
                        <td className="px-5 py-4 font-label text-label-lg text-on-surface">{t.name}</td>
                        <td className="px-5 py-4 font-body text-body-md text-on-surface-variant">{t.city}</td>
                        <td className="px-5 py-4 font-body text-body-sm text-on-surface-variant">{t.address}</td>
                        <td className="px-5 py-4">
                          <StatusBadge value={t.status} />
                        </td>
                        <td className="px-5 py-4 text-right">
                          <div className="inline-flex items-center gap-2">
                            <Button
                              variant="success"
                              size="sm"
                              disabled={t.status === 'ACTIVE'}
                              onClick={() => handleStatusChange(t.id, 'ACTIVE')}
                            >
                              Approve
                            </Button>
                            <Button
                              variant="danger"
                              size="sm"
                              disabled={t.status === 'SUSPENDED'}
                              onClick={() => setSuspendTarget(t)}
                            >
                              Suspend
                            </Button>
                          </div>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </GlassCard>
          </motion.section>
        )}

        {/* Panel 2: Movies Catalog */}
        {tab === 'movies' && (
          <motion.section
            key="admin-movies"
            variants={PANEL_VARIANTS}
            initial="initial"
            animate="animate"
            exit="exit"
            className="flex flex-col gap-5"
          >
            <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
              <div>
                <h1 className="font-headline text-headline-lg text-on-surface">Movies Catalog</h1>
                <p className="font-body text-body-md text-on-surface-variant">
                  Add new releases and manage posters across the global CineBook catalog.
                </p>
              </div>
              <Button onClick={() => setMovieModalOpen(true)}>
                <span className="material-symbols-outlined text-[18px]" aria-hidden="true">add</span>
                <span>Add Movie</span>
              </Button>
            </div>

            <GlassCard strong className="p-5 flex flex-col gap-4">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                <h2 className="font-headline text-title-md text-on-surface">
                  Current Catalog ({filteredMovies.length})
                </h2>
                <div className="w-full sm:w-64">
                  <Input
                    icon="search"
                    placeholder="Filter by title or language..."
                    value={movieSearch}
                    onChange={(e) => setMovieSearch(e.target.value)}
                  />
                </div>
              </div>

              {filteredMovies.length === 0 ? (
                <p className="py-8 text-center font-body text-body-md text-on-surface-variant">
                  No movies match your search.
                </p>
              ) : (
                <div className="divide-y divide-white/10">
                  {filteredMovies.map((m) => (
                    <div key={m.id} className="py-3.5 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
                      <div className="flex items-center gap-3.5">
                        <div className="w-11 shrink-0 aspect-[2/3] rounded-sm overflow-hidden border border-white/15">
                          <MoviePoster title={m.title} language={m.language} posterUrl={m.poster_url} compact />
                        </div>
                        <div>
                          <p className="font-label text-label-lg text-on-surface">{m.title}</p>
                          <p className="font-body text-body-sm text-on-surface-variant tabular-nums">
                            {m.language} · {m.duration_minutes} min
                            {m.release_date ? ` · ${m.release_date.slice(0, 10)}` : ''}
                          </p>
                        </div>
                      </div>
                      <label className="cursor-pointer inline-flex items-center justify-center gap-2 rounded-sm bg-white/[0.06] hover:bg-white/[0.11] border border-white/15 px-3.5 py-1.5 font-label text-label-sm text-on-surface transition-[transform,background-color,border-color] ease-ios-micro duration-state-change active:scale-[0.97]">
                        <span className="material-symbols-outlined text-[16px]" aria-hidden="true">upload</span>
                        <span>{uploadingMovieId === m.id ? 'Uploading...' : m.poster_url ? 'Change Poster' : 'Upload Poster'}</span>
                        <input
                          type="file"
                          accept="image/jpeg,image/png,image/webp"
                          disabled={uploadingMovieId === m.id}
                          onChange={(e) => {
                            const file = e.target.files?.[0];
                            e.target.value = '';
                            handlePosterUpload(m.id, file);
                          }}
                          className="sr-only"
                        />
                      </label>
                    </div>
                  ))}
                </div>
              )}
            </GlassCard>
          </motion.section>
        )}

        {/* Panel 3: Manage Cities */}
        {tab === 'cities' && (
          <motion.section
            key="admin-cities"
            variants={PANEL_VARIANTS}
            initial="initial"
            animate="animate"
            exit="exit"
            className="flex flex-col gap-5"
          >
            <div>
              <h1 className="font-headline text-headline-lg text-on-surface">Manage Cities</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                Add cities where CineBook operates. New cities immediately appear in Partner registration and Customer filters.
              </p>
            </div>

            <GlassCard strong as="form" onSubmit={handleAddCity} className="p-6 flex flex-col sm:flex-row sm:items-end gap-4">
              <Input
                label="City Name"
                icon="location_city"
                required
                maxLength={100}
                value={newCityName}
                onChange={(e) => setNewCityName(e.target.value)}
                placeholder="e.g. Chennai, Pune, Kolkata..."
                className="flex-1"
              />
              <Button type="submit" loading={citySubmitting} className="shrink-0">
                {citySubmitting ? 'Adding...' : '+ Add City'}
              </Button>
            </GlassCard>

            <GlassCard strong className="p-6 flex flex-col gap-4">
              <h2 className="font-headline text-title-md text-on-surface">Active Cities ({cities.length})</h2>
              <div className="flex flex-wrap gap-2.5">
                {cities.map((c) => (
                  <span
                    key={c}
                    className="inline-flex items-center gap-2 rounded-full bg-white/[0.05] border border-white/15 px-4 py-1.5 font-label text-label-md text-on-surface"
                  >
                    <span className="material-symbols-outlined text-[16px] text-cyan" aria-hidden="true">
                      location_on
                    </span>
                    <span>{c}</span>
                  </span>
                ))}
              </div>
            </GlassCard>
          </motion.section>
        )}
        </AnimatePresence>
      </main>

      {/* Suspend Confirmation Modal */}
      <Modal
        open={Boolean(suspendTarget)}
        onClose={() => setSuspendTarget(null)}
        title="Suspend Theatre?"
        subtitle={suspendTarget?.name || ''}
        footer={
          <>
            <Button variant="secondary" size="sm" onClick={() => setSuspendTarget(null)}>
              Cancel
            </Button>
            <Button
              variant="danger"
              size="sm"
              onClick={() => handleStatusChange(suspendTarget.id, 'SUSPENDED')}
            >
              Confirm Suspend
            </Button>
          </>
        }
      >
        <p>
          Suspending <strong>{suspendTarget?.name}</strong> ({suspendTarget?.city}) prevents adding new screens or shows
          until reactivated.
        </p>
      </Modal>

      {/* Add Movie Modal */}
      <Modal
        open={movieModalOpen}
        onClose={() => !creatingMovie && setMovieModalOpen(false)}
        title="Add Movie to Catalog"
        subtitle="Create a release that partner theatres can schedule."
        maxWidth="max-w-2xl"
      >
        <form onSubmit={handleCreateMovie} className="flex flex-col gap-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Input
              label="Title"
              required
              maxLength={200}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="e.g. Orbital Echoes"
              className="sm:col-span-2"
            />
            <label className="flex flex-col gap-1.5 sm:col-span-2">
              <span className="font-label text-label-md text-on-surface">Description</span>
              <textarea
                rows={3}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="Synopsis shown on Movie Showtimes page..."
                className="cb-input"
              />
            </label>
            <Input
              label="Duration (minutes)"
              type="number"
              min={1}
              required
              value={durationMinutes}
              onChange={(e) => setDurationMinutes(e.target.value)}
              inputClassName="font-mono"
            />
            <Input
              label="Language"
              required
              maxLength={50}
              value={language}
              onChange={(e) => setLanguage(e.target.value)}
              placeholder="English"
            />
            <Input
              label="Release Date"
              type="date"
              value={releaseDate}
              onChange={(e) => setReleaseDate(e.target.value)}
              inputClassName="font-mono"
            />
            <Input
              label="Poster URL (optional)"
              value={posterUrl}
              onChange={(e) => setPosterUrl(e.target.value)}
              placeholder="https://... or /uploads/posters/..."
            />
            <label className="flex flex-col gap-1.5 sm:col-span-2">
              <span className="font-label text-label-md text-on-surface">
                Or Upload Poster File (JPEG, PNG, WebP · max 10MB)
              </span>
              <input
                key={posterInputKey}
                type="file"
                accept="image/jpeg,image/png,image/webp"
                onChange={(e) => setPosterFile(e.target.files?.[0] || null)}
                className="w-full rounded bg-bg-secondary/85 border border-white/10 text-on-surface-variant px-3.5 py-2 text-body-md file:mr-4 file:rounded-sm file:border-0 file:bg-primary-container file:px-3 file:py-1.5 file:font-label file:text-label-sm file:text-on-primary-container hover:file:bg-primary/30"
              />
            </label>
          </div>
          <div className="flex justify-end gap-3 pt-3 border-t border-white/10">
            <Button
              variant="secondary"
              size="sm"
              disabled={creatingMovie}
              onClick={() => setMovieModalOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit" size="sm" loading={creatingMovie}>
              {creatingMovie ? 'Adding...' : 'Add Movie'}
            </Button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
