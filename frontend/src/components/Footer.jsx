import { useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import Modal from './ui/Modal';
import Button from './ui/Button';

const INFO_CONTENT = {
  contact: {
    title: 'Contact CineBook',
    subtitle: 'Platform support & venue onboarding',
    body: 'Use your CineBook account portal to manage active seat holds, review booking confirmations, or submit theatre partner requests directly inside the Partner Portal.',
  },
  privacy: {
    title: 'Privacy Policy',
    subtitle: 'Data handling & seat reservation security',
    body: 'CineBook stores only the account details, booking references, and showtime selections required to authenticate your session and process ticket reservations securely.',
  },
  terms: {
    title: 'Terms of Service',
    subtitle: 'Seat holds, confirmations & cancellations',
    body: 'Selected seats are held for a 5-minute reservation window while you confirm your booking. Unconfirmed holds automatically expire and return seats to public availability.',
  },
};

export default function Footer() {
  const { user } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const [modalKey, setModalKey] = useState(null);

  const isPartner = user?.role === 'PARTNER';
  const isAdmin = user?.role === 'PLATFORM_ADMIN';

  function handleAboutClick() {
    if (location.pathname === '/') {
      const el = document.getElementById('why-cinebook');
      if (el) {
        el.scrollIntoView({ behavior: 'smooth', block: 'start' });
        return;
      }
    }
    navigate('/#why-cinebook');
  }

  const activeModal = modalKey ? INFO_CONTENT[modalKey] : null;

  return (
    <footer className="mt-auto border-t border-white/10 bg-bg-secondary/70 backdrop-blur-xl">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 py-10 flex flex-col gap-8">
        <div className="flex flex-col md:flex-row md:items-center justify-between gap-6">
          <div className="flex flex-col gap-2 max-w-sm">
            <Link to={isPartner ? '/partner' : isAdmin ? '/a/admin' : '/'} className="flex items-center gap-2.5 w-fit">
              <span className="w-8 h-8 rounded-sm bg-gradient-to-br from-primary to-primary-hover flex items-center justify-center shadow-violet-glow border border-white/15">
                <svg viewBox="0 0 24 24" className="w-4 h-4 text-on-primary" fill="none" aria-hidden="true">
                  <path
                    d="M4 7.5A2.5 2.5 0 0 1 6.5 5h11A2.5 2.5 0 0 1 20 7.5v2a2 2 0 1 0 0 4v3A2.5 2.5 0 0 1 17.5 19h-11A2.5 2.5 0 0 1 4 16.5v-3a2 2 0 1 0 0-4v-2Z"
                    stroke="currentColor"
                    strokeWidth="1.75"
                    strokeLinejoin="round"
                  />
                  <path d="M10.5 9.5 14.5 12l-4 2.5v-5Z" fill="#67E8F9" />
                </svg>
              </span>
              <span className="font-headline text-title-md font-bold text-on-surface">
                Cine<span className="text-primary-soft">Book</span>
              </span>
            </Link>
            <p className="font-body text-body-sm text-on-surface-variant">
              Discover live showtimes, lock your seats in real time, and experience cinema effortlessly.
            </p>
          </div>

          <nav aria-label="Footer navigation" className="flex flex-wrap items-center gap-x-6 gap-y-3">
            {!isPartner && !isAdmin && (
              <Link
                to="/movies"
                className="font-label text-label-md text-on-surface-variant hover:text-on-surface transition-[transform,color] ease-ios-micro duration-state-change active:scale-[0.97]"
              >
                Explore Movies
              </Link>
            )}
            <Link
              to={user ? '/bookings' : '/auth'}
              className="font-label text-label-md text-on-surface-variant hover:text-on-surface transition-[transform,color] ease-ios-micro duration-state-change active:scale-[0.97]"
            >
              My Bookings
            </Link>
            {!isPartner && !isAdmin && (
              <button
                type="button"
                onClick={handleAboutClick}
                className="font-label text-label-md text-on-surface-variant hover:text-on-surface transition-[transform,color] ease-ios-micro duration-state-change active:scale-[0.97]"
              >
                About
              </button>
            )}
            <button
              type="button"
              onClick={() => setModalKey('contact')}
              className="font-label text-label-md text-on-surface-variant hover:text-on-surface transition-[transform,color] ease-ios-micro duration-state-change active:scale-[0.97]"
            >
              Contact
            </button>
            <button
              type="button"
              onClick={() => setModalKey('privacy')}
              className="font-label text-label-md text-on-surface-variant hover:text-on-surface transition-[transform,color] ease-ios-micro duration-state-change active:scale-[0.97]"
            >
              Privacy Policy
            </button>
            <button
              type="button"
              onClick={() => setModalKey('terms')}
              className="font-label text-label-md text-on-surface-variant hover:text-on-surface transition-[transform,color] ease-ios-micro duration-state-change active:scale-[0.97]"
            >
              Terms of Service
            </button>
          </nav>
        </div>

        <div className="pt-6 border-t border-white/10 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <p className="font-body text-body-sm text-on-surface-variant">
            © {new Date().getFullYear()} CineBook. All rights reserved.
          </p>
          <p className="font-mono text-mono-sm text-on-surface-variant/80">
            Real-time seat locking · Glassmorphic Cinema Platform
          </p>
        </div>
      </div>

      <Modal
        open={Boolean(activeModal)}
        onClose={() => setModalKey(null)}
        title={activeModal?.title || ''}
        subtitle={activeModal?.subtitle || ''}
        footer={
          <Button variant="secondary" size="sm" onClick={() => setModalKey(null)}>
            Close
          </Button>
        }
      >
        <p className="leading-relaxed">{activeModal?.body}</p>
      </Modal>
    </footer>
  );
}
