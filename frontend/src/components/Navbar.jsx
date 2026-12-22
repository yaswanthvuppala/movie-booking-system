import { useState } from 'react';
import { Link, NavLink, useLocation, useNavigate } from 'react-router-dom';
import { AnimatePresence, motion } from 'framer-motion';
import { useAuth } from '../context/AuthContext';
import { DRAWER_VARIANTS, SPRING_PILL } from '../lib/motion';
import StatusBadge from './StatusBadge';
import Select from './ui/Select';

export default function Navbar() {
  const { user, city, cities, setCity, logout } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const [mobileOpen, setMobileOpen] = useState(false);

  const isPartner = user?.role === 'PARTNER';
  const isAdmin = user?.role === 'PLATFORM_ADMIN';
  const showBrowseControls = !isPartner && !isAdmin;

  const brandTarget = isPartner ? '/partner' : isAdmin ? '/a/admin' : '/';

  function handleLogout() {
    const wasAdmin = isAdmin;
    logout();
    setMobileOpen(false);
    navigate(wasAdmin ? '/a/admin' : '/auth');
  }

  function handleSectionLink(sectionId) {
    setMobileOpen(false);
    if (location.pathname === '/') {
      const el = document.getElementById(sectionId);
      if (el) {
        el.scrollIntoView({ behavior: 'smooth', block: 'start' });
        return;
      }
    }
    navigate(`/#${sectionId}`);
  }

  function getInitials(name = '') {
    return (
      name
        .split(' ')
        .filter(Boolean)
        .slice(0, 2)
        .map((part) => part[0].toUpperCase())
        .join('') || 'U'
    );
  }

  const navPillLink = (to, label, end = false, onClick = undefined) => (
    <NavLink
      key={to}
      to={to}
      end={end}
      onClick={onClick}
      className={({ isActive }) =>
        `relative px-3.5 py-1.5 rounded-full font-label text-label-md whitespace-nowrap transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97] ${
          isActive
            ? 'text-on-surface'
            : 'text-on-surface-variant hover:text-on-surface hover:bg-white/[0.06]'
        }`
      }
    >
      {({ isActive }) => (
        <>
          {isActive && !onClick && (
            <motion.span
              layoutId="navbar-active-pill"
              transition={SPRING_PILL}
              className="absolute inset-0 rounded-full cb-pill-frosted"
              aria-hidden="true"
            />
          )}
          {isActive && onClick && (
            <span
              className="absolute inset-0 rounded-full cb-pill-frosted"
              aria-hidden="true"
            />
          )}
          <span className="relative z-10">{label}</span>
        </>
      )}
    </NavLink>
  );

  const sectionBtnClass =
    'px-3.5 py-1.5 rounded-full text-on-surface-variant hover:text-on-surface hover:bg-white/[0.06] font-label text-label-md transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97] whitespace-nowrap';

  const cityOptions = ['All', ...cities].map((c) => ({
    value: c,
    label: c === 'All' ? 'All Cities' : c,
  }));

  return (
    <header className="sticky top-0 z-40 px-4 sm:px-6 pt-3 pb-1 pointer-events-none">
      <div className="max-w-7xl mx-auto cb-glass-strong rounded-lg px-4 sm:px-5 h-16 flex items-center justify-between gap-3 pointer-events-auto">
        {/* Left: Brand */}
        <Link to={brandTarget} className="flex items-center gap-2.5 shrink-0 group active:scale-[0.97] transition-transform ease-ios-micro duration-state-change">
          <span className="w-9 h-9 rounded-sm bg-gradient-to-br from-primary to-primary-hover flex items-center justify-center shadow-violet-glow border border-white/15 group-hover:scale-105 transition-transform ease-ios-sheet duration-surface-enter">
            <svg viewBox="0 0 24 24" className="w-5 h-5 text-on-primary" fill="none" aria-hidden="true">
              <path
                d="M4 7.5A2.5 2.5 0 0 1 6.5 5h11A2.5 2.5 0 0 1 20 7.5v2a2 2 0 1 0 0 4v3A2.5 2.5 0 0 1 17.5 19h-11A2.5 2.5 0 0 1 4 16.5v-3a2 2 0 1 0 0-4v-2Z"
                stroke="currentColor"
                strokeWidth="1.75"
                strokeLinejoin="round"
              />
              <path d="M10.5 9.5 14.5 12l-4 2.5v-5Z" fill="#67E8F9" />
            </svg>
          </span>
          <span className="font-headline text-title-lg font-bold tracking-tight text-on-surface">
            Cine<span className="text-primary-soft">Book</span>
          </span>
        </Link>

        {/* Center: Primary Navigation */}
        <nav aria-label="Primary navigation" className="hidden lg:flex items-center gap-1">
          {showBrowseControls && (
            <>
              {navPillLink('/', 'Home', true)}
              {navPillLink('/movies', 'Explore Movies')}
              <button
                type="button"
                onClick={() => handleSectionLink('how-it-works')}
                className={sectionBtnClass}
              >
                How It Works
              </button>
              <button
                type="button"
                onClick={() => handleSectionLink('why-cinebook')}
                className={sectionBtnClass}
              >
                About
              </button>
            </>
          )}
          {user?.role === 'CUSTOMER' && navPillLink('/bookings', 'My Bookings')}
          {isPartner && navPillLink('/partner', 'Partner Portal')}
          {isAdmin && navPillLink('/a/admin', 'Admin Console')}
        </nav>

        {/* Right: City Selector + Auth Controls */}
        <div className="flex items-center gap-2 sm:gap-2.5 shrink-0">
          {showBrowseControls && (
            <Select
              variant="pill"
              align="right"
              icon="location_on"
              ariaLabel="Select city"
              value={city}
              onChange={setCity}
              options={cityOptions}
              className="hidden sm:flex"
            />
          )}

          {user ? (
            <>
              <Link
                to="/profile"
                title="View Profile"
                className="hidden sm:flex items-center gap-2 bg-white/[0.05] hover:bg-white/[0.1] border border-white/10 rounded-full pl-1.5 pr-3 py-1 transition-[transform,background-color,border-color] ease-ios-micro duration-state-change active:scale-[0.97]"
              >
                <span className="w-7 h-7 rounded-full bg-primary-container border border-primary/40 text-on-primary-container flex items-center justify-center font-label text-label-sm">
                  {getInitials(user.name)}
                </span>
                <span className="font-label text-label-md text-on-surface max-w-[110px] truncate">
                  {user.name}
                </span>
                <StatusBadge value={user.role} />
              </Link>
              <button
                type="button"
                onClick={handleLogout}
                className="inline-flex items-center justify-center gap-1.5 rounded-full bg-white/[0.05] hover:bg-white/[0.1] border border-white/15 text-on-surface px-3.5 py-1.5 font-label text-label-md transition-[transform,background-color,border-color] ease-ios-micro duration-state-change active:scale-[0.97]"
              >
                <span className="material-symbols-outlined text-[17px]" aria-hidden="true">
                  logout
                </span>
                <span className="hidden sm:inline">Logout</span>
              </button>
            </>
          ) : (
            <div className="hidden sm:flex items-center gap-2">
              <Link
                to="/auth"
                className="px-3.5 py-1.5 rounded-full text-on-surface-variant hover:text-on-surface hover:bg-white/[0.06] font-label text-label-md transition-[transform,color,background-color] ease-ios-micro duration-state-change active:scale-[0.97]"
              >
                Sign In
              </Link>
              <Link
                to="/auth?mode=register"
                className="inline-flex items-center justify-center gap-1.5 rounded-full bg-primary hover:bg-primary-hover text-on-primary px-4 py-1.5 font-label text-label-md shadow-violet-glow transition-[transform,background-color,box-shadow] ease-ios-micro duration-state-change active:scale-[0.97]"
              >
                Get Started
              </Link>
            </div>
          )}

          <button
            type="button"
            aria-label="Toggle navigation menu"
            aria-expanded={mobileOpen}
            onClick={() => setMobileOpen((o) => !o)}
            className="lg:hidden inline-flex items-center justify-center rounded-full bg-white/[0.06] border border-white/15 text-on-surface p-2 hover:bg-white/[0.1] transition-[transform,background-color] ease-ios-micro duration-state-change active:scale-[0.97]"
          >
            <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
              {mobileOpen ? 'close' : 'menu'}
            </span>
          </button>
        </div>
      </div>

      {/* Mobile Drawer */}
      <AnimatePresence>
        {mobileOpen && (
          <motion.div
            variants={DRAWER_VARIANTS}
            initial="initial"
            animate="animate"
            exit="exit"
            className="lg:hidden origin-top max-w-7xl mx-auto mt-2 cb-glass-strong rounded-lg p-4 flex flex-col gap-2 pointer-events-auto"
          >
            {showBrowseControls && (
              <>
                <div className="sm:hidden mb-1">
                  <Select
                    variant="field"
                    icon="location_on"
                    ariaLabel="Select city mobile"
                    value={city}
                    onChange={setCity}
                    options={cityOptions}
                  />
                </div>
                {navPillLink('/', 'Home', true, () => setMobileOpen(false))}
                {navPillLink('/movies', 'Explore Movies', false, () => setMobileOpen(false))}
                <button
                  type="button"
                  onClick={() => handleSectionLink('how-it-works')}
                  className={`${sectionBtnClass} text-left`}
                >
                  How It Works
                </button>
                <button
                  type="button"
                  onClick={() => handleSectionLink('why-cinebook')}
                  className={`${sectionBtnClass} text-left`}
                >
                  About
                </button>
              </>
            )}
            {user?.role === 'CUSTOMER' &&
              navPillLink('/bookings', 'My Bookings', false, () => setMobileOpen(false))}
            {isPartner &&
              navPillLink('/partner', 'Partner Portal', false, () => setMobileOpen(false))}
            {isAdmin &&
              navPillLink('/a/admin', 'Admin Console', false, () => setMobileOpen(false))}
            {user ? (
              navPillLink('/profile', `Profile (${user.name})`, false, () => setMobileOpen(false))
            ) : (
              <div className="sm:hidden grid grid-cols-2 gap-2 pt-2 border-t border-white/10">
                <Link
                  to="/auth"
                  onClick={() => setMobileOpen(false)}
                  className="cb-btn-secondary py-2 text-center"
                >
                  Sign In
                </Link>
                <Link
                  to="/auth?mode=register"
                  onClick={() => setMobileOpen(false)}
                  className="cb-btn-primary py-2 text-center"
                >
                  Get Started
                </Link>
              </div>
            )}
          </motion.div>
        )}
      </AnimatePresence>
    </header>
  );
}
