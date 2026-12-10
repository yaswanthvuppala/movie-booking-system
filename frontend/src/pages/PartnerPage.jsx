import { useEffect, useState } from 'react';
import {
  createPartnerScreen,
  createPartnerShow,
  createPartnerTheatre,
  getMovies,
  getPartnerTheatres,
} from '../api/client';
import { useAuth } from '../context/AuthContext';
import StatusBadge from '../components/StatusBadge';

export default function PartnerPage() {
  const { cities } = useAuth();

  const [tab, setTab] = useState('theatres');
  const [theatres, setTheatres] = useState([]);
  const [movies, setMovies] = useState([]);
  const [message, setMessage] = useState({ type: '', text: '' });

  // Create Theatre form state
  const [theatreName, setTheatreName] = useState('');
  const [theatreAddress, setTheatreAddress] = useState('');
  const [theatreCity, setTheatreCity] = useState(cities[0] || 'Bangalore');

  // Add Screen + Seat Builder state
  const [selectedTheatreId, setSelectedTheatreId] = useState('');
  const [screenName, setScreenName] = useState('');
  const [rowLabel, setRowLabel] = useState('A');
  const [seatCount, setSeatCount] = useState(8);
  const [seatType, setSeatType] = useState('regular');
  const [seatRows, setSeatRows] = useState([
    { row_label: 'A', count: 8, seat_type: 'regular' },
    { row_label: 'B', count: 8, seat_type: 'premium' },
    { row_label: 'C', count: 6, seat_type: 'recliner' },
  ]);

  // Schedule Show form state (per-class pricing)
  const [showMovieId, setShowMovieId] = useState('');
  const [showScreenId, setShowScreenId] = useState('');
  const [startTime, setStartTime] = useState('');
  const [endTime, setEndTime] = useState('');
  const [regularPrice, setRegularPrice] = useState('200');
  const [premiumPrice, setPremiumPrice] = useState('350');
  const [reclinerPrice, setReclinerPrice] = useState('500');

  useEffect(() => {
    if (cities.length > 0 && !cities.includes(theatreCity)) {
      setTheatreCity(cities[0]);
    }
  }, [cities, theatreCity]);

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
      setMessage({
        type: 'success',
        text: 'Theatre submitted for admin approval (PENDING_APPROVAL). Once approved, you can add screens and schedule shows.',
      });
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

    if (seats.length === 0) {
      setMessage({ type: 'error', text: 'Please add at least one seat row before saving the screen layout.' });
      return;
    }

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
        seat_prices: {
          regular: Number(regularPrice),
          premium: Number(premiumPrice),
          recliner: Number(reclinerPrice),
        },
      });
      setMessage({
        type: 'success',
        text: `Show scheduled! ${created.seats_initialized} seats initialized with class pricing.`,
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

  const selectedScheduleScreen = activeScreenOptions.find((sc) => sc.id === showScreenId);
  const selectedMovie = movies.find((m) => m.id === showMovieId);

  function toDateTimeLocalValue(date) {
    const pad = (n) => String(n).padStart(2, '0');
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
  }

  function handleStartTimeChange(nextStart) {
    setStartTime(nextStart);
    if (!nextStart || !selectedMovie?.duration_minutes) return;
    const parsed = new Date(nextStart);
    if (Number.isNaN(parsed.getTime())) return;
    const suggestedEnd = new Date(parsed.getTime() + selectedMovie.duration_minutes * 60 * 1000);
    setEndTime(toDateTimeLocalValue(suggestedEnd));
  }

  const totalPreviewSeats = seatRows.reduce((acc, r) => acc + Number(r.count || 0), 0);
  const sortedPreviewRows = [...seatRows].sort((a, b) => a.row_label.localeCompare(b.row_label));

  const sidebarBtn = (id, icon, label) => (
    <button
      type="button"
      onClick={() => { setTab(id); setMessage({ type: '', text: '' }); }}
      className={`w-full flex items-center gap-3 px-3.5 py-2.5 rounded text-left transition-colors duration-state-change ${
        tab === id
          ? 'bg-surface-container border border-outline-variant text-on-surface shadow-sm'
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
      <aside className="w-full lg:w-64 shrink-0 flex flex-col gap-2">
        <span className="font-label text-label-sm text-on-surface-variant uppercase px-3 pb-1">Partner Portal</span>
        {sidebarBtn('theatres', 'theaters', 'My Theatres')}
        {sidebarBtn('screen', 'event_seat', 'Add Screen & Seats')}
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
                Submit cinema venues for admin approval and review configured screens & seat layouts.
              </p>
            </div>

            {theatres.length > 0 && (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                {theatres.map((t) => (
                  <article key={t.id} className="cb-card p-5 flex flex-col gap-4">
                    <div className="flex items-start justify-between gap-3">
                      <div>
                        <h2 className="font-headline text-title-lg text-on-surface">{t.name}</h2>
                        <p className="font-body text-body-sm text-on-surface-variant">
                          {t.address} · {t.city}
                        </p>
                      </div>
                      <StatusBadge value={t.status} />
                    </div>

                    {t.status === 'PENDING_APPROVAL' && (
                      <p className="rounded bg-warning-container/60 border border-warning/30 px-3 py-2 font-body text-body-sm text-on-warning-container">
                        Awaiting Platform Admin approval before screens or shows can be added.
                      </p>
                    )}

                    <div className="flex flex-col gap-2 pt-2 border-t border-outline-variant">
                      <span className="font-label text-label-sm text-on-surface-variant uppercase">
                        Screens ({t.screens?.length || 0})
                      </span>
                      {!t.screens || t.screens.length === 0 ? (
                        <p className="font-body text-body-sm text-on-surface-variant">No screens configured yet.</p>
                      ) : (
                        <div className="flex flex-col gap-2">
                          {t.screens.map((sc) => (
                            <div
                              key={sc.id}
                              className="rounded bg-surface/80 border border-outline-variant px-3 py-2 flex flex-wrap items-center justify-between gap-2"
                            >
                              <span className="font-label text-label-md text-on-surface">{sc.screen_name}</span>
                              <div className="flex flex-wrap items-center gap-1.5 font-mono text-mono-sm text-on-surface-variant">
                                <span>{sc.total_seats || 0} seats</span>
                                {sc.seat_counts &&
                                  Object.entries(sc.seat_counts).map(([cls, cnt]) => (
                                    <span
                                      key={cls}
                                      className="rounded-full bg-surface-container-high px-2 py-0.5 text-label-sm capitalize"
                                    >
                                      {cnt} {cls}
                                    </span>
                                  ))}
                              </div>
                            </div>
                          ))}
                        </div>
                      )}
                    </div>
                  </article>
                ))}
              </div>
            )}

            <form onSubmit={handleCreateTheatre} className="cb-card p-6 flex flex-col gap-5">
              <h2 className="font-headline text-title-lg text-on-surface">Register New Theatre</h2>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <label className="flex flex-col gap-1.5 sm:col-span-2">
                  <span className="font-label text-label-md text-on-surface">Theatre Name</span>
                  <input
                    type="text"
                    required
                    value={theatreName}
                    onChange={(e) => setTheatreName(e.target.value)}
                    placeholder="e.g. PVR Orion Mall"
                    className="cb-input"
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
                    className="cb-input"
                  />
                </label>
                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">City</span>
                  <select
                    value={theatreCity}
                    onChange={(e) => setTheatreCity(e.target.value)}
                    className="cb-input"
                  >
                    {cities.map((c) => (
                      <option key={c} value={c}>
                        {c}
                      </option>
                    ))}
                  </select>
                </label>
              </div>
              <div className="flex justify-end">
                <button type="submit" className="cb-btn-primary">
                  Submit Theatre for Approval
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
                Configure rows, seat numbers, and seat classes (regular, premium, recliner) for an ACTIVE theatre.
              </p>
            </div>

            {theatreNotActive && (
              <div className="rounded-md bg-warning-container border border-warning/40 p-4 flex items-center gap-3 text-on-warning-container">
                <span className="material-symbols-outlined text-title-lg" aria-hidden="true">warning</span>
                <p className="font-body text-body-md">
                  This theatre is currently <strong>{selectedTheatre.status}</strong>. Only <strong>ACTIVE</strong> (admin-approved) theatres can add screens.
                </p>
              </div>
            )}

            <form onSubmit={handleSaveScreen} className="cb-card p-6 flex flex-col gap-6">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Select Theatre</span>
                  <select
                    required
                    value={selectedTheatreId}
                    onChange={(e) => setSelectedTheatreId(e.target.value)}
                    className="cb-input"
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
                    className="cb-input"
                  />
                </label>
              </div>

              <div className="rounded bg-surface border border-outline-variant p-4 flex flex-col gap-4">
                <div className="flex flex-wrap items-end gap-3">
                  <label className="flex flex-col gap-1 w-24">
                    <span className="font-label text-label-sm text-on-surface-variant">Row</span>
                    <input
                      type="text"
                      maxLength={10}
                      value={rowLabel}
                      onChange={(e) => setRowLabel(e.target.value)}
                      className="cb-input py-2 font-mono uppercase"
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
                      className="cb-input py-2 font-mono"
                    />
                  </label>
                  <label className="flex flex-col gap-1 w-40">
                    <span className="font-label text-label-sm text-on-surface-variant">Seat Class</span>
                    <select
                      value={seatType}
                      onChange={(e) => setSeatType(e.target.value)}
                      className="cb-input py-2"
                    >
                      <option value="regular">regular</option>
                      <option value="premium">premium</option>
                      <option value="recliner">recliner</option>
                    </select>
                  </label>
                  <button type="button" onClick={handleAddRow} className="cb-btn-secondary">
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
                        <span className="rounded-full bg-surface-container-high px-2.5 py-0.5 font-label text-label-sm text-on-surface-variant capitalize">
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

              {/* Live Visual Seat Layout Preview (mirrors Customer SeatSelectionPage) */}
              <div className="rounded bg-surface border border-outline-variant p-5 flex flex-col items-center gap-5 overflow-x-auto">
                <div className="w-full flex flex-wrap items-center justify-between gap-2">
                  <span className="font-label text-label-md text-on-surface">
                    Live Seat Layout Preview ({totalPreviewSeats} seats)
                  </span>
                  <div className="flex flex-wrap items-center gap-3 text-label-sm font-label">
                    <span className="inline-flex items-center gap-1.5 text-on-surface-variant">
                      <span className="w-3.5 h-3.5 rounded-sm border-2 border-success bg-surface inline-block" />
                      Regular
                    </span>
                    <span className="inline-flex items-center gap-1.5 text-on-warning-container">
                      <span className="w-3.5 h-3.5 rounded-sm border-2 border-warning bg-warning-container/40 inline-block" />
                      Premium
                    </span>
                    <span className="inline-flex items-center gap-1.5 text-on-primary-container">
                      <span className="w-3.5 h-3.5 rounded-sm border-2 border-primary bg-primary-container/50 inline-block" />
                      Recliner
                    </span>
                  </div>
                </div>

                <div className="w-full max-w-md flex flex-col items-center gap-1.5">
                  <svg viewBox="0 0 400 28" className="w-full h-6 overflow-visible" aria-hidden="true">
                    <path d="M 16 24 Q 200 2 384 24" fill="none" stroke="#E11D48" strokeWidth="3.5" strokeLinecap="round" />
                  </svg>
                  <span className="font-label text-label-sm tracking-widest text-on-surface-variant uppercase">
                    SCREEN THIS WAY
                  </span>
                </div>

                {sortedPreviewRows.length === 0 ? (
                  <p className="font-body text-body-sm text-on-surface-variant">Add rows above to preview the screen layout.</p>
                ) : (
                  <div className="flex flex-col gap-2.5">
                    {sortedPreviewRows.map((row) => {
                      const count = Number(row.count || 0);
                      const midpoint = Math.floor(count / 2);
                      const seatStyle =
                        row.seat_type === 'recliner'
                          ? 'border-2 border-primary bg-primary-container/50 text-on-primary-container'
                          : row.seat_type === 'premium'
                          ? 'border-2 border-warning bg-warning-container/40 text-on-warning-container'
                          : 'border-2 border-success bg-surface text-on-surface';

                      return (
                        <div key={row.row_label} className="flex items-center gap-2.5">
                          <span className="w-6 font-mono text-mono-sm text-on-surface-variant text-center shrink-0">
                            {row.row_label}
                          </span>
                          <div className="flex items-center gap-1.5">
                            {Array.from({ length: count }, (_, idx) => (
                              <div key={idx} className="flex items-center gap-1.5">
                                {count >= 6 && idx === midpoint && <span className="w-4 shrink-0" />}
                                <span
                                  className={`w-7 h-7 rounded-sm font-mono text-label-sm flex items-center justify-center ${seatStyle}`}
                                >
                                  {idx + 1}
                                </span>
                              </div>
                            ))}
                          </div>
                          <span className="ml-2 font-label text-label-sm text-on-surface-variant capitalize">
                            {row.seat_type}
                          </span>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>

              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={!selectedTheatreId || theatreNotActive}
                  className="cb-btn-primary"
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
                Assign a movie to an active screen and set ticket pricing per seat class.
              </p>
            </div>

            <form onSubmit={handleScheduleShow} className="cb-card p-6 flex flex-col gap-5">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Select Movie</span>
                  <select
                    required
                    value={showMovieId}
                    onChange={(e) => setShowMovieId(e.target.value)}
                    className="cb-input"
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
                    className="cb-input"
                  >
                    {activeScreenOptions.map((sc) => (
                      <option key={sc.id} value={sc.id}>
                        {sc.theatreName} — {sc.screen_name} ({sc.total_seats || 0} seats)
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
                    onChange={(e) => handleStartTimeChange(e.target.value)}
                    className="cb-input font-mono"
                  />
                </label>

                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">
                    End Time {selectedMovie?.duration_minutes ? `(auto +${selectedMovie.duration_minutes}m)` : ''}
                  </span>
                  <input
                    type="datetime-local"
                    required
                    value={endTime}
                    onChange={(e) => setEndTime(e.target.value)}
                    className="cb-input font-mono"
                  />
                </label>
              </div>

              <div className="rounded bg-surface border border-outline-variant p-4 flex flex-col gap-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="font-label text-label-md text-on-surface">Seat Class Pricing (₹)</span>
                  {selectedScheduleScreen?.seat_counts && (
                    <span className="font-mono text-mono-sm text-on-surface-variant">
                      Screen layout:{' '}
                      {Object.entries(selectedScheduleScreen.seat_counts)
                        .map(([cls, cnt]) => `${cnt} ${cls}`)
                        .join(' · ') || 'No seats'}
                    </span>
                  )}
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  <label className="flex flex-col gap-1.5">
                    <span className="font-label text-label-sm text-on-surface-variant">Regular (₹)</span>
                    <input
                      type="number"
                      min="0"
                      step="0.01"
                      required
                      value={regularPrice}
                      onChange={(e) => setRegularPrice(e.target.value)}
                      className="cb-input font-mono"
                    />
                  </label>
                  <label className="flex flex-col gap-1.5">
                    <span className="font-label text-label-sm text-on-surface-variant">Premium (₹)</span>
                    <input
                      type="number"
                      min="0"
                      step="0.01"
                      required
                      value={premiumPrice}
                      onChange={(e) => setPremiumPrice(e.target.value)}
                      className="cb-input font-mono"
                    />
                  </label>
                  <label className="flex flex-col gap-1.5">
                    <span className="font-label text-label-sm text-on-surface-variant">Recliner (₹)</span>
                    <input
                      type="number"
                      min="0"
                      step="0.01"
                      required
                      value={reclinerPrice}
                      onChange={(e) => setReclinerPrice(e.target.value)}
                      className="cb-input font-mono"
                    />
                  </label>
                </div>
              </div>

              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={!showMovieId || !showScreenId}
                  className="cb-btn-primary"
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
