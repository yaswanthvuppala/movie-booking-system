import { useEffect, useState } from 'react';
import { getProfile, updateProfile } from '../api/client';
import { useAuth } from '../context/AuthContext';
import StatusBadge from '../components/StatusBadge';

export default function ProfilePage() {
  const { user, updateUser } = useAuth();

  const [profile, setProfile] = useState(user);
  const [name, setName] = useState(user?.name || '');
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState({ type: '', text: '' });

  useEffect(() => {
    let active = true;
    getProfile()
      .then((res) => {
        if (!active || !res.user) return;
        setProfile(res.user);
        setName(res.user.name || '');
        updateUser(res.user);
      })
      .catch((err) => {
        if (active) setMessage({ type: 'error', text: err.message });
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => { active = false; };
  }, []);

  async function handleSave(e) {
    e.preventDefault();
    setMessage({ type: '', text: '' });
    setSaving(true);
    try {
      const payload = { name };
      if (newPassword) {
        payload.current_password = currentPassword;
        payload.new_password = newPassword;
      }
      const res = await updateProfile(payload);
      setProfile(res.user);
      updateUser(res.user);
      setCurrentPassword('');
      setNewPassword('');
      setMessage({ type: 'success', text: 'Profile updated successfully.' });
    } catch (err) {
      setMessage({ type: 'error', text: err.message });
    } finally {
      setSaving(false);
    }
  }

  const initials = (profile?.name || 'U')
    .split(' ')
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0].toUpperCase())
    .join('');

  return (
    <main className="flex-1 max-w-3xl w-full mx-auto px-4 sm:px-6 py-8 flex flex-col gap-6">
      <div>
        <h1 className="font-headline text-headline-lg text-on-surface">My Profile</h1>
        <p className="font-body text-body-md text-on-surface-variant">
          Manage your CineBook account details and password.
        </p>
      </div>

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

      {loading && !profile ? (
        <div className="h-56 cb-card animate-pulse" />
      ) : (
        <>
          <section className="cb-card p-6 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
            <div className="flex items-center gap-4">
              <span className="w-14 h-14 rounded-full bg-primary-container border border-primary/40 text-on-primary-container flex items-center justify-center font-headline text-headline-md shrink-0">
                {initials}
              </span>
              <div className="flex flex-col gap-1">
                <div className="flex flex-wrap items-center gap-2.5">
                  <h2 className="font-headline text-title-lg text-on-surface">{profile?.name}</h2>
                  {profile?.role && <StatusBadge value={profile.role} />}
                </div>
                <p className="font-body text-body-md text-on-surface-variant">{profile?.email}</p>
              </div>
            </div>
            {profile?.created_at && (
              <div className="text-left sm:text-right">
                <span className="block font-label text-label-sm text-on-surface-variant uppercase">Member Since</span>
                <span className="font-body text-body-md text-on-surface tabular-nums">
                  {new Date(profile.created_at).toLocaleDateString()}
                </span>
              </div>
            )}
          </section>

          <form onSubmit={handleSave} className="cb-card p-6 flex flex-col gap-5">
            <h2 className="font-headline text-title-lg text-on-surface">Account Settings</h2>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
              <label className="flex flex-col gap-1.5">
                <span className="font-label text-label-md text-on-surface">Display Name</span>
                <input
                  type="text"
                  required
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className="cb-input"
                />
              </label>

              <label className="flex flex-col gap-1.5">
                <span className="font-label text-label-md text-on-surface">Email</span>
                <input
                  type="email"
                  disabled
                  value={profile?.email || ''}
                  className="cb-input opacity-60 cursor-not-allowed"
                />
              </label>
            </div>

            <div className="border-t border-outline-variant pt-5 flex flex-col gap-4">
              <h3 className="font-label text-label-lg text-on-surface">Change Password (optional)</h3>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">Current Password</span>
                  <input
                    type="password"
                    value={currentPassword}
                    onChange={(e) => setCurrentPassword(e.target.value)}
                    placeholder="Required to change password"
                    className="cb-input"
                  />
                </label>

                <label className="flex flex-col gap-1.5">
                  <span className="font-label text-label-md text-on-surface">New Password</span>
                  <input
                    type="password"
                    minLength={newPassword ? 8 : undefined}
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                    placeholder="Minimum 8 characters"
                    className="cb-input"
                  />
                </label>
              </div>
            </div>

            <div className="flex justify-end">
              <button type="submit" disabled={saving} className="cb-btn-primary">
                {saving ? 'Saving...' : 'Save Changes'}
              </button>
            </div>
          </form>
        </>
      )}
    </main>
  );
}
