import { useEffect, useState } from 'react';
import { AnimatePresence, motion } from 'framer-motion';
import {
  createPartnerScreen,
  createPartnerShow,
  createPartnerTheatre,
  getMovies,
  getPartnerTheatres,
} from '../api/client';
import { useAuth } from '../context/AuthContext';
import { PANEL_VARIANTS, SPRING_PILL } from '../lib/motion';
import StatusBadge from '../components/StatusBadge';
import GlassCard from '../components/ui/GlassCard';
import Button from '../components/ui/Button';
import Input from '../components/ui/Input';
import Alert from '../components/ui/Alert';
import Modal from '../components/ui/Modal';
import Select from '../components/ui/Select';

export default function PartnerPage() {
  const { cities } = useAuth();

  const [tab, setTab] = useState('theatres');
  const [theatres, setTheatres] = useState([]);
  const [movies, setMovies] = useState([]);
  const [message, setMessage] = useState({ type: '', text: '' });

  // Theatre list filters & create modal
  const [theatreSearch, setTheatreSearch] = useState('');
  const [theatreStatusFilter, setTheatreStatusFilter] = useState('ALL');
  const [theatreModalOpen, setTheatreModalOpen] = useState(false);
  const [theatreName, setTheatreName] = useState('');
  const [theatreAddress, setTheatreAddress] = useState('');
  const [theatreCity, setTheatreCity] = useState(cities[0] || 'Bangalore');
  const [submittingTheatre, setSubmittingTheatre] = useState(false);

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
  const [savingScreen, setSavingScreen] = useState(false);

  // Schedule Show form state
  const [showMovieId, setShowMovieId] = useState('');
  const [showScreenId, setShowScreenId] = useState('');
  const [startTime, setStartTime] = useState('');
  const [endTime, setEndTime] = useState('');
  const [regularPrice, setRegularPrice] = useState('200');
  const [premiumPrice, setPremiumPrice] = useState('350');
  const [reclinerPrice, setReclinerPrice] = useState('500');
  const [schedulingShow, setSchedulingShow] = useState(false);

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
    setSubmittingTheatre(true);
    try {
      await createPartnerTheatre({ name: theatreName, address: theatreAddress, city: theatreCity });
      setTheatreName('');
      setTheatreAddress('');
      setTheatreModalOpen(false);
      setMessage({
        type: 'success',
        text: 'Theatre submitted for admin approval (PENDING_APPROVAL). Once approved, you can add screens and schedule shows.',
      });
      await loadPartnerData();
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    } finally {
      setSubmittingTheatre(false);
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

    setSavingScreen(true);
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
    } finally {
      setSavingScreen(false);
    }
  }

  async function handleScheduleShow(e) {
    e.preventDefault();
    setMessage({ type: '', text: '' });
    setSchedulingShow(true);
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
    } finally {
      setSchedulingShow(false);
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

  const activeTheatreCount = theatres.filter((t) => t.status === 'ACTIVE').length;
  const totalScreenCount = theatres.reduce((acc, t) => acc + (t.screens?.length || 0), 0);

  const filteredTheatres = theatres.filter((t) => {
    const matchesStatus = theatreStatusFilter === 'ALL' || t.status === theatreStatusFilter;
    const q = theatreSearch.trim().toLowerCase();
    const matchesQuery = !q || t.name.toLowerCase().includes(q) || t.city.toLowerCase().includes(q);
    return matchesStatus && matchesQuery;
  });

  const sidebarBtn = (id, icon, label) => {
    const isActive = tab === id;
    return (
      <button
        type="button"
        onClick={() => {
          setTab(id);
          setMessage({ type: '', text: '' });
        }}
        className={`relative flex items-center gap-3 px-4 py-2.5 rounded text-left transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97] whitespace-nowrap ${
          isActive
            ? 'text-on-surface'
            : 'text-on-surface-variant hover:text-on-surface hover:bg-white/[0.05]'
        }`}
      >
        {isActive && (
          <motion.span
            layoutId="partner-sidebar-pill"
            transition={SPRING_PILL}
            className="absolute inset-0 rounded bg-primary-container border border-primary/40 shadow-sm"
            aria-hidden="true"
          />
        )}
        <span
          className={`relative z-10 material-symbols-outlined text-[20px] ${isActive ? 'text-primary-soft' : ''}`}
          aria-hidden="true"
        >
          {icon}
        </span>
        <span className="relative z-10 font-label text-label-md">{label}</span>
      </button>
    );
  };

  return (
    <div className="flex-1 max-w-7xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col lg:flex-row gap-8">
      {/* Glassmorphic Sidebar */}
      <aside className="w-full lg:w-64 shrink-0">
        <GlassCard strong className="p-3 lg:p-4 flex lg:flex-col gap-2 overflow-x-auto lg:sticky lg:top-24">
          <span className="hidden lg:block font-label text-label-sm text-cyan uppercase tracking-widest px-3 pb-1">
            Partner Portal
          </span>
          {sidebarBtn('theatres', 'theaters', 'My Theatres')}
          {sidebarBtn('screen', 'event_seat', 'Add Screen & Seats')}
          {sidebarBtn('schedule', 'schedule', 'Schedule Show')}
        </GlassCard>
      </aside>

      <main className="flex-1 flex flex-col gap-6 min-w-0">
        {/* KPI Strip */}
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <GlassCard className="p-4 flex items-center justify-between">
            <div>
              <span className="font-label text-label-sm uppercase text-on-surface-variant">My Theatres</span>
              <p className="font-mono text-headline-md text-on-surface tabular-nums mt-0.5">{theatres.length}</p>
            </div>
            <span className="w-10 h-10 rounded-sm bg-primary-container border border-primary/30 text-primary-soft flex items-center justify-center">
              <span className="material-symbols-outlined text-[20px]" aria-hidden="true">theaters</span>
            </span>
          </GlassCard>
          <GlassCard className="p-4 flex items-center justify-between">
            <div>
              <span className="font-label text-label-sm uppercase text-on-surface-variant">Active Venues</span>
              <p className="font-mono text-headline-md text-on-success-container tabular-nums mt-0.5">
                {activeTheatreCount}
              </p>
            </div>
            <span className="w-10 h-10 rounded-sm bg-success-container border border-success/30 text-on-success-container flex items-center justify-center">
              <span className="material-symbols-outlined text-[20px]" aria-hidden="true">verified</span>
            </span>
          </GlassCard>
          <GlassCard className="p-4 flex items-center justify-between">
            <div>
              <span className="font-label text-label-sm uppercase text-on-surface-variant">Total Screens</span>
              <p className="font-mono text-headline-md text-cyan tabular-nums mt-0.5">{totalScreenCount}</p>
            </div>
            <span className="w-10 h-10 rounded-sm bg-cyan/10 border border-cyan/30 text-cyan flex items-center justify-center">
              <span className="material-symbols-outlined text-[20px]" aria-hidden="true">event_seat</span>
            </span>
          </GlassCard>
        </div>

        {message.text && <Alert type={message.type}>{message.text}</Alert>}

        <AnimatePresence mode="wait" initial={false}>
        {/* Panel 1: My Theatres */}
        {tab === 'theatres' && (
          <motion.section
            key="partner-theatres"
            variants={PANEL_VARIANTS}
            initial="initial"
            animate="animate"
            exit="exit"
            className="flex flex-col gap-6"
          >
            <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
              <div>
                <h1 className="font-headline text-headline-lg text-on-surface">My Theatres</h1>
                <p className="font-body text-body-md text-on-surface-variant">
                  Submit cinema venues for admin approval and review configured screens & seat layouts.
                </p>
              </div>
              <Button onClick={() => setTheatreModalOpen(true)}>
                <span className="material-symbols-outlined text-[18px]" aria-hidden="true">add</span>
                <span>Register Theatre</span>
              </Button>
            </div>

            {theatres.length > 0 && (
              <GlassCard className="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                <div className="flex flex-wrap items-center gap-2">
                  {['ALL', 'ACTIVE', 'PENDING_APPROVAL', 'SUSPENDED'].map((st) => {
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
                            layoutId="partner-status-pill"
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
                    placeholder="Filter by theatre or city..."
                    value={theatreSearch}
                    onChange={(e) => setTheatreSearch(e.target.value)}
                  />
                </div>
              </GlassCard>
            )}

            {filteredTheatres.length === 0 ? (
              <GlassCard className="p-10 text-center flex flex-col items-center gap-3">
                <span className="material-symbols-outlined text-headline-lg text-primary-soft" aria-hidden="true">
                  theaters
                </span>
                <p className="font-headline text-title-lg text-on-surface">
                  {theatres.length === 0 ? 'No theatres registered yet' : 'No matching theatres'}
                </p>
                <p className="font-body text-body-md text-on-surface-variant">
                  {theatres.length === 0
                    ? 'Register your first theatre venue to submit it for platform approval.'
                    : 'Try clearing your search or status filter.'}
                </p>
                {theatres.length === 0 && (
                  <Button size="sm" onClick={() => setTheatreModalOpen(true)} className="mt-1">
                    Register Theatre
                  </Button>
                )}
              </GlassCard>
            ) : (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-5">
                {filteredTheatres.map((t) => (
                  <GlassCard key={t.id} as="article" className="p-5 flex flex-col gap-4">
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
                      <Alert type="warning">
                        Awaiting Platform Admin approval before screens or shows can be added.
                      </Alert>
                    )}

                    <div className="flex flex-col gap-2 pt-3 border-t border-white/10">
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
                              className="rounded-sm bg-bg-secondary/75 border border-white/10 px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2"
                            >
                              <span className="font-label text-label-md text-on-surface">{sc.screen_name}</span>
                              <div className="flex flex-wrap items-center gap-1.5 font-mono text-mono-sm text-on-surface-variant">
                                <span>{sc.total_seats || 0} seats</span>
                                {sc.seat_counts &&
                                  Object.entries(sc.seat_counts).map(([cls, cnt]) => (
                                    <span
                                      key={cls}
                                      className="rounded-full bg-white/[0.06] border border-white/10 px-2 py-0.5 text-label-sm capitalize"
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
                  </GlassCard>
                ))}
              </div>
            )}
          </motion.section>
        )}

        {/* Panel 2: Add Screen & Seat Layout Builder */}
        {tab === 'screen' && (
          <motion.section
            key="partner-screen"
            variants={PANEL_VARIANTS}
            initial="initial"
            animate="animate"
            exit="exit"
            className="flex flex-col gap-6"
          >
            <div>
              <h1 className="font-headline text-headline-lg text-on-surface">Add Screen & Seat Layout Builder</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                Configure rows, seat numbers, and seat classes (regular, premium, recliner) for an ACTIVE theatre.
              </p>
            </div>

            {theatreNotActive && (
              <Alert type="warning">
                This theatre is currently <strong>{selectedTheatre.status}</strong>. Only <strong>ACTIVE</strong>{' '}
                (admin-approved) theatres can add screens.
              </Alert>
            )}

            <GlassCard strong as="form" onSubmit={handleSaveScreen} className="p-6 flex flex-col gap-6">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <Select
                  label="Select Theatre"
                  value={selectedTheatreId}
                  onChange={setSelectedTheatreId}
                  placeholder="Choose a theatre"
                  options={theatres.map((t) => ({
                    value: t.id,
                    label: `${t.name} (${t.city}) — ${t.status}`,
                  }))}
                />

                <Input
                  label="Screen Name"
                  required
                  value={screenName}
                  onChange={(e) => setScreenName(e.target.value)}
                  placeholder="e.g. Screen 1 · IMAX"
                />
              </div>

              <div className="rounded bg-bg-secondary/75 border border-white/10 p-4 flex flex-col gap-4">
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
                  <Select
                    label="Seat Class"
                    value={seatType}
                    onChange={setSeatType}
                    options={[
                      { value: 'regular', label: 'Regular' },
                      { value: 'premium', label: 'Premium' },
                      { value: 'recliner', label: 'Recliner' },
                    ]}
                    className="w-40"
                  />
                  <Button variant="secondary" size="sm" onClick={handleAddRow}>
                    + Add Row
                  </Button>
                </div>

                <div className="flex flex-col gap-2.5 pt-3 border-t border-white/10">
                  {seatRows.map((row) => (
                    <div key={row.row_label} className="flex items-center justify-between gap-3">
                      <div className="flex items-center gap-3">
                        <span className="w-6 font-mono text-mono-sm text-on-surface-variant">{row.row_label}</span>
                        <span className="rounded-sm bg-white/[0.05] border border-white/10 px-2.5 py-1 font-mono text-mono-sm text-on-surface">
                          {row.row_label}1–{row.row_label}{row.count}
                        </span>
                        <span className="rounded-full bg-white/[0.06] px-2.5 py-0.5 font-label text-label-sm text-on-surface-variant capitalize">
                          {row.seat_type}
                        </span>
                      </div>
                      <button
                        type="button"
                        onClick={() => handleRemoveRow(row.row_label)}
                        className="font-label text-label-sm text-on-danger-container hover:underline"
                      >
                        Remove
                      </button>
                    </div>
                  ))}
                </div>
              </div>

              {/* Live Visual Seat Layout Preview */}
              <div className="rounded bg-bg-secondary/75 border border-white/10 p-5 flex flex-col items-center gap-5 overflow-x-auto">
                <div className="w-full flex flex-wrap items-center justify-between gap-2">
                  <span className="font-label text-label-md text-on-surface">
                    Live Seat Layout Preview ({totalPreviewSeats} seats)
                  </span>
                  <div className="flex flex-wrap items-center gap-3 text-label-sm font-label">
                    <span className="inline-flex items-center gap-1.5 text-emerald-200">
                      <span className="w-3.5 h-3.5 rounded-[5px] border border-emerald-400/60 bg-white/[0.04] inline-block" />
                      Regular
                    </span>
                    <span className="inline-flex items-center gap-1.5 text-cyan">
                      <span className="w-3.5 h-3.5 rounded-[5px] border border-cyan/60 bg-cyan/15 inline-block" />
                      Premium
                    </span>
                    <span className="inline-flex items-center gap-1.5 text-primary-soft">
                      <span className="w-3.5 h-3.5 rounded-[5px] border border-primary-soft bg-primary/30 inline-block" />
                      Recliner
                    </span>
                  </div>
                </div>

                <div className="w-full max-w-md flex flex-col items-center gap-1.5">
                  <svg viewBox="0 0 400 28" className="w-full h-6 overflow-visible" aria-hidden="true">
                    <path d="M 16 24 Q 200 2 384 24" fill="none" stroke="#8B5CF6" strokeWidth="3.5" strokeLinecap="round" />
                  </svg>
                  <span className="font-label text-label-sm tracking-[0.25em] text-on-surface-variant uppercase">
                    SCREEN THIS WAY
                  </span>
                </div>

                {sortedPreviewRows.length === 0 ? (
                  <p className="font-body text-body-sm text-on-surface-variant">
                    Add rows above to preview the screen layout.
                  </p>
                ) : (
                  <div className="flex flex-col gap-2.5">
                    {sortedPreviewRows.map((row) => {
                      const count = Number(row.count || 0);
                      const midpoint = Math.floor(count / 2);
                      const seatStyle =
                        row.seat_type === 'recliner'
                          ? 'border border-primary-soft bg-primary/25 text-on-primary-container'
                          : row.seat_type === 'premium'
                          ? 'border border-cyan/55 bg-cyan/15 text-cyan'
                          : 'border border-emerald-400/55 bg-white/[0.04] text-emerald-200';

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
                                  className={`w-7 h-7 rounded-[6px] font-mono text-label-sm flex items-center justify-center ${seatStyle}`}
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
                <Button
                  type="submit"
                  loading={savingScreen}
                  disabled={!selectedTheatreId || theatreNotActive || savingScreen}
                >
                  Save Screen Layout
                </Button>
              </div>
            </GlassCard>
          </motion.section>
        )}

        {/* Panel 3: Schedule Show */}
        {tab === 'schedule' && (
          <motion.section
            key="partner-schedule"
            variants={PANEL_VARIANTS}
            initial="initial"
            animate="animate"
            exit="exit"
            className="flex flex-col gap-6"
          >
            <div>
              <h1 className="font-headline text-headline-lg text-on-surface">Schedule Show</h1>
              <p className="font-body text-body-md text-on-surface-variant">
                Assign a movie to an active screen and set ticket pricing per seat class.
              </p>
            </div>

            <GlassCard strong as="form" onSubmit={handleScheduleShow} className="p-6 flex flex-col gap-5">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <Select
                  label="Select Movie"
                  value={showMovieId}
                  onChange={setShowMovieId}
                  placeholder="Choose a movie"
                  options={movies.map((m) => ({
                    value: m.id,
                    label: `${m.title} (${m.language} · ${m.duration_minutes} min)`,
                  }))}
                />

                <Select
                  label="Select Screen (ACTIVE theatres)"
                  value={showScreenId}
                  onChange={setShowScreenId}
                  placeholder="Choose an active screen"
                  options={activeScreenOptions.map((sc) => ({
                    value: sc.id,
                    label: `${sc.theatreName} — ${sc.screen_name} (${sc.total_seats || 0} seats)`,
                  }))}
                />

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

              <div className="rounded bg-bg-secondary/75 border border-white/10 p-4 flex flex-col gap-4">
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
                  <Input
                    label="Regular (₹)"
                    type="number"
                    min="0"
                    step="0.01"
                    required
                    value={regularPrice}
                    onChange={(e) => setRegularPrice(e.target.value)}
                    inputClassName="font-mono"
                  />
                  <Input
                    label="Premium (₹)"
                    type="number"
                    min="0"
                    step="0.01"
                    required
                    value={premiumPrice}
                    onChange={(e) => setPremiumPrice(e.target.value)}
                    inputClassName="font-mono"
                  />
                  <Input
                    label="Recliner (₹)"
                    type="number"
                    min="0"
                    step="0.01"
                    required
                    value={reclinerPrice}
                    onChange={(e) => setReclinerPrice(e.target.value)}
                    inputClassName="font-mono"
                  />
                </div>
              </div>

              <div className="flex justify-end">
                <Button
                  type="submit"
                  loading={schedulingShow}
                  disabled={!showMovieId || !showScreenId || schedulingShow}
                >
                  Schedule Show
                </Button>
              </div>
            </GlassCard>
          </motion.section>
        )}
        </AnimatePresence>
      </main>

      {/* Register New Theatre Modal */}
      <Modal
        open={theatreModalOpen}
        onClose={() => !submittingTheatre && setTheatreModalOpen(false)}
        title="Register New Theatre"
        subtitle="New theatres require Platform Admin approval before adding screens or shows."
      >
        <form onSubmit={handleCreateTheatre} className="flex flex-col gap-4">
          <Input
            label="Theatre Name"
            required
            value={theatreName}
            onChange={(e) => setTheatreName(e.target.value)}
            placeholder="e.g. PVR Orion Mall"
          />
          <Input
            label="Address"
            required
            value={theatreAddress}
            onChange={(e) => setTheatreAddress(e.target.value)}
            placeholder="Dr. Rajkumar Road"
          />
          <Select
            label="City"
            icon="location_on"
            placement="top"
            value={theatreCity}
            onChange={setTheatreCity}
            options={cities}
          />
          <div className="flex justify-end gap-3 pt-3 border-t border-white/10">
            <Button
              variant="secondary"
              size="sm"
              disabled={submittingTheatre}
              onClick={() => setTheatreModalOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit" size="sm" loading={submittingTheatre}>
              Submit for Approval
            </Button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
