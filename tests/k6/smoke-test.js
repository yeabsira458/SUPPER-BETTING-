import http from 'k6/http';
import { check, sleep } from 'k6';
import { Rate } from 'k6/metrics';

export let errorRate = new Rate('errors');

export const options = {
  vus: 10,
  duration: '15s',
  thresholds: {
    http_req_duration: ['p(95)<300'],
    http_req_failed: ['rate<0.05'],
    errors: ['rate<0.05'],
  },
};

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const API_BASE = `${BASE_URL}/api/v1`;

export default function () {
  const headers = { 'Content-Type': 'application/json' };

  // 1. Health check
  const healthRes = http.get(`${BASE_URL}/health`);
  check(healthRes, {
    'health status is 200': (r) => r.status === 200,
    'health duration < 100ms': (r) => r.timings.duration < 100,
  }) || errorRate.add(1);

  // 2. Public Live Odds
  const oddsRes = http.get(`${API_BASE}/odds/live`);
  check(oddsRes, {
    'odds status is 200': (r) => r.status === 200,
    'odds response has matches': (r) => r.json('matches') !== undefined,
  }) || errorRate.add(1);

  // 3. AI Predictions / +EV Line Detection
  const predRes = http.get(`${API_BASE}/predictions/ev`);
  check(predRes, {
    'predictions status is 200': (r) => r.status === 200,
    'predictions has items': (r) => r.json('predictions') !== undefined,
  }) || errorRate.add(1);

  // 4. Virtual Sports Current State
  const virtualRes = http.get(`${API_BASE}/virtuals/current`);
  check(virtualRes, {
    'virtual current status is 200': (r) => r.status === 200,
    'virtual phase present': (r) => r.json('phase') !== undefined,
  }) || errorRate.add(1);

  // 5. Crash Game Current Round State
  const crashRes = http.get(`${API_BASE}/games/crash/current`);
  check(crashRes, {
    'crash game status is 200': (r) => r.status === 200,
  }) || errorRate.add(1);

  // 6. User Auth & Wallet Balance
  const loginPayload = JSON.stringify({
    phone: '+254712345678',
    password: 'password123',
  });
  const loginRes = http.post(`${API_BASE}/auth/login`, loginPayload, { headers });
  check(loginRes, {
    'login status is 200': (r) => r.status === 200,
  }) || errorRate.add(1);

  const token = loginRes.json('token') || loginRes.json('access_token');
  if (token) {
    const authHeaders = {
      'Content-Type': 'application/json',
      'Authorization': `Bearer ${token}`,
      'Idempotency-Key': `smoke-bet-${__VU}-${__ITER}-${Date.now()}`
    };

    // 7. Wallet balance check
    const walletRes = http.get(`${API_BASE}/wallet/balance`, { headers: authHeaders });
    check(walletRes, {
      'wallet status is 200': (r) => r.status === 200,
      'wallet has balance': (r) => r.json('balance') !== undefined,
    }) || errorRate.add(1);

    // 8. Place Bet with Idempotency Key
    const betPayload = JSON.stringify({
      amount: 100,
      event_id: 'match_smoke_001',
      market_type: 'MATCH_WINNER',
      outcome: 'home',
      odds: 2.10,
    });
    const betRes = http.post(`${API_BASE}/bets`, betPayload, { headers: authHeaders });
    check(betRes, {
      'bet status is 201 or 200': (r) => r.status === 201 || r.status === 200,
      'bet response time < 200ms': (r) => r.timings.duration < 200,
    }) || errorRate.add(1);

    // 9. Withdrawal Policy Check (< $200 Auto / >= $200 Compliance Review)
    const withdrawRes = http.post(`${API_BASE}/payments/withdraw`, JSON.stringify({ amount: 250 }), { headers: authHeaders });
    check(withdrawRes, {
      'large withdrawal flags manual review': (r) => r.json('status') === 'MANUAL_REVIEW_REQUIRED',
    }) || errorRate.add(1);
  }

  sleep(0.5);
}
