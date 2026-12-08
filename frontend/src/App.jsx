import { Navigate, Route, Routes } from 'react-router-dom';
import { useAuth } from './context/AuthContext';
import Navbar from './components/Navbar';
import HomePage from './pages/HomePage';
import AuthPage from './pages/AuthPage';
import ShowtimesPage from './pages/ShowtimesPage';
import SeatSelectionPage from './pages/SeatSelectionPage';
import CheckoutPage from './pages/CheckoutPage';
import MyBookingsPage from './pages/MyBookingsPage';
import PartnerPage from './pages/PartnerPage';
import AdminPage from './pages/AdminPage';

function RequireRole({ role, children }) {
  const { user } = useAuth();
  if (!user) return <Navigate to="/auth" replace />;
  if (role && user.role !== role) return <Navigate to="/" replace />;
  return children;
}

export default function App() {
  return (
    <div className="min-h-screen flex flex-col bg-surface text-on-surface">
      <Navbar />
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/auth" element={<AuthPage />} />
        <Route path="/movies/:id/shows" element={<ShowtimesPage />} />
        <Route path="/shows/:id/seats" element={<SeatSelectionPage />} />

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
          path="/partner"
          element={
            <RequireRole role="PARTNER">
              <PartnerPage />
            </RequireRole>
          }
        />

        <Route
          path="/admin"
          element={
            <RequireRole role="PLATFORM_ADMIN">
              <AdminPage />
            </RequireRole>
          }
        />

        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </div>
  );
}
