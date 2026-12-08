import { useEffect, useState } from 'react';
import {
  createPartnerScreen,
  createPartnerShow,
  createPartnerTheatre,
  getMovies,
  getPartnerTheatres,
} from '../api/client';
import StatusBadge from '../components/StatusBadge';

export default function PartnerPage() {
  const [tab, setTab] = useState('theatres');
  const [theatres, setTheatres] = useState([]);
  const [movies, setMovies] = useState([]);
  const [message, setMessage] = useState({ type: '', text: '' });

  // Create Theatre form state
  const [theatreName, setTheatreName] = useState('');
  const [theatreAddress, setTheatreAddress] = useState('');
  const [theatreCity, setTheatreCity] = useState('Bangalore');

  // Add Screen + Seat Builder state
  const [selectedTheatreId, setSelectedTheatreId] = useState('');
  const [screenName, setScreenName] = useState('');
  const [rowLabel, setRowLabel] = useState('A');
  const [seatCount, setSeatCount] = useState(8);
  const [seatType, setSeatType] = useState('regular');
  const [seatRows, setSeatRows] = useState([
    { row_label: 'A', count: 8, seat_type: 'regular' },
    { row_label: 'B', count: 8, seat_type: 'premium' },
  ]);

  // Schedule Show form state
  const [showMovieId, setShowMovieId] = useState('');
  const [showScreenId, setShowScreenId] = useState('');
  const [startTime, setStartTime] = useState('');
  const [endTime, setEndTime] = useState('');
  const [price, setPrice] = useState('250');

  async function loadPartnerData() {
    try {
      const [tRes, mRes] = await Promise.all([getPartnerTheatres(), getMovies()]);
      const tList = tRes.theatres || [];
      const mList = mRes.movies || [];
      setTheatres(tList);
      setMovies(mList);

      if (tList.length > 0 && !selectedTheatreId) {
        setSelectedTheatreId(tList[0].id);
      }
      if (mList.length > 0 && !showMovieId) {
        setShowMovieId(mList[0].id);
      }
      const activeScreens = tList
        .filter((t) => t.status === 'ACTIVE')
        .flatMap((t) => (t.screens || []).map((sc) => sc.id));
      if (activeScreens.length > 0 && !showScreenId) {
        setShowScreenId(activeScreens[0]);
      }
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    }
  }

  useEffect(() => {
    loadPartnerData();
  }, []);

  async function handleCreateTheatre(e) {
    e.preventDefault();
    setMessage({ type: '', text: '' });
    try {
      await createPartnerTheatre({ name: theatreName, address: theatreAddress, city: theatreCity });
      setTheatreName('');
      setTheatreAddress('');
      setMessage({ type: 'success', text: 'Theatre created successfully!' });
      await loadPartnerData();
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    }
  }

  function handleAddRow() {
    const label = rowLabel.trim().toUpperCase();
    if (!label || seatCount < 1) return;
    setSeatRows((prev) => {
      const filtered = prev.filter((r) => r.row_label !== label);
      return [...filtered, { row_label: label, count: Number(seatCount), seat_type: seatType }];
    });
  }

  function handleRemoveRow(label) {
    setSeatRows((prev) => prev.filter((r) => r.row_label !== label));
  }

  async function handleSaveScreen(e) {
    e.preventDefault();
    setMessage({ type: '', text: '' });

    const seats = seatRows.flatMap((row) =>
      Array.from({ length: row.count }, (_, idx) => ({
        row_label: row.row_label,
        seat_number: idx + 1,
        seat_type: row.seat_type,
      }))
    );

    try {
      await createPartnerScreen({
        theatre_id: selectedTheatreId,
        screen_name: screenName,
        seats,
      });
      setScreenName('');
      setMessage({ type: 'success', text: `Screen created with ${seats.length} seats!` });
      await loadPartnerData();
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    }
  }

  async function handleScheduleShow(e) {
    e.preventDefault();
    setMessage({ type: '', text: '' });
    try {
      const created = await createPartnerShow({
        movie_id: showMovieId,
        screen_id: showScreenId,
        start_time: new Date(startTime).toISOString(),
        end_time: new Date(endTime).toISOString(),
        price: Number(price),
      });
      setMessage({
        type: 'success',
        text: `Show scheduled! ${created.seats_initialized} seats initialized as available.`,
      });
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    }
  }

  const selectedTheatre = theatres.find((t) => t.id === selectedTheatreId);
  const theatreNotActive = selectedTheatre && selectedTheatre.status !== 'ACTIVE';

  const activeScreenOptions = theatres
    .filter((t) => t.status === 'ACTIVE')
    .flatMap((t) => (t.screens || []).map((sc) => ({ ...sc, theatreName: t.name })));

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
        <span className="font-label text-label-sm text-on-surface-variant uppercase px-3 pb-1">Partner Portal</span>
        {sidebarBtn('theatres', 'theaters', 'My Theatres')}
        {sidebarBtn('screen', 'event_seat', 'Add Screen')}
        {sidebarBtn('schedule', 'schedule', 'Schedule Show')}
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

        {/* Panel 1: My Theatres */}
        {tab === 'theatres' && (
          <section className="flex flex-col gap-6">
            <div>
              <h1 className="font-headline text-headline-lg text-on-surface">My Theatres</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                Register cinema venues and monitor approval status.
              </p>
            </div>

            {theatres.length > 0 && (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                {theatres.map((t) => (
                  <article key={t.id} className="rounded-md bg-surface-container border border-outline-variant p-5 flex flex-col gap-3">
                    <div className="flex items-start justify-between gap-3">
                      <div>
                        <h2 className="font-headline text-title-lg text-on-surface">{t.name}</h2>
                        <p className="font-body text-body-sm text-on-surface-variant">
                          {t.address} · {t.city}
                        </p>
                      </div>
                      <StatusBadge value={t.status} />
                    </div>
                    <p className="font-body text-body-sm text-on-surface-variant">
                      {t.screens?.length || 0} Screen(s) configured
                    </p>
                  </article>
                ))}
              </div>
            )}

            <form onSubmit={handleCreateTheatre} className="rounded-md bg-surface-container border border-outline-variant p-6 flex flex-col gap-5">
              <h2 className="font-headline text-title-lg text-on-surface">Create Theatre</h2>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <label className="flex flex-col gap-1.5 sm:col-span-2">
                  <span className="font-label text-label-md text-on-surface">Theatre Name</span>
                  <input
                    type="text"
                    required
                    value={theatreName}
                    onChange={(e) => setTheatreName(e.target.value)}
                    placeholder="e.g. PVR Orion Mall"
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  />
                </label>
                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Address</span>
                  <input
                    type="text"
                    required
                    value={theatreAddress}
                    onChange={(e) => setTheatreAddress(e.target.value)}
                    placeholder="Dr. Rajkumar Road"
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  />
                </label>
                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">City</span>
                  <select
                    value={theatreCity}
                    onChange={(e) => setTheatreCity(e.target.value)}
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  >
                    <option value="Bangalore">Bangalore</option>
                    <option value="Mumbai">Mumbai</option>
                    <option value="Delhi">Delhi</option>
                    <option value="Hyderabad">Hyderabad</option>
                  </select>
                </label>
              </div>
              <div className="flex justify-end">
                <button
                  type="submit"
                  className="rounded bg-primary hover:bg-primary-hover text-on-primary px-6 py-2.5 font-label text-label-lg transition-colors duration-state-change"
                >
                  Create Theatre
                </button>
              </div>
            </form>
          </section>
        )}

        {/* Panel 2: Add Screen & Seat Layout Builder */}
        {tab === 'screen' && (
          <section className="flex flex-col gap-6">
            <div>
              <h1 className="font-headline text-headline-lg text-on-surface">Add Screen & Seat Layout Builder</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                Configure rows, seat numbers, and seat tiers for an ACTIVE theatre.
              </p>
            </div>

            {theatreNotActive && (
              <div className="rounded-md bg-warning-container border border-warning/40 p-4 flex items-center gap-3 text-on-warning-container">
                <span className="material-symbols-outlined text-title-lg" aria-hidden="true">warning</span>
                <p className="font-body text-body-md">
                  This theatre is currently <strong>{selectedTheatre.status}</strong>. Only <strong>ACTIVE</strong> theatres can add screens.
                </p>
              </div>
            )}

            <form onSubmit={handleSaveScreen} className="rounded-md bg-surface-container border border-outline-variant p-6 flex flex-col gap-6">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Select Theatre</span>
                  <select
                    required
                    value={selectedTheatreId}
                    onChange={(e) => setSelectedTheatreId(e.target.value)}
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  >
                    {theatres.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.name} ({t.city}) — {t.status}
                      </option>
                    ))}
                  </select>
                </label>

                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Screen Name</span>
                  <input
                    type="text"
                    required
                    value={screenName}
                    onChange={(e) => setScreenName(e.target.value)}
                    placeholder="e.g. Screen 1 · IMAX"
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  />
                </label>
              </div>

              <div className="rounded bg-surface border border-outline-variant p-4 flex flex-col gap-4">
                <div className="flex flex-wrap items-end gap-3">
                  <label className="flex flex-col gap-1 w-24">
                    <span className="font-label text-label-sm text-on-surface-variant">row_label</span>
                    <input
                      type="text"
                      maxLength={10}
                      value={rowLabel}
                      onChange={(e) => setRowLabel(e.target.value)}
                      className="rounded bg-surface-container border border-outline-variant text-on-surface px-3 py-2 text-body-md font-mono uppercase"
                    />
                  </label>
                  <label className="flex flex-col gap-1 w-28">
                    <span className="font-label text-label-sm text-on-surface-variant">Seats (1..N)</span>
                    <input
                      type="number"
                      min={1}
                      max={30}
                      value={seatCount}
                      onChange={(e) => setSeatCount(e.target.value)}
                      className="rounded bg-surface-container border border-outline-variant text-on-surface px-3 py-2 text-body-md font-mono"
                    />
                  </label>
                  <label className="flex flex-col gap-1 w-40">
                    <span className="font-label text-label-sm text-on-surface-variant">seat_type</span>
                    <select
                      value={seatType}
                      onChange={(e) => setSeatType(e.target.value)}
                      className="rounded bg-surface-container border border-outline-variant text-on-surface px-3 py-2 text-body-md"
                    >
                      <option value="regular">regular</option>
                      <option value="premium">premium</option>
                      <option value="recliner">recliner</option>
                    </select>
                  </label>
                  <button
                    type="button"
                    onClick={handleAddRow}
                    className="rounded bg-surface-container hover:bg-surface-container-high border border-outline-variant text-on-surface px-4 py-2 font-label text-label-md"
                  >
                    + Add Row
                  </button>
                </div>

                <div className="flex flex-col gap-2.5 pt-3 border-t border-outline-variant">
                  {seatRows.map((row) => (
                    <div key={row.row_label} className="flex items-center justify-between gap-3">
                      <div className="flex items-center gap-3">
                        <span className="w-6 font-mono text-mono-sm text-on-surface-variant">{row.row_label}</span>
                        <span className="rounded bg-surface-container border border-outline-variant px-2 py-1 font-mono text-mono-sm text-on-surface">
                          {row.row_label}1–{row.row_label}{row.count}
                        </span>
                        <span className="rounded-full bg-surface-container-high px-2.5 py-0.5 font-label text-label-sm text-on-surface-variant">
                          {row.seat_type}
                        </span>
                      </div>
                      <button
                        type="button"
                        onClick={() => handleRemoveRow(row.row_label)}
                        className="font-label text-label-sm text-danger hover:underline"
                      >
                        Remove
                      </button>
                    </div>
                  ))}
                </div>
              </div>

              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={!selectedTheatreId || theatreNotActive}
                  className="rounded bg-primary hover:bg-primary-hover text-on-primary px-6 py-2.5 font-label text-label-lg transition-colors duration-state-change disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  Save Screen Layout
                </button>
              </div>
            </form>
          </section>
        )}

        {/* Panel 3: Schedule Show */}
        {tab === 'schedule' && (
          <section className="flex flex-col gap-6">
            <div>
              <h1 className="font-headline text-headline-lg text-on-surface">Schedule Show</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                Assign a movie to an active screen with start/end times and ticket price.
              </p>
            </div>

            <form onSubmit={handleScheduleShow} className="rounded-md bg-surface-container border border-outline-variant p-6 flex flex-col gap-5">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Select Movie</span>
                  <select
                    required
                    value={showMovieId}
                    onChange={(e) => setShowMovieId(e.target.value)}
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  >
                    {movies.map((m) => (
                      <option key={m.id} value={m.id}>
                        {m.title} ({m.language} · {m.duration_minutes} min)
                      </option>
                    ))}
                  </select>
                </label>

                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Select Screen (ACTIVE theatres)</span>
                  <select
                    required
                    value={showScreenId}
                    onChange={(e) => setShowScreenId(e.target.value)}
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  >
                    {activeScreenOptions.map((sc) => (
                      <option key={sc.id} value={sc.id}>
                        {sc.theatreName} — {sc.screen_name}
                      </option>
                    ))}
                  </select>
                </label>

                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Start Time</span>
                  <input
                    type="datetime-local"
                    required
                    value={startTime}
                    onChange={(e) => setStartTime(e.target.value)}
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md font-mono focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  />
                </label>

                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">End Time</span>
                  <input
                    type="datetime-local"
                    required
                    value={endTime}
                    onChange={(e) => setEndTime(e.target.value)}
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md font-mono focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  />
                </label>

                <label className="flex flex-col gap-1.5 sm:col-span-2">
                  <span className="font-label text-label-md text-on-surface">Base Ticket Price (₹)</span>
                  <input
                    type="number"
                    min="0"
                    step="0.01"
                    required
                    value={price}
                    onChange={(e) => setPrice(e.target.value)}
                    className="w-full rounded bg-surface border border-outline-variant text-on-surface px-3.5 py-2.5 text-body-md font-mono focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                  />
                </label>
              </div>

              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={!showMovieId || !showScreenId}
                  className="rounded bg-primary hover:bg-primary-hover text-on-primary px-6 py-2.5 font-label text-label-lg transition-colors duration-state-change disabled:opacity-50"
                >
                  Schedule Show
                </button>
              </div>
            </form>
          </section>
        )}
      </main>
    </div>
  );
}
