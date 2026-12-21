// Simple fetch helper that attaches the saved JWT token and parses JSON responses.
async function request(path, options = {}) {
  const token = localStorage.getItem('cinebook_token');
  const isFormData = options.body instanceof FormData;

  const headers = {
    ...(isFormData ? {} : { 'Content-Type': 'application/json' }),
    ...(options.headers || {}),
  };
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }

  const res = await fetch(path, {
    ...options,
    headers,
  });

  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || `Request failed (${res.status})`);
    err.status = res.status;
    err.retryAfter = Number(res.headers.get('Retry-After')) || 0;
    throw err;
  }

  return data;
}

// Auth
export const loginUser = (email, password) =>
  request('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  });

export const registerUser = (name, email, password, role = 'CUSTOMER') =>
  request('/api/v1/auth/register', {
    method: 'POST',
    body: JSON.stringify({ name, email, password, role }),
  });

export const googleLogin = (idToken) =>
  request('/api/v1/auth/google', {
    method: 'POST',
    body: JSON.stringify({ id_token: idToken }),
  });

export const sendEmailOTP = (email) =>
  request('/api/v1/auth/otp/send', {
    method: 'POST',
    body: JSON.stringify({ email }),
  });

export const verifyEmailOTP = (email, code) =>
  request('/api/v1/auth/otp/verify', {
    method: 'POST',
    body: JSON.stringify({ email, code }),
  });

export const getProfile = () => request('/api/v1/profile');

export const updateProfile = (payload) =>
  request('/api/v1/profile', {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });

// Public Browsing
export const getCities = () => request('/api/v1/cities');
export const getMovies = (city = '') => {
  const query = city && city !== 'All' ? `?city=${encodeURIComponent(city)}` : '';
  return request(`/api/v1/movies${query}`);
};

export const getMovieShows = (movieId, city = '') => {
  const query = city && city !== 'All' ? `?city=${encodeURIComponent(city)}` : '';
  return request(`/api/v1/movies/${movieId}/shows${query}`);
};

export const getShowSeats = (showId) => request(`/api/v1/shows/${showId}/seats`);

// Customer Bookings
export const getMyBookings = () => request('/api/v1/bookings');

export const getBookingById = (bookingId) => request(`/api/v1/bookings/${bookingId}`);

export const createBooking = (showId, seatIds) =>
  request('/api/v1/bookings', {
    method: 'POST',
    body: JSON.stringify({ show_id: showId, seat_ids: seatIds }),
  });

export const confirmBooking = (bookingId) =>
  request(`/api/v1/bookings/${bookingId}/confirm`, {
    method: 'POST',
  });

export const initiatePayment = (bookingId, idempotencyKey) =>
  request(`/api/v1/bookings/${bookingId}/payment`, {
    method: 'POST',
    headers: {
      'Idempotency-Key': idempotencyKey,
    },
  });

export const verifyRazorpayPayment = (payload) =>
  request('/api/v1/payments/verify', {
    method: 'POST',
    body: JSON.stringify(payload),
  });

export const cancelBooking = (bookingId) =>
  request(`/api/v1/bookings/${bookingId}`, {
    method: 'DELETE',
  });

// Partner Portal
export const getPartnerTheatres = () => request('/api/v1/partner/theatres');

export const createPartnerTheatre = (payload) =>
  request('/api/v1/partner/theatres', {
    method: 'POST',
    body: JSON.stringify(payload),
  });

export const createPartnerScreen = (payload) =>
  request('/api/v1/partner/screens', {
    method: 'POST',
    body: JSON.stringify(payload),
  });

export const createPartnerShow = (payload) =>
  request('/api/v1/partner/shows', {
    method: 'POST',
    body: JSON.stringify(payload),
  });

// Platform Admin
export const getAdminTheatres = () => request('/api/v1/admin/theatres');

export const createAdminCity = (name) =>
  request('/api/v1/admin/cities', {
    method: 'POST',
    body: JSON.stringify({ name }),
  });

export const updateTheatreStatus = (theatreId, status) =>
  request(`/api/v1/admin/theatres/${theatreId}/status`, {
    method: 'PATCH',
    body: JSON.stringify({ status }),
  });

export const createAdminMovie = (payload) =>
  request('/api/v1/admin/movies', {
    method: 'POST',
    body: JSON.stringify(payload),
  });

export const uploadMoviePoster = (movieId, file) => {
  const formData = new FormData();
  formData.append('poster', file);
  return request(`/api/v1/admin/movies/${movieId}/poster`, {
    method: 'POST',
    body: formData,
  });
};
