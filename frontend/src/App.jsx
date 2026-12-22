import { Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { AnimatePresence, motion } from 'framer-motion';
import { useAuth } from './context/AuthContext';
import { PAGE_VARIANTS } from './lib/motion';
import Navbar from './components/Navbar';
import Footer from './components/Footer';
import LandingPage from './pages/LandingPage';
import HomePage from './pages/HomePage';
import AuthPage from './pages/AuthPage';
import ShowtimesPage from './pages/ShowtimesPage';
import SeatSelectionPage from './pages/SeatSelectionPage';
import CheckoutPage from './pages/CheckoutPage';
import MyBookingsPage from './pages/MyBookingsPage';
import PartnerPage from './pages/PartnerPage';
import AdminPage from './pages/AdminPage';
import ProfilePage from './pages/ProfilePage';

function RequireRole({ role, children }) {
  const { user } = useAuth();
  if (!user) return <Navigate to="/auth" replace />;
  if (role && user.role !== role) {
    if (user.role === 'PARTNER') return <Navigate to="/partner" replace />;
    if (user.role === 'PLATFORM_ADMIN') return <Navigate to="/a/admin" replace />;
    return <Navigate to="/" replace />;
  }
  return children;
}

function CustomerOrGuestOnly({ children }) {
  const { user } = useAuth();
  if (user?.role === 'PARTNER') return <Navigate to="/partner" replace />;
  if (user?.role === 'PLATFORM_ADMIN') return <Navigate to="/a/admin" replace />;
  return children;
}

export default function App() {
  const location = useLocation();
  const hideFooter = /^\/shows\/[^/]+\/seats$/.test(location.pathname);

  return (
    <div className="min-h-screen flex flex-col text-on-surface">
      <Navbar />
      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={location.pathname}
          variants={PAGE_VARIANTS}
          initial="initial"
          animate="animate"
          exit="exit"
          className="flex-1 flex flex-col"
        >
          <Routes location={location}>
            <Route
              path="/"
              element={
                <CustomerOrGuestOnly>
                  <LandingPage />
                </CustomerOrGuestOnly>
              }
            />
            <Route
              path="/movies"
              element={
                <CustomerOrGuestOnly>
                  <HomePage />
                </CustomerOrGuestOnly>
              }
            />
            <Route path="/auth" element={<AuthPage />} />
            <Route
              path="/movies/:id/shows"
              element={
                <CustomerOrGuestOnly>
                  <ShowtimesPage />
                </CustomerOrGuestOnly>
              }
            />
            <Route
              path="/shows/:id/seats"
              element={
                <CustomerOrGuestOnly>
                  <SeatSelectionPage />
                </CustomerOrGuestOnly>
              }
            />

            <Route
              path="/bookings"
              element={
                <RequireRole role="CUSTOMER">
                  <MyBookingsPage />
                </RequireRole>
              }
            />
            <Route
              path="/bookings/:id"
              element={
                <RequireRole role="CUSTOMER">
                  <CheckoutPage />
                </RequireRole>
              }
            />

            <Route
              path="/profile"
              element={
                <RequireRole>
                  <ProfilePage />
                </RequireRole>
              }
            />

            <Route
              path="/partner"
              element={
                <RequireRole role="PARTNER">
                  <PartnerPage />
                </RequireRole>
              }
            />

            {/* Dedicated Admin login + console route */}
            <Route path="/a/admin" element={<AdminPage />} />
            <Route path="/admin" element={<Navigate to="/a/admin" replace />} />

            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </motion.div>
      </AnimatePresence>
      {!hideFooter && <Footer />}
    </div>
  );
}
