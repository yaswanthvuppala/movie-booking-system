import { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { getCities } from '../api/client';

const AuthContext = createContext(null);

const FALLBACK_CITIES = ['Bangalore', 'Mumbai', 'Delhi', 'Hyderabad'];

export function AuthProvider({ children }) {
  const [user, setUser] = useState(() => {
    const saved = localStorage.getItem('cinebook_user');
    return saved ? JSON.parse(saved) : null;
  });

  const [token, setToken] = useState(() => localStorage.getItem('cinebook_token') || '');
  const [city, setCity] = useState(() => localStorage.getItem('cinebook_city') || 'All');
  const [cities, setCities] = useState(FALLBACK_CITIES);

  const refreshCities = useCallback(async () => {
    try {
      const res = await getCities();
      const names = (res.cities || []).map((c) => c.name).filter(Boolean);
      if (names.length > 0) {
        setCities(names);
      }
    } catch (_) {
      // Keep fallback/current list if API is unreachable.
    }
  }, []);

  useEffect(() => {
    refreshCities();
  }, [refreshCities]);

  function saveAuth(authData) {
    localStorage.setItem('cinebook_token', authData.token);
    localStorage.setItem('cinebook_user', JSON.stringify(authData.user));
    setToken(authData.token);
    setUser(authData.user);
  }

  function updateUser(nextUser) {
    localStorage.setItem('cinebook_user', JSON.stringify(nextUser));
    setUser(nextUser);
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
    <AuthContext.Provider
      value={{
        user,
        token,
        city,
        cities,
        setCity: updateCity,
        refreshCities,
        saveAuth,
        updateUser,
        logout,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  return useContext(AuthContext);
}
