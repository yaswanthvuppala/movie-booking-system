import { createContext, useContext, useState } from 'react';

const AuthContext = createContext(null);

export function AuthProvider({ children }) {
  const [user, setUser] = useState(() => {
    const saved = localStorage.getItem('cinebook_user');
    return saved ? JSON.parse(saved) : null;
  });

  const [token, setToken] = useState(() => localStorage.getItem('cinebook_token') || '');
  const [city, setCity] = useState(() => localStorage.getItem('cinebook_city') || 'All');

  function saveAuth(authData) {
    localStorage.setItem('cinebook_token', authData.token);
    localStorage.setItem('cinebook_user', JSON.stringify(authData.user));
    setToken(authData.token);
    setUser(authData.user);
  }

  function logout() {
    localStorage.removeItem('cinebook_token');
    localStorage.removeItem('cinebook_user');
    setToken('');
    setUser(null);
  }

  function updateCity(nextCity) {
    localStorage.setItem('cinebook_city', nextCity);
    setCity(nextCity);
  }

  return (
    <AuthContext.Provider value={{ user, token, city, setCity: updateCity, saveAuth, logout }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  return useContext(AuthContext);
}
