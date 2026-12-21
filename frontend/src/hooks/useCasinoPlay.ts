/**
 * useCasinoPlay — shared hook used by all 9 casino game views.
 *
 * Replaces the old `Axios.post('api/v2/games/turn', ...)` pattern with
 * the new `POST /api/v1/games/{gameId}/play` endpoint that runs
 * server-side provably-fair RNG and debits/credits the PostgreSQL wallet.
 *
 * Returns:
 *   play(params)       — calls the backend and returns PlayResult
 *   verifyRound(id)    — fetches seed reveal for a round (Verify modal)
 *   loading            — true while the request is in-flight
 *   lastResult         — the most recent PlayResult
 */
import { useState, useCallback } from 'react';
import axios from 'utils/axios';
import { useDispatch, useSelector } from 'store';
import { UpdateBalance } from 'store/reducers/auth';

export interface PlayResult {
    round_id: string;
    server_seed_hash: string;
    server_seed: string;
    client_seed: string;
    status: 'WIN' | 'LOSE';
    amount: number;
    profit: number;
    payout: number;
    new_balance: number;
    game_id: string;
    // game-specific
    index?: number;
    roll?: number;
    number?: number;
    target?: number;
    result?: number;
    picked?: number[];
    color?: string[];
}

export interface VerifyResult {
    round_id: string;
    server_seed: string;
    server_seed_hash: string;
    client_seed: string;
    hash_verified: boolean;
}

export interface PlayParams {
    gameId: string;
    amount: number | string;
    client_seed?: string;
    // game-specific
    color?: string;
    mode?: boolean;
    multiplier?: number;
    target?: number;
    difficulty?: string;
    pins?: number;
    selected?: number[];
    bet?: Record<string, number>;
}

export default function useCasinoPlay() {
    const dispatch = useDispatch();
    const { isLoggedIn } = useSelector((s) => s.auth);
    const [loading, setLoading] = useState(false);
    const [lastResult, setLastResult] = useState<PlayResult | null>(null);

    const play = useCallback(async (params: PlayParams): Promise<PlayResult | null> => {
        if (!isLoggedIn) return null;
        setLoading(true);
        try {
            const { gameId, ...rest } = params;
            const { data } = await axios.post<PlayResult>(
                `/api/v1/games/${gameId}/play`,
                rest
            );
            setLastResult(data);
            // Sync wallet balance in Redux store.
            if (typeof data.new_balance === 'number') {
                dispatch(UpdateBalance(data.new_balance));
            }
            return data;
        } catch (err) {
            return null;
        } finally {
            setLoading(false);
        }
    }, [isLoggedIn, dispatch]);

    const verifyRound = useCallback(async (roundId: string): Promise<VerifyResult | null> => {
        try {
            const { data } = await axios.get<VerifyResult>(
                `/api/v1/games/${roundId}/verify`
            );
            return data;
        } catch {
            return null;
        }
    }, []);

    return { play, verifyRound, loading, lastResult };
}
