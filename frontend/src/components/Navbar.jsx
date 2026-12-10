import { useState } from 'react';
import { Link, NavLink, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import StatusBadge from './StatusBadge';

export default function Navbar() {
  const { user, city, cities, setCity, logout } = useAuth();
  const navigate = useNavigate();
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

  const navClass = ({ isActive }) =>
    isActive
      ? 'px-3.5 py-2 rounded bg-surface-container border border-outline-variant text-on-surface font-label text-label-md whitespace-nowrap shadow-sm'
      : 'px-3.5 py-2 rounded text-on-surface-variant hover:text-on-surface hover:bg-surface-container/60 font-label text-label-md transition-colors duration-state-change whitespace-nowrap';

  const cityOptions = ['All', ...cities];

  return (
    <header className="sticky top-0 z-40 bg-surface-container-low/90 backdrop-blur-md border-b border-outline-variant/80">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 h-16 flex items-center justify-between gap-4">
        <div className="flex items-center gap-4 sm:gap-6">
          <Link to={brandTarget} className="flex items-center gap-2.5 shrink-0 group">
            <span className="w-9 h-9 rounded bg-primary group-hover:bg-primary-hover text-on-primary flex items-center justify-center shadow-sm shadow-primary/30 transition-colors">
              <span className="material-symbols-outlined text-title-lg" aria-hidden="true">movie</span>
            </span>
            <span className="font-headline text-title-lg text-on-surface tracking-tight">CineBook</span>
          </Link>

          {showBrowseControls && (
            <div className="hidden sm:flex items-center gap-2 bg-surface-container border border-outline-variant rounded px-3 py-1.5">
              <span className="material-symbols-outlined text-body-lg text-primary" aria-hidden="true">location_on</span>
              <select
                aria-label="Select city"
                value={city}
                onChange={(e) => setCity(e.target.value)}
                className="bg-transparent border-none p-0 pr-6 text-label-md font-label text-on-surface focus:ring-0 cursor-pointer"
              >
                {cityOptions.map((c) => (
                  <option key={c} value={c} className="bg-surface-container text-on-surface">
                    {c === 'All' ? 'All Cities' : c}
                  </option>
                ))}
              </select>
            </div>
          )}
        </div>

        <nav aria-label="Primary navigation" className="hidden md:flex items-center gap-1.5">
          {showBrowseControls && (
            <NavLink to="/" end className={navClass}>Movies</NavLink>
          )}
          {user?.role === 'CUSTOMER' && (
            <NavLink to="/bookings" className={navClass}>My Bookings</NavLink>
          )}
          {isPartner && (
            <NavLink to="/partner" className={navClass}>Partner Portal</NavLink>
          )}
          {isAdmin && (
            <NavLink to="/a/admin" className={navClass}>Admin Console</NavLink>
          )}
          {user && (
            <NavLink to="/profile" className={navClass}>Profile</NavLink>
          )}
        </nav>

        <div className="flex items-center gap-2.5 shrink-0">
          {user ? (
            <>
              <Link
                to="/profile"
                title="View Profile"
                className="hidden sm:flex items-center gap-2.5 bg-surface-container hover:bg-surface-container-high border border-outline-variant rounded-full pl-2 pr-3 py-1 transition-colors duration-state-change"
              >
                <span className="w-6 h-6 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center font-label text-label-sm">
                  {getInitials(user.name)}
                </span>
                <span className="font-label text-label-md text-on-surface">{user.name}</span>
                <StatusBadge value={user.role} />
              </Link>
              <button
                type="button"
                onClick={handleLogout}
                className="inline-flex items-center justify-center gap-1.5 rounded bg-surface-container hover:bg-surface-container-high border border-outline-variant text-on-surface px-3.5 py-1.5 font-label text-label-md transition-colors duration-state-change"
              >
                <span className="material-symbols-outlined text-body-lg" aria-hidden="true">logout</span>
                <span className="hidden sm:inline">Logout</span>
              </button>
            </>
          ) : (
            <Link
              to="/auth"
              className="inline-flex items-center justify-center gap-1.5 rounded bg-primary hover:bg-primary-hover text-on-primary px-4 py-1.5 font-label text-label-md shadow-sm shadow-primary/25 transition-colors duration-state-change"
            >
              Sign In
            </Link>
          )}

          <button
            type="button"
            aria-label="Toggle navigation menu"
            onClick={() => setMobileOpen((o) => !o)}
            className="md:hidden inline-flex items-center justify-center rounded bg-surface-container border border-outline-variant text-on-surface p-2"
          >
            <span className="material-symbols-outlined text-title-md" aria-hidden="true">
              {mobileOpen ? 'close' : 'menu'}
            </span>
          </button>
        </div>
      </div>

      {mobileOpen && (
        <div className="md:hidden border-t border-outline-variant bg-surface-container-low px-4 py-3 flex flex-col gap-2">
          {showBrowseControls && (
            <NavLink to="/" end onClick={() => setMobileOpen(false)} className={navClass}>Movies</NavLink>
          )}
          {user?.role === 'CUSTOMER' && (
            <NavLink to="/bookings" onClick={() => setMobileOpen(false)} className={navClass}>My Bookings</NavLink>
          )}
          {isPartner && (
            <NavLink to="/partner" onClick={() => setMobileOpen(false)} className={navClass}>Partner Portal</NavLink>
          )}
          {isAdmin && (
            <NavLink to="/a/admin" onClick={() => setMobileOpen(false)} className={navClass}>Admin Console</NavLink>
          )}
          {user && (
            <NavLink to="/profile" onClick={() => setMobileOpen(false)} className={navClass}>Profile</NavLink>
          )}
        </div>
      )}
    </header>
  );
}
