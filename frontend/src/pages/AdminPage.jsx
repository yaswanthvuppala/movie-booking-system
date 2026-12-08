import { useEffect, useState } from 'react';
import {
  createAdminMovie,
  getAdminTheatres,
  getMovies,
  updateTheatreStatus,
} from '../api/client';
import StatusBadge from '../components/StatusBadge';

export default function AdminPage() {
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
    loadAdminData();
  }, []);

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
      };
      const created = await createAdminMovie(payload);
      setMovies((prev) => [created, ...prev]);
      setTitle('');
      setDescription('');
      setReleaseDate('');
      setMessage({ type: 'success', text: `Movie "${created.title}" added to catalog.` });
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    }
  }

  const sidebarBtn = (id, icon, label) => (
    <button
      type="button"
      onClick={() => { setTab(id); setMessage({ type: '', text: '' }); }}
      className={`w-full flex items-center gap-3 px-3.5 py-2.5 rounded text-left transition-colors duration-state-change ${
        tab === id
          ? 'bg-surface-container border border-outline-variant text-on-surface'
          : 'text-on-surface-variant hover:text-on-surface hover:bg-surface-container/60'
      }`}
    >
      <span className={`material-symbols-outlined text-title-md ${tab === id ? 'text-primary' : ''}`} aria-hidden="true">
        {icon}
      </span>
      <span className="font-label text-label-lg">{label}</span>
    </button>
  );

  return (
    <div className="flex-1 max-w-7xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col lg:flex-row gap-8">
      <aside className="w-full lg:w-60 shrink-0 flex flex-col gap-2">
        <span className="font-label text-label-sm text-on-surface-variant uppercase px-3 pb-1">Admin Console</span>
        {sidebarBtn('approvals', 'verified_user', 'Theatre Approvals')}
        {sidebarBtn('movies', 'movie_edit', 'Movies Catalog')}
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
                Review partner theatre submissions and manage ACTIVE or SUSPENDED status.
              </p>
            </div>

            <div className="w-full overflow-x-auto rounded-md bg-surface-container border border-outline-variant">
              <table className="w-full text-left border-collapse">
                <thead className="bg-surface-container-low border-b border-outline-variant">
                  <tr>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">Theatre Name</th>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">City</th>
                    <th className="px-5 py-3.5 font-label text-label-md text-on-surface">Partner ID</th>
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
                        <td className="px-5 py-4 font-body text-body-md text-on-surface">{t.name}</td>
                        <td className="px-5 py-4 font-body text-body-md text-on-surface-variant">{t.city}</td>
                        <td className="px-5 py-4 font-mono text-mono-sm text-on-surface-variant">
                          {t.partner_id.slice(0, 8)}…
                        </td>
                        <td className="px-5 py-4">
                          <StatusBadge value={t.status} />
                        </td>
                        <td className="px-5 py-4 text-right">
                          <div className="inline-flex items-center gap-2">
                            <button
                              type="button"
                              onClick={() => handleStatusChange(t.id, 'ACTIVE')}
                              className="rounded bg-success-container hover:bg-success/30 border border-success/40 text-on-success-container px-3 py-1 font-label text-label-sm transition-colors duration-state-change"
                            >
                              Approve
                            </button>
                            <button
                              type="button"
                              onClick={() => handleStatusChange(t.id, 'SUSPENDED')}
                              className="rounded bg-danger-container hover:bg-danger/30 border border-danger/40 text-on-danger-container px-3 py-1 font-label text-label-sm transition-colors duration-state-change"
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

            <form onSubmit={handleCreateMovie} className="rounded-md bg-surface-container border border-outline-variant p-6 flex flex-col gap-5">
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
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  />
                </label>

                <label className="flex flex-col gap-1.5 sm:col-span-2">
                  <span className="font-label text-label-md text-on-surface">Description</span>
                  <textarea
                    rows={3}
                    value={description}
                    onChange={(e) => setDescription(e.target.value)}
                    placeholder="Synopsis shown on Movie Showtimes page..."
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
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
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md font-mono focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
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
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  />
                </label>

                <label className="flex flex-col gap-1.5 sm:col-span-2">
                  <span className="font-label text-label-md text-on-surface">Release Date (YYYY-MM-DD)</span>
                  <input
                    type="date"
                    value={releaseDate}
                    onChange={(e) => setReleaseDate(e.target.value)}
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md font-mono focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  />
                </label>
              </div>

              <div className="flex justify-end">
                <button
                  type="submit"
                  className="rounded bg-primary hover:bg-primary-hover text-on-primary px-6 py-2.5 font-label text-label-lg transition-colors duration-state-change"
                >
                  Add Movie to Catalog
                </button>
              </div>
            </form>

            {movies.length > 0 && (
              <div className="rounded-md bg-surface-container border border-outline-variant p-5 flex flex-col gap-3">
                <h3 className="font-headline text-title-md text-on-surface">Current Catalog ({movies.length})</h3>
                <div className="divide-y divide-outline-variant">
                  {movies.map((m) => (
                    <div key={m.id} className="py-3 flex items-center justify-between gap-4">
                      <div>
                        <p className="font-label text-label-lg text-on-surface">{m.title}</p>
                        <p className="font-body text-body-sm text-on-surface-variant">
                          {m.language} · {m.duration_minutes} min
                        </p>
                      </div>
                      <span className="font-mono text-mono-sm text-on-surface-variant">{m.id.slice(0, 8)}…</span>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </section>
        )}
      </main>
    </div>
  );
}
