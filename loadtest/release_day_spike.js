import http from 'k6/http';
import { check, sleep } from 'k6';
import { SharedArray } from 'k6/data';
import { Counter, Rate } from 'k6/metrics';
import exec from 'k6/execution';

const BASE_URL = __ENV.BASE_URL || 'http://127.0.0.1:8080';
const BROWSE_SLEEP_SEC = Number(__ENV.BROWSE_SLEEP_SEC || 0.1);
const BOOK_VUS = Number(__ENV.BOOK_VUS || 300);

const seedMeta = JSON.parse(open('./tokens.json'));
const SHOW_ID = __ENV.SHOW_ID || seedMeta.show_id;
const SEAT_IDS = seedMeta.seat_ids || [];
const TOKENS = new SharedArray('customer_tokens', function () {
  return Array.isArray(seedMeta) ? seedMeta : seedMeta.tokens || [];
});

const browseExpected = http.expectedStatuses(200);
const bookingExpected = http.expectedStatuses(201, 409);

const bookingCreated = new Counter('booking_created');
const bookingConflict = new Counter('booking_conflict');
const booking5xxRate = new Rate('booking_5xx_rate');
const bookingUnexpectedStatusRate = new Rate('booking_unexpected_status_rate');

export const options = {
  scenarios: {
    browse: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: '3s', target: 200 },
        { duration: '25s', target: 200 },
        { duration: '2s', target: 0 },
      ],
      gracefulRampDown: '2s',
      exec: 'browseSeats',
    },
    book_spike: {
      executor: 'shared-iterations',
      vus: BOOK_VUS,
      iterations: TOKENS.length,
      maxDuration: '60s',
      exec: 'attemptBooking',
    },
  },
  thresholds: {
    'http_req_duration{scenario:browse}': ['p(95)<50'],
    booking_5xx_rate: ['rate==0'],
    booking_unexpected_status_rate: ['rate==0'],
    checks: ['rate==1'],
  },
};

export function setup() {
  if (!SHOW_ID) {
    throw new Error('Missing show_id in loadtest/tokens.json (or SHOW_ID env var). Run: go run ./scripts/seed_loadtest.go');
  }
  if (SEAT_IDS.length === 0) {
    throw new Error('Missing seat_ids in loadtest/tokens.json. Run: go run ./scripts/seed_loadtest.go');
  }
  if (TOKENS.length === 0) {
    throw new Error('Missing tokens in loadtest/tokens.json. Run: go run ./scripts/seed_loadtest.go');
  }
  return { showId: SHOW_ID };
}

export function browseSeats(data) {
  const res = http.get(`${BASE_URL}/api/v1/shows/${data.showId}/seats`, {
    responseCallback: browseExpected,
    tags: { endpoint: 'show_seats' },
  });

  check(res, {
    'browse status is 200': (r) => r.status === 200,
  });

  if (BROWSE_SLEEP_SEC > 0) {
    sleep(BROWSE_SLEEP_SEC);
  }
}

export function attemptBooking(data) {
  const iter = exec.scenario.iterationInTest;
  const token = TOKENS[iter];
  const seatId = SEAT_IDS[iter % SEAT_IDS.length];

  const payload = JSON.stringify({
    show_id: data.showId,
    seat_ids: [seatId],
  });

  const res = http.post(`${BASE_URL}/api/v1/bookings`, payload, {
    headers: {
      Authorization: `Bearer ${token}`,
      'Content-Type': 'application/json',
    },
    responseCallback: bookingExpected,
    tags: { endpoint: 'create_booking' },
  });

  const is201 = res.status === 201;
  const is409 = res.status === 409;
  const is5xx = res.status >= 500;

  if (is201) bookingCreated.add(1);
  if (is409) bookingConflict.add(1);
  booking5xxRate.add(is5xx);
  bookingUnexpectedStatusRate.add(!is201 && !is409);

  check(res, {
    'booking status is 201 or 409': () => is201 || is409,
    'booking has 0% 5xx server errors': () => !is5xx,
  });
}
