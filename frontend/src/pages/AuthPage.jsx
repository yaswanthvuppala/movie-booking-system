import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { loginUser, registerUser } from '../api/client';
import { useAuth } from '../context/AuthContext';

export default function AuthPage() {
  const [mode, setMode] = useState('login');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState('CUSTOMER');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const { saveAuth } = useAuth();
  const navigate = useNavigate();

  function redirectByRole(role) {
    if (role === 'PARTNER') navigate('/partner');
    else if (role === 'PLATFORM_ADMIN') navigate('/admin');
    else navigate('/');
  }

  async function handleSubmit(e) {
    e.preventDefault();
    setError('');
    setLoading(true);

    try {
      const data =
        mode === 'login'
          ? await loginUser(email, password)
          : await registerUser(name, email, password, role);

      saveAuth(data);
      redirectByRole(data.user.role);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  }

  return (
    <main className="flex-1 flex items-center justify-center px-4 py-12">
      <section className="w-full max-w-md rounded-lg bg-surface-container border border-outline-variant p-6 sm:p-8 flex flex-col gap-6">
        <div className="flex flex-col gap-1.5 text-center">
          <h1 className="font-headline text-headline-md text-on-surface">Welcome to CineBook</h1>
          <p className="font-body text-body-md text-on-surface-variant">
            Book movie tickets, hold seats, and manage your passes.
          </p>
        </div>

        <div role="tablist" aria-label="Authentication mode" className="grid grid-cols-2 gap-1 bg-surface border border-outline-variant rounded p-1">
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'login'}
            onClick={() => { setMode('login'); setError(''); }}
            className={`py-2 rounded font-label text-label-lg transition-colors duration-state-change ${
              mode === 'login'
                ? 'bg-surface-container-high text-on-surface'
                : 'text-on-surface-variant hover:text-on-surface'
            }`}
          >
            Sign In
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'register'}
            onClick={() => { setMode('register'); setError(''); }}
            className={`py-2 rounded font-label text-label-lg transition-colors duration-state-change ${
              mode === 'register'
                ? 'bg-surface-container-high text-on-surface'
                : 'text-on-surface-variant hover:text-on-surface'
            }`}
          >
            Register
          </button>
        </div>

        {error && (
          <div className="rounded bg-danger-container border border-danger/40 px-4 py-3 font-body text-body-md text-on-danger-container">
            {error}
          </div>
        )}

        <form onSubmit={handleSubmit} className="flex flex-col gap-5">
          {mode === 'register' && (
            <>
              <div className="flex flex-col gap-1.5">
                <span className="font-label text-label-md text-on-surface">Account Type</span>
                <div className="grid grid-cols-2 gap-2">
                  <button
                    type="button"
                    onClick={() => setRole('CUSTOMER')}
                    className={`rounded border px-3 py-2.5 text-left transition-colors duration-state-change ${
                      role === 'CUSTOMER'
                        ? 'bg-primary-container border-primary text-on-primary-container'
                        : 'bg-surface border-outline-variant text-on-surface-variant hover:text-on-surface'
                    }`}
                  >
                    <span className="block font-label text-label-md">Customer</span>
                    <span className="block font-body text-body-sm opacity-80">Book movie tickets</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => setRole('PARTNER')}
                    className={`rounded border px-3 py-2.5 text-left transition-colors duration-state-change ${
                      role === 'PARTNER'
                        ? 'bg-primary-container border-primary text-on-primary-container'
                        : 'bg-surface border-outline-variant text-on-surface-variant hover:text-on-surface'
                    }`}
                  >
                    <span className="block font-label text-label-md">Partner</span>
                    <span className="block font-body text-body-sm opacity-80">Manage theatres & shows</span>
                  </button>
                </div>
              </div>

              <label className="flex flex-col gap-1.5">
                <span className="font-label text-label-md text-on-surface">Full Name</span>
                <input
                  type="text"
                  required
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="Aarav Mehta"
                  className="w-full rounded bg-surface border border-outline-variant text-on-surface placeholder-on-surface-variant px-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
                />
              </label>
            </>
          )}

          <label className="flex flex-col gap-1.5">
            <span className="font-label text-label-md text-on-surface">Email</span>
            <div className="relative flex items-center">
              <span aria-hidden="true" className="material-symbols-outlined text-title-md text-on-surface-variant absolute left-3 pointer-events-none">
                mail
              </span>
              <input
                type="email"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="aarav@cinebook.in"
                className="w-full rounded bg-surface border border-outline-variant text-on-surface placeholder-on-surface-variant pl-10 pr-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
              />
            </div>
          </label>

          <label className="flex flex-col gap-1.5">
            <span className="font-label text-label-md text-on-surface">Password</span>
            <div className="relative flex items-center">
              <span aria-hidden="true" className="material-symbols-outlined text-title-md text-on-surface-variant absolute left-3 pointer-events-none">
                lock
              </span>
              <input
                type="password"
                required
                minLength={mode === 'register' ? 8 : 1}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={mode === 'register' ? 'Minimum 8 characters' : 'Enter your password'}
                className="w-full rounded bg-surface border border-outline-variant text-on-surface placeholder-on-surface-variant pl-10 pr-3.5 py-2.5 text-body-md focus:border-primary focus:ring-1 focus:ring-primary focus:outline-none"
              />
            </div>
          </label>

          <button
            type="submit"
            disabled={loading}
            className="w-full rounded bg-primary hover:bg-primary-hover text-on-primary py-3 font-label text-label-lg transition-colors duration-state-change disabled:opacity-50"
          >
            {loading
              ? 'Please wait...'
              : mode === 'login'
              ? 'Sign In to CineBook'
              : role === 'PARTNER'
              ? 'Create Partner Account'
              : 'Create Customer Account'}
          </button>
        </form>
      </section>
    </main>
  );
}
