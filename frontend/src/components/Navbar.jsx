import { Link, NavLink, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import StatusBadge from './StatusBadge';

const CITIES = ['All', 'Bangalore', 'Mumbai', 'Delhi', 'Hyderabad'];

export default function Navbar() {
  const { user, city, setCity, logout } = useAuth();
  const navigate = useNavigate();

  function handleLogout() {
    logout();
    navigate('/auth');
  }

  function getInitials(name = '') {
    return name
      .split(' ')
      .filter(Boolean)
      .slice(0, 2)
      .map((part) => part[0].toUpperCase())
      .join('') || 'U';
  }

  const navClass = ({ isActive }) =>
    isActive
      ? 'px-3.5 py-2 rounded bg-surface-container border border-outline-variant text-on-surface font-label text-label-md whitespace-nowrap'
      : 'px-3.5 py-2 rounded text-on-surface-variant hover:text-on-surface hover:bg-surface-container/60 font-label text-label-md transition-colors duration-state-change whitespace-nowrap';

  return (
    <header className="sticky top-0 z-40 bg-surface-container-low border-b border-outline-variant h-16">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 h-full flex items-center justify-between gap-4">
        <div className="flex items-center gap-4 sm:gap-6">
          <Link to="/" className="flex items-center gap-2.5 shrink-0">
            <span className="w-9 h-9 rounded bg-primary text-on-primary flex items-center justify-center">
              <span className="material-symbols-outlined text-title-lg" aria-hidden="true">movie</span>
            </span>
            <span className="font-headline text-title-lg text-on-surface">CineBook</span>
          </Link>

          <div className="hidden sm:flex items-center gap-2 bg-surface-container border border-outline-variant rounded px-3 py-1.5">
            <span className="material-symbols-outlined text-body-lg text-primary" aria-hidden="true">location_on</span>
            <select
              aria-label="Select city"
              value={city}
              onChange={(e) => setCity(e.target.value)}
              className="bg-transparent border-none p-0 pr-6 text-label-md font-label text-on-surface focus:ring-0 cursor-pointer"
            >
              {CITIES.map((c) => (
                <option key={c} value={c} className="bg-surface-container text-on-surface">
                  {c === 'All' ? 'All Cities' : c}
                </option>
              ))}
            </select>
          </div>
        </div>

        <nav aria-label="Primary navigation" className="hidden md:flex items-center gap-1">
          <NavLink to="/" end className={navClass}>Movies</NavLink>
          {user?.role === 'CUSTOMER' && (
            <NavLink to="/bookings" className={navClass}>My Bookings</NavLink>
          )}
          {user?.role === 'PARTNER' && (
            <NavLink to="/partner" className={navClass}>Partner Portal</NavLink>
          )}
          {user?.role === 'PLATFORM_ADMIN' && (
            <NavLink to="/admin" className={navClass}>Admin Console</NavLink>
          )}
        </nav>

        <div className="flex items-center gap-3 shrink-0">
          {user ? (
            <>
              <div className="hidden sm:flex items-center gap-2.5 bg-surface-container border border-outline-variant rounded-full pl-2 pr-3 py-1">
                <span className="w-6 h-6 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center font-label text-label-sm">
                  {getInitials(user.name)}
                </span>
                <span className="font-label text-label-md text-on-surface">{user.name}</span>
                <StatusBadge value={user.role} />
              </div>
              <button
                type="button"
                onClick={handleLogout}
                className="inline-flex items-center justify-center gap-1.5 rounded bg-surface-container hover:bg-surface-container-high border border-outline-variant text-on-surface px-3.5 py-1.5 font-label text-label-md transition-colors duration-state-change"
              >
                <span className="material-symbols-outlined text-body-lg" aria-hidden="true">logout</span>
                <span>Logout</span>
              </button>
            </>
          ) : (
            <Link
              to="/auth"
              className="inline-flex items-center justify-center gap-1.5 rounded bg-primary hover:bg-primary-hover text-on-primary px-4 py-1.5 font-label text-label-md transition-colors duration-state-change"
            >
              Sign In
            </Link>
          )}
        </div>
      </div>
    </header>
  );
}
