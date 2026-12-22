import { useEffect, useState } from 'react';
import { Navigate, useNavigate, useSearchParams } from 'react-router-dom';
import { GoogleLogin } from '@react-oauth/google';
import { AnimatePresence, motion } from 'framer-motion';
import { googleLogin, loginUser, registerUser, sendEmailOTP, verifyEmailOTP } from '../api/client';
import { useAuth } from '../context/AuthContext';
import { PANEL_VARIANTS, SPRING_PILL } from '../lib/motion';
import GlassCard from '../components/ui/GlassCard';
import Button from '../components/ui/Button';
import Input from '../components/ui/Input';
import Alert from '../components/ui/Alert';

const AUTH_TABS = [
  { id: 'login', label: 'Sign In' },
  { id: 'otp', label: 'Email OTP' },
  { id: 'register', label: 'Register' },
];

const hasGoogleClientId = Boolean((import.meta.env.VITE_GOOGLE_CLIENT_ID || '').trim());

export default function AuthPage() {
  const [searchParams] = useSearchParams();
  const rawInitialMode = searchParams.get('mode');
  const initialMode =
    rawInitialMode === 'register' || rawInitialMode === 'otp' ? rawInitialMode : 'login';

  const [mode, setMode] = useState(initialMode);
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState('CUSTOMER');
  const [otpStep, setOtpStep] = useState('email'); // 'email' | 'code'
  const [otpCode, setOtpCode] = useState('');
  const [otpCooldown, setOtpCooldown] = useState(0);
  const [otpNotice, setOtpNotice] = useState('');
  const [otpLocked, setOtpLocked] = useState(false);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [googleLoading, setGoogleLoading] = useState(false);

  const { user, saveAuth } = useAuth();
  const navigate = useNavigate();

  useEffect(() => {
    const paramMode = searchParams.get('mode');
    if (paramMode === 'register' || paramMode === 'login' || paramMode === 'otp') {
      setMode(paramMode);
      setError('');
    }
  }, [searchParams]);

  useEffect(() => {
    if (otpCooldown <= 0) return undefined;
    const timer = setInterval(() => {
      setOtpCooldown((prev) => (prev <= 1 ? 0 : prev - 1));
    }, 1000);
    return () => clearInterval(timer);
  }, [otpCooldown]);

  if (user) {
    if (user.role === 'PARTNER') return <Navigate to="/partner" replace />;
    if (user.role === 'PLATFORM_ADMIN') return <Navigate to="/a/admin" replace />;
    return <Navigate to="/movies" replace />;
  }

  function redirectByRole(userRole) {
    if (userRole === 'PARTNER') navigate('/partner');
    else navigate('/movies');
  }

  function completeAuth(data, adminErrorMessage = 'Invalid email or password.') {
    if (data.user?.role === 'PLATFORM_ADMIN') {
      setError(adminErrorMessage);
      return false;
    }
    saveAuth(data);
    redirectByRole(data.user.role);
    return true;
  }

  function switchMode(nextMode) {
    setMode(nextMode);
    setError('');
    if (nextMode !== 'otp') {
      setOtpNotice('');
    }
  }

  async function handleSubmit(e) {
    e.preventDefault();
    setError('');

    if (mode === 'register' && name.trim().length < 2) {
      setError('Please enter your full name.');
      return;
    }
    if (mode === 'register' && password.length < 8) {
      setError('Password must be at least 8 characters.');
      return;
    }

    setLoading(true);
    try {
      const data =
        mode === 'login'
          ? await loginUser(email, password)
          : await registerUser(name.trim(), email.trim(), password, role);

      completeAuth(data);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  }

  async function requestOTP(targetEmail) {
    setError('');
    setOtpNotice('');
    setLoading(true);
    try {
      const res = await sendEmailOTP(targetEmail);
      setOtpNotice(res.message || 'If the email is valid, a 6-digit verification code has been sent.');
      setOtpStep('code');
      setOtpCode('');
      setOtpLocked(false);
      setOtpCooldown(60);
    } catch (err) {
      if (err.status === 429) {
        setOtpCooldown(err.retryAfter > 0 ? err.retryAfter : 60);
        setError(err.message || 'Please wait before requesting another verification code.');
      } else {
        setError(err.message);
      }
    } finally {
      setLoading(false);
    }
  }

  async function handleSendOTP(e) {
    e.preventDefault();
    const normalized = email.trim().toLowerCase();
    if (!normalized) {
      setError('Please enter your email address.');
      return;
    }
    setEmail(normalized);
    await requestOTP(normalized);
  }

  async function handleResendOTP() {
    if (otpCooldown > 0) return;
    await requestOTP(email.trim().toLowerCase());
  }

  async function handleVerifyOTP(e) {
    e.preventDefault();
    setError('');

    if (otpLocked) {
      setError('Too many invalid attempts. Please request a new verification code.');
      return;
    }
    if (otpCode.length !== 6) {
      setError('Please enter the 6-digit verification code.');
      return;
    }

    setLoading(true);
    try {
      const data = await verifyEmailOTP(email.trim().toLowerCase(), otpCode);
      completeAuth(data, 'Please use the admin login portal.');
    } catch (err) {
      if (err.status === 401) {
        setError('Invalid or expired verification code. Please check the code or request a new one.');
      } else if (err.status === 429) {
        setOtpLocked(true);
        setOtpCode('');
        setError('Too many invalid attempts. Please request a new verification code.');
      } else {
        setError(err.message);
      }
    } finally {
      setLoading(false);
    }
  }

  async function handleGoogleSuccess(credentialResponse) {
    const idToken = credentialResponse?.credential;
    if (!idToken) {
      setError('Google did not return a valid credential. Please try again.');
      return;
    }

    setError('');
    setGoogleLoading(true);
    try {
      const data = await googleLogin(idToken);
      completeAuth(data, 'Please use the admin login portal.');
    } catch (err) {
      setError(err.message);
    } finally {
      setGoogleLoading(false);
    }
  }

  return (
    <main className="relative flex-1 flex items-center justify-center px-4 sm:px-6 py-12 overflow-hidden">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-24 left-1/4 w-96 h-96 rounded-full bg-primary/20 blur-[130px]"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute bottom-0 right-1/4 w-80 h-80 rounded-full bg-cyan/10 blur-[120px]"
      />

      <div className="relative w-full max-w-5xl grid grid-cols-1 lg:grid-cols-12 gap-6 items-stretch">
        {/* Left Cinematic Brand Panel */}
        <GlassCard className="hidden lg:flex lg:col-span-5 p-8 flex-col justify-between relative overflow-hidden">
          <div
            aria-hidden="true"
            className="pointer-events-none absolute -bottom-16 -right-16 w-56 h-56 rounded-full bg-primary/25 blur-3xl"
          />
          <div className="flex flex-col gap-4">
            <span className="inline-flex items-center gap-2 w-fit rounded-full bg-primary-container border border-primary/35 px-3 py-1 font-label text-label-sm text-on-primary-container uppercase">
              <span className="w-1.5 h-1.5 rounded-full bg-cyan" aria-hidden="true" />
              CineBook Access
            </span>
            <h2 className="font-headline text-headline-lg text-on-surface leading-tight">
              Reserve Your Seat Before Showtime Fills Up.
            </h2>
            <p className="font-body text-body-md text-on-surface-variant leading-relaxed">
              Sign in as a customer to lock seats in real time and manage tickets, or register as a theatre partner to manage screens and schedules.
            </p>
          </div>

          <div className="flex flex-col gap-3 pt-6 border-t border-white/10">
            <div className="flex items-center gap-3">
              <span className="w-9 h-9 rounded-sm bg-white/[0.06] border border-white/10 flex items-center justify-center text-cyan">
                <span className="material-symbols-outlined text-[18px]" aria-hidden="true">event_seat</span>
              </span>
              <div>
                <p className="font-label text-label-md text-on-surface">Live Seat Floor</p>
                <p className="font-body text-body-sm text-on-surface-variant">5-minute protected seat hold</p>
              </div>
            </div>
            <div className="flex items-center gap-3">
              <span className="w-9 h-9 rounded-sm bg-white/[0.06] border border-white/10 flex items-center justify-center text-primary-soft">
                <span className="material-symbols-outlined text-[18px]" aria-hidden="true">theaters</span>
              </span>
              <div>
                <p className="font-label text-label-md text-on-surface">Partner Portal</p>
                <p className="font-body text-body-sm text-on-surface-variant">Configure screens & class pricing</p>
              </div>
            </div>
          </div>
        </GlassCard>

        {/* Right Glassmorphic Auth Form */}
        <GlassCard strong as="section" className="lg:col-span-7 p-6 sm:p-9 flex flex-col gap-6">
          <div className="flex flex-col gap-1.5">
            <h1 className="font-headline text-headline-md sm:text-headline-lg text-on-surface">
              {mode === 'login'
                ? 'Welcome back'
                : mode === 'otp'
                ? 'Sign in with email code'
                : 'Create your account'}
            </h1>
            <p className="font-body text-body-md text-on-surface-variant">
              {mode === 'login'
                ? 'Sign in to access bookings, live holds, or your partner console.'
                : mode === 'otp'
                ? 'We will email you a one-time 6-digit verification code.'
                : 'Choose a customer or partner account to get started with CineBook.'}
            </p>
          </div>

          <div
            role="tablist"
            aria-label="Authentication mode"
            className="grid grid-cols-3 gap-1.5 bg-bg-secondary/90 border border-white/10 rounded p-1"
          >
            {AUTH_TABS.map((t) => {
              const isActive = mode === t.id;
              return (
                <button
                  key={t.id}
                  type="button"
                  role="tab"
                  aria-selected={isActive}
                  onClick={() => switchMode(t.id)}
                  className={`relative py-2 rounded-sm font-label text-label-md transition-[transform,color] ease-ios-micro duration-state-change active:scale-[0.97] ${
                    isActive
                      ? 'text-on-surface'
                      : 'text-on-surface-variant hover:text-on-surface'
                  }`}
                >
                  {isActive && (
                    <motion.span
                      layoutId="auth-mode-pill"
                      transition={SPRING_PILL}
                      className="absolute inset-0 rounded-sm cb-pill-frosted"
                      aria-hidden="true"
                    />
                  )}
                  <span className="relative z-10">{t.label}</span>
                </button>
              );
            })}
          </div>

          {otpNotice && mode === 'otp' && <Alert type="info">{otpNotice}</Alert>}
          {error && <Alert type="error">{error}</Alert>}

          <AnimatePresence mode="wait" initial={false}>
            <motion.div
              key={`${mode}:${mode === 'otp' ? otpStep : 'form'}`}
              variants={PANEL_VARIANTS}
              initial="initial"
              animate="animate"
              exit="exit"
            >
              {mode === 'otp' ? (
                otpStep === 'email' ? (
                  <form onSubmit={handleSendOTP} className="flex flex-col gap-5">
                    <Input
                      label="Email"
                      name="otp_email"
                      autoComplete="email"
                      icon="mail"
                      type="email"
                      required
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      placeholder="aarav@cinebook.in"
                    />
                    <Button type="submit" loading={loading} disabled={loading || otpCooldown > 0} size="lg" className="w-full mt-1">
                      {loading
                        ? 'Sending code...'
                        : otpCooldown > 0
                        ? `Send Verification Code (${otpCooldown}s)`
                        : 'Send Verification Code'}
                    </Button>
                  </form>
                ) : (
                  <form onSubmit={handleVerifyOTP} className="flex flex-col gap-5">
                    <div className="flex items-center justify-between gap-3 rounded-sm bg-white/[0.04] border border-white/10 px-4 py-2.5">
                      <span className="font-mono text-body-sm text-on-surface truncate">{email}</span>
                      <button
                        type="button"
                        onClick={() => {
                          setOtpStep('email');
                          setOtpCode('');
                          setOtpLocked(false);
                          setOtpNotice('');
                          setError('');
                        }}
                        className="font-label text-label-sm text-cyan hover:underline transition-transform ease-ios-micro duration-state-change active:scale-[0.97] shrink-0"
                      >
                        Change email
                      </button>
                    </div>

                    <Input
                      label="6-Digit Verification Code"
                      name="otp_code"
                      autoComplete="one-time-code"
                      inputMode="numeric"
                      icon="pin"
                      type="text"
                      maxLength={6}
                      required
                      value={otpCode}
                      onChange={(e) => {
                        const digitsOnly = e.target.value.replace(/\D/g, '').slice(0, 6);
                        setOtpCode(digitsOnly);
                      }}
                      placeholder="000000"
                    />

                    <Button
                      type="submit"
                      loading={loading}
                      disabled={loading || otpLocked || otpCode.length !== 6}
                      size="lg"
                      className="w-full mt-1"
                    >
                      {loading ? 'Verifying...' : 'Verify & Sign In'}
                    </Button>

                    <div className="flex items-center justify-between text-body-sm">
                      <span className="text-on-surface-variant">Didn&apos;t receive the code?</span>
                      <button
                        type="button"
                        disabled={loading || otpCooldown > 0}
                        onClick={handleResendOTP}
                        className="font-label text-label-md text-primary-soft hover:underline transition-[transform,opacity] ease-ios-micro duration-state-change active:scale-[0.97] disabled:opacity-50 disabled:cursor-not-allowed disabled:no-underline"
                      >
                        {otpCooldown > 0 ? `Resend code in ${otpCooldown}s` : 'Resend code'}
                      </button>
                    </div>
                  </form>
                )
              ) : (
                <form onSubmit={handleSubmit} className="flex flex-col gap-5">
                  {mode === 'register' && (
                    <>
                      <div className="flex flex-col gap-2">
                        <span className="font-label text-label-md text-on-surface">Account Type</span>
                        <div className="grid grid-cols-2 gap-3">
                          <button
                            type="button"
                            onClick={() => setRole('CUSTOMER')}
                            className={`rounded border px-3.5 py-3 text-left transition-[transform,background-color,border-color,color,box-shadow] ease-ios-micro duration-state-change active:scale-[0.97] ${
                              role === 'CUSTOMER'
                                ? 'bg-primary-container border-primary text-on-primary-container shadow-sm'
                                : 'bg-bg-secondary/70 border-white/10 text-on-surface-variant hover:text-on-surface hover:border-white/20'
                            }`}
                          >
                            <span className="block font-label text-label-md">Customer</span>
                            <span className="block font-body text-body-sm opacity-80">Book movie tickets</span>
                          </button>
                          <button
                            type="button"
                            onClick={() => setRole('PARTNER')}
                            className={`rounded border px-3.5 py-3 text-left transition-[transform,background-color,border-color,color,box-shadow] ease-ios-micro duration-state-change active:scale-[0.97] ${
                              role === 'PARTNER'
                                ? 'bg-primary-container border-primary text-on-primary-container shadow-sm'
                                : 'bg-bg-secondary/70 border-white/10 text-on-surface-variant hover:text-on-surface hover:border-white/20'
                            }`}
                          >
                            <span className="block font-label text-label-md">Partner</span>
                            <span className="block font-body text-body-sm opacity-80">Manage theatres & shows</span>
                          </button>
                        </div>
                      </div>

                      <Input
                        label="Full Name"
                        name="name"
                        autoComplete="name"
                        icon="person"
                        type="text"
                        required
                        value={name}
                        onChange={(e) => setName(e.target.value)}
                        placeholder="Aarav Mehta"
                      />
                    </>
                  )}

                  <Input
                    label="Email"
                    name="email"
                    autoComplete="email"
                    icon="mail"
                    type="email"
                    required
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="aarav@cinebook.in"
                  />

                  <Input
                    label="Password"
                    name="password"
                    autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
                    icon="lock"
                    type="password"
                    allowTogglePassword
                    required
                    minLength={mode === 'register' ? 8 : 1}
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder={mode === 'register' ? 'Minimum 8 characters' : 'Enter your password'}
                  />

                  <Button type="submit" loading={loading} size="lg" className="w-full mt-1">
                    {loading
                      ? 'Please wait...'
                      : mode === 'login'
                      ? 'Sign In to CineBook'
                      : role === 'PARTNER'
                      ? 'Create Partner Account'
                      : 'Create Customer Account'}
                  </Button>
                </form>
              )}
            </motion.div>
          </AnimatePresence>

          {/* Google Sign-In works for both new and returning users across all tabs */}
          <div className="flex flex-col gap-4 pt-1">
            <div className="flex items-center gap-3">
              <div className="h-px flex-1 bg-white/10" />
              <span className="font-label text-label-sm uppercase tracking-wider text-on-surface-variant">
                or continue with
              </span>
              <div className="h-px flex-1 bg-white/10" />
            </div>

            {hasGoogleClientId ? (
              <div className="flex flex-col items-center gap-2">
                <div className={googleLoading ? 'opacity-60 pointer-events-none' : ''}>
                  <GoogleLogin
                    onSuccess={handleGoogleSuccess}
                    onError={() =>
                      setError('Google sign-in was cancelled or failed. Please try again.')
                    }
                    theme="filled_black"
                    shape="rectangular"
                    size="large"
                    text="continue_with"
                  />
                </div>
                {googleLoading && (
                  <span className="font-body text-body-sm text-on-surface-variant">
                    Signing you in with Google...
                  </span>
                )}
              </div>
            ) : (
              <p className="text-center font-body text-body-sm text-on-surface-variant">
                Google Sign-In is disabled until <code className="font-mono text-cyan">VITE_GOOGLE_CLIENT_ID</code> is set in <code className="font-mono text-on-surface">frontend/.env</code>.
              </p>
            )}
          </div>
        </GlassCard>
      </div>
    </main>
  );
}
