import { create } from 'zustand';

export interface LiveOddEntry {
    value: number;
    dir: 'up' | 'down' | null;
    ts: number;
}

export interface CrashPlayer {
    id: string;
    name: string;
    stake: number;
    auto_target?: number;
    cashed_out: boolean;
    cashout_at?: number;
    profit?: number;
}

export interface CrashHistoryItem {
    round: number;
    crash_point: number;
}

// Mutable ref outside React state so 60fps requestAnimationFrame ticks never trigger React re-renders
export const crashLiveRef = {
    round: 43,
    status: 'WAITING' as 'WAITING' | 'RUNNING' | 'CRASHED',
    multiplier: 1.0,
    countdown: 3.0,
    crashPoint: 0,
    lastTickAt: performance.now(),
    roundStartAt: performance.now()
};

interface LiveStoreState {
    connected: boolean;
    oddsByKey: Record<string, LiveOddEntry>;
    crashStatus: 'WAITING' | 'RUNNING' | 'CRASHED';
    crashRound: number;
    crashCountdown: number;
    crashPoint: number;
    crashHistory: CrashHistoryItem[];
    crashPlayers: CrashPlayer[];
    connect: () => void;
    sendWS: (payload: any) => void;
}

let wsInstance: WebSocket | null = null;
let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
const flashTimers: Record<string, ReturnType<typeof setTimeout>> = {};

const getWSUrl = () => {
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    return `${proto}//${window.location.host}/ws`;
};

export const useLiveStore = create<LiveStoreState>((set, get) => ({
    connected: false,
    oddsByKey: {},
    crashStatus: 'WAITING',
    crashRound: 43,
    crashCountdown: 3.0,
    crashPoint: 0,
    crashHistory: [
        { round: 42, crash_point: 2.45 },
        { round: 41, crash_point: 3.52 },
        { round: 40, crash_point: 1.23 },
        { round: 39, crash_point: 8.45 },
        { round: 38, crash_point: 2.10 }
    ],
    crashPlayers: [],

    sendWS: (payload: any) => {
        if (wsInstance && wsInstance.readyState === WebSocket.OPEN) {
            wsInstance.send(JSON.stringify(payload));
        }
    },

    connect: () => {
        if (wsInstance && (wsInstance.readyState === WebSocket.OPEN || wsInstance.readyState === WebSocket.CONNECTING)) {
            return;
        }

        try {
            const ws = new WebSocket(getWSUrl());
            wsInstance = ws;

            ws.onopen = () => {
                set({ connected: true });
            };

            ws.onclose = () => {
                set({ connected: false });
                wsInstance = null;
                if (reconnectTimer) clearTimeout(reconnectTimer);
                reconnectTimer = setTimeout(() => {
                    get().connect();
                }, 2000);
            };

            ws.onerror = () => {
                ws.close();
            };

            ws.onmessage = (evt) => {
                try {
                    const msg = JSON.parse(evt.data);
                    if (msg.type === 'crash_tick') {
                        const prevStatus = crashLiveRef.status;
                        const prevRound = crashLiveRef.round;

                        crashLiveRef.round = msg.round ?? crashLiveRef.round;
                        crashLiveRef.status = msg.status ?? crashLiveRef.status;
                        crashLiveRef.multiplier = Number(msg.multiplier ?? 1.0);
                        crashLiveRef.countdown = Number(msg.countdown ?? 0);
                        crashLiveRef.crashPoint = Number(msg.crash_point ?? 0);
                        crashLiveRef.lastTickAt = performance.now();
                        if (msg.status === 'RUNNING' && prevStatus !== 'RUNNING') {
                            crashLiveRef.roundStartAt = performance.now();
                        }

                        // Only trigger React state updates on phase/round/history/players changes (NOT on 100ms multiplier ticks)
                        const nextPartial: Partial<LiveStoreState> = {};
                        let shouldSet = false;

                        if (msg.status && msg.status !== prevStatus) {
                            nextPartial.crashStatus = msg.status;
                            nextPartial.crashPoint = Number(msg.crash_point ?? 0);
                            shouldSet = true;
                        }
                        if (msg.round && msg.round !== prevRound) {
                            nextPartial.crashRound = msg.round;
                            shouldSet = true;
                        }
                        if (msg.status === 'WAITING') {
                            nextPartial.crashCountdown = Number(msg.countdown ?? 0);
                            shouldSet = true;
                        }
                        if (Array.isArray(msg.history)) {
                            nextPartial.crashHistory = msg.history;
                            shouldSet = true;
                        }
                        if (Array.isArray(msg.players)) {
                            nextPartial.crashPlayers = msg.players;
                            shouldSet = true;
                        }
                        if (shouldSet) {
                            set(nextPartial);
                        }
                    } else if (msg.type === 'odds_update' && msg.data) {
                        const ev = msg.data;
                        const eventId = ev.event_id;
                        const oddsObj = typeof ev.odds === 'string' ? JSON.parse(ev.odds) : ev.odds;
                        if (!eventId || !oddsObj) return;

                        const currentMap = get().oddsByKey;
                        const updates: Record<string, LiveOddEntry> = {};
                        const now = Date.now();

                        for (const [marketKey, marketVal] of Object.entries(oddsObj)) {
                            if (!marketVal || typeof marketVal !== 'object') continue;
                            for (const field of ['home_od', 'draw_od', 'away_od', 'over_od', 'under_od']) {
                                const rawVal = (marketVal as any)[field];
                                if (rawVal === undefined || rawVal === '-' || rawVal === '') continue;
                                const numVal = Number(rawVal);
                                if (!Number.isFinite(numVal) || numVal <= 1.0) continue;

                                const key = `${eventId}:${marketKey}:${field}`;
                                const prev = currentMap[key];
                                if (!prev) {
                                    updates[key] = { value: numVal, dir: null, ts: now };
                                } else if (Math.abs(prev.value - numVal) > 0.001) {
                                    const dir: 'up' | 'down' = numVal > prev.value ? 'up' : 'down';
                                    updates[key] = { value: numVal, dir, ts: now };

                                    if (flashTimers[key]) clearTimeout(flashTimers[key]);
                                    flashTimers[key] = setTimeout(() => {
                                        set((state) => {
                                            const entry = state.oddsByKey[key];
                                            if (!entry || entry.dir === null) return state;
                                            return {
                                                oddsByKey: {
                                                    ...state.oddsByKey,
                                                    [key]: { ...entry, dir: null }
                                                }
                                            };
                                        });
                                    }, 2000);
                                }
                            }
                        }

                        if (Object.keys(updates).length > 0) {
                            set((state) => ({
                                oddsByKey: { ...state.oddsByKey, ...updates }
                            }));
                        }
                    }
                } catch {
                    // ignore malformed ws frame
                }
            };
        } catch {
            // ignore ws init error
        }
    }
}));

// Auto-connect singleton when store module loads in browser
if (typeof window !== 'undefined') {
    useLiveStore.getState().connect();
}
