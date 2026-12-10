import { useEffect, useState } from 'react';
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
import MoviePoster from '../components/MoviePoster';
import StatusBadge from '../components/StatusBadge';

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

  // Create Movie form state
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [durationMinutes, setDurationMinutes] = useState('148');
  const [language, setLanguage] = useState('English');
  const [releaseDate, setReleaseDate] = useState('');
  const [posterUrl, setPosterUrl] = useState('');
  const [posterFile, setPosterFile] = useState(null);
  const [posterInputKey, setPosterInputKey] = useState(0);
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
      <main className="flex-1 flex items-center justify-center px-4 py-12">
        <section className="w-full max-w-md cb-card p-6 sm:p-8 flex flex-col gap-6">
          <div className="flex flex-col items-center gap-2 text-center">
            <span className="w-12 h-12 rounded-full bg-primary-container border border-primary/40 text-on-primary-container flex items-center justify-center">
              <span className="material-symbols-outlined text-headline-md" aria-hidden="true">admin_panel_settings</span>
            </span>
            <h1 className="font-headline text-headline-md text-on-surface">Admin Portal Sign In</h1>
            <p className="font-body text-body-md text-on-surface-variant">
              Restricted to CineBook platform administrators.
            </p>
          </div>

          {user && (
            <div className="rounded bg-warning-container border border-warning/40 px-4 py-3 font-body text-body-sm text-on-warning-container">
              Currently signed in as <strong>{user.email}</strong> ({user.role}). Sign in with an administrator account to switch sessions.
            </div>
          )}

          {loginError && (
            <div className="rounded bg-danger-container border border-danger/40 px-4 py-3 font-body text-body-md text-on-danger-container">
              {loginError}
            </div>
          )}

          <form onSubmit={handleAdminLogin} className="flex flex-col gap-5">
            <label className="flex flex-col gap-1.5">
              <span className="font-label text-label-md text-on-surface">Admin Email</span>
              <input
                type="email"
                required
                value={adminEmail}
                onChange={(e) => setAdminEmail(e.target.value)}
                placeholder="admin@cinebook.in"
                className="cb-input"
              />
            </label>

            <label className="flex flex-col gap-1.5">
              <span className="font-label text-label-md text-on-surface">Password</span>
              <input
                type="password"
                required
                value={adminPassword}
                onChange={(e) => setAdminPassword(e.target.value)}
                placeholder="Enter admin password"
                className="cb-input"
              />
            </label>

            <button type="submit" disabled={loginLoading} className="w-full cb-btn-primary py-3">
              {loginLoading ? 'Verifying...' : 'Sign In to Admin Console'}
            </button>
          </form>
        </section>
      </main>
    );
  }

  async function handleStatusChange(theatreId, status) {
    setMessage({ type: '', text: '' });
    try {
      const updated = await updateTheatreStatus(theatreId, status);
      setTheatres((prev) => prev.map((t) => (t.id === theatreId ? updated : t)));
      setMessage({ type: 'success', text: `${updated.name} marked as ${updated.status}.` });
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    }
  }

  async function handleCreateMovie(e) {
    e.preventDefault();
    setMessage({ type: '', text: '' });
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
          setMessage({ type: 'error', text: `Movie "${created.title}" created, but poster upload failed: ${uploadErr.message}` });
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
      setMessage({ type: 'success', text: `Movie "${created.title}" added to catalog.` });
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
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

  const sidebarBtn = (id, icon, label, badge = null) => (
    <button
      type="button"
      onClick={() => { setTab(id); setMessage({ type: '', text: '' }); }}
      className={`w-full flex items-center justify-between gap-3 px-3.5 py-2.5 rounded text-left transition-colors duration-state-change ${
        tab === id
          ? 'bg-surface-container border border-outline-variant text-on-surface shadow-sm'
          : 'text-on-surface-variant hover:text-on-surface hover:bg-surface-container/60'
      }`}
    >
      <span className="flex items-center gap-3">
        <span className={`material-symbols-outlined text-title-md ${tab === id ? 'text-primary' : ''}`} aria-hidden="true">
          {icon}
        </span>
        <span className="font-label text-label-lg">{label}</span>
      </span>
      {badge !== null && badge > 0 && (
        <span className="rounded-full bg-warning-container border border-warning/40 text-on-warning-container px-2 py-0.5 font-mono text-label-sm">
          {badge}
        </span>
      )}
    </button>
  );

  return (
    <div className="flex-1 max-w-7xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col lg:flex-row gap-8">
      <aside className="w-full lg:w-64 shrink-0 flex flex-col gap-2">
        <span className="font-label text-label-sm text-on-surface-variant uppercase px-3 pb-1">Admin Console</span>
        {sidebarBtn('approvals', 'verified_user', 'Theatre Approvals', pendingCount)}
        {sidebarBtn('movies', 'movie_edit', 'Movies Catalog')}
        {sidebarBtn('cities', 'location_city', 'Manage Cities')}
      </aside>

      <main className="flex-1 flex flex-col gap-6">
        {message.text && (
          <div
            className={`rounded-md border p-4 font-body text-body-md ${
              message.type === 'success'
                ? 'bg-success-container border-success/40 text-on-success-container'
                : 'bg-danger-container border-danger/40 text-on-danger-container'
            }`}
          >
            {message.text}
          </div>
        )}

        {/* Panel 1: Theatre Approvals */}
        {tab === 'approvals' && (
          <section className="flex flex-col gap-6">
            <div>
              <h1 className="font-headline text-headline-lg text-on-surface">Theatre Approvals</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                Review partner theatre submissions. New theatres require admin approval before partners can add screens or shows.
              </p>
            </div>

            <div className="w-full overflow-x-auto cb-card">
              <table className="w-full text-left border-collapse">
                <thead className="bg-surface-container-low border-b border-outline-variant">
                  <tr>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">Theatre</th>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">City</th>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">Address</th>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">Status</th>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface text-right">Actions</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-outline-variant">
                  {theatres.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="px-5 py-8 text-center font-body text-body-md text-on-surface-variant">
                        No partner theatres registered yet.
                      </td>
                    </tr>
                  ) : (
                    theatres.map((t) => (
                      <tr key={t.id} className="hover:bg-surface-container-high/40 transition-colors duration-state-change">
                        <td className="px-5 py-4 font-label text-label-lg text-on-surface">{t.name}</td>
                        <td className="px-5 py-4 font-body text-body-md text-on-surface-variant">{t.city}</td>
                        <td className="px-5 py-4 font-body text-body-sm text-on-surface-variant">{t.address}</td>
                        <td className="px-5 py-4">
                          <StatusBadge value={t.status} />
                        </td>
                        <td className="px-5 py-4 text-right">
                          <div className="inline-flex items-center gap-2">
                            <button
                              type="button"
                              disabled={t.status === 'ACTIVE'}
                              onClick={() => handleStatusChange(t.id, 'ACTIVE')}
                              className="rounded bg-success-container hover:bg-success/30 border border-success/40 text-on-success-container px-3 py-1 font-label text-label-sm transition-colors duration-state-change disabled:opacity-40 disabled:cursor-not-allowed"
                            >
                              Approve
                            </button>
                            <button
                              type="button"
                              disabled={t.status === 'SUSPENDED'}
                              onClick={() => handleStatusChange(t.id, 'SUSPENDED')}
                              className="rounded bg-danger-container hover:bg-danger/30 border border-danger/40 text-on-danger-container px-3 py-1 font-label text-label-sm transition-colors duration-state-change disabled:opacity-40 disabled:cursor-not-allowed"
                            >
                              Suspend
                            </button>
                          </div>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </section>
        )}

        {/* Panel 2: Movies Catalog */}
        {tab === 'movies' && (
          <section className="flex flex-col gap-6">
            <div>
              <h1 className="font-headline text-headline-lg text-on-surface">Movies Catalog</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                Add new releases to the global CineBook catalog for partner theatres to schedule.
              </p>
            </div>

            <form onSubmit={handleCreateMovie} className="cb-card p-6 flex flex-col gap-5">
              <h2 className="font-headline text-title-lg text-on-surface">Create Movie</h2>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <label className="flex flex-col gap-1.5 sm:col-span-2">
                  <span className="font-label text-label-md text-on-surface">Title</span>
                  <input
                    type="text"
                    required
                    maxLength={200}
                    value={title}
                    onChange={(e) => setTitle(e.target.value)}
                    placeholder="e.g. Orbital Echoes"
                    className="cb-input"
                  />
                </label>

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

                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Duration (minutes)</span>
                  <input
                    type="number"
                    min={1}
                    required
                    value={durationMinutes}
                    onChange={(e) => setDurationMinutes(e.target.value)}
                    className="cb-input font-mono"
                  />
                </label>

                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Language</span>
                  <input
                    type="text"
                    required
                    maxLength={50}
                    value={language}
                    onChange={(e) => setLanguage(e.target.value)}
                    placeholder="English"
                    className="cb-input"
                  />
                </label>

                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Release Date (YYYY-MM-DD)</span>
                  <input
                    type="date"
                    value={releaseDate}
                    onChange={(e) => setReleaseDate(e.target.value)}
                    className="cb-input font-mono"
                  />
                </label>

                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Poster URL (optional)</span>
                  <input
                    type="text"
                    value={posterUrl}
                    onChange={(e) => setPosterUrl(e.target.value)}
                    placeholder="https://... or /uploads/posters/..."
                    className="cb-input"
                  />
                </label>

                <label className="flex flex-col gap-1.5 sm:col-span-2">
                  <span className="font-label text-label-md text-on-surface">Or Upload Poster File (JPEG, PNG, WebP · max 10MB)</span>
                  <input
                    key={posterInputKey}
                    type="file"
                    accept="image/jpeg,image/png,image/webp"
                    onChange={(e) => setPosterFile(e.target.files?.[0] || null)}
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface-variant px-3.5 py-2 text-body-md file:mr-4 file:rounded file:border-0 file:bg-primary-container file:px-3 file:py-1.5 file:font-label file:text-label-sm file:text-on-primary-container hover:file:bg-primary/30"
                  />
                </label>
              </div>

              <div className="flex justify-end">
                <button type="submit" className="cb-btn-primary">
                  Add Movie to Catalog
                </button>
              </div>
            </form>

            {movies.length > 0 && (
              <div className="cb-card p-5 flex flex-col gap-3">
                <h3 className="font-headline text-title-md text-on-surface">Current Catalog ({movies.length})</h3>
                <div className="divide-y divide-outline-variant">
                  {movies.map((m) => (
                    <div key={m.id} className="py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
                      <div className="flex items-center gap-3.5">
                        <div className="w-10 shrink-0 aspect-[2/3] rounded overflow-hidden border border-outline-variant">
                          <MoviePoster title={m.title} language={m.language} posterUrl={m.poster_url} compact />
                        </div>
                        <div>
                          <p className="font-label text-label-lg text-on-surface">{m.title}</p>
                          <p className="font-body text-body-sm text-on-surface-variant">
                            {m.language} · {m.duration_minutes} min
                          </p>
                        </div>
                      </div>
                      <div className="flex items-center gap-3">
                        <label className="cursor-pointer cb-btn-secondary px-3 py-1.5 text-label-sm">
                          {uploadingMovieId === m.id ? 'Uploading...' : m.poster_url ? 'Change Poster' : 'Upload Poster'}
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
                    </div>
                  ))}
                </div>
              </div>
            )}
          </section>
        )}

        {/* Panel 3: Manage Cities */}
        {tab === 'cities' && (
          <section className="flex flex-col gap-6">
            <div>
              <h1 className="font-headline text-headline-lg text-on-surface">Manage Cities</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                Add cities where CineBook operates. New cities immediately appear in Partner theatre registration and Customer filters.
              </p>
            </div>

            <form onSubmit={handleAddCity} className="cb-card p-6 flex flex-col sm:flex-row sm:items-end gap-4">
              <label className="flex-1 flex flex-col gap-1.5">
                <span className="font-label text-label-md text-on-surface">City Name</span>
                <input
                  type="text"
                  required
                  maxLength={100}
                  value={newCityName}
                  onChange={(e) => setNewCityName(e.target.value)}
                  placeholder="e.g. Chennai, Pune, Kolkata..."
                  className="cb-input"
                />
              </label>
              <button type="submit" disabled={citySubmitting} className="cb-btn-primary shrink-0">
                {citySubmitting ? 'Adding...' : '+ Add City'}
              </button>
            </form>

            <div className="cb-card p-6 flex flex-col gap-4">
              <h2 className="font-headline text-title-md text-on-surface">Active Cities ({cities.length})</h2>
              <div className="flex flex-wrap gap-2.5">
                {cities.map((c) => (
                  <span
                    key={c}
                    className="inline-flex items-center gap-2 rounded-full bg-surface border border-outline-variant px-4 py-1.5 font-label text-label-md text-on-surface"
                  >
                    <span className="material-symbols-outlined text-body-lg text-primary" aria-hidden="true">location_on</span>
                    <span>{c}</span>
                  </span>
                ))}
              </div>
            </div>
          </section>
        )}
      </main>
    </div>
  );
}
