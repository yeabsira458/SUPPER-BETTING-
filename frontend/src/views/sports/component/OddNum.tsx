import { Box, Typography } from '@mui/material';
import * as oddslib from 'oddslib';
import { useSelector } from 'store';
import { useLiveStore } from 'store/useLiveStore';

const OddNum = ({ odd, color, liveKey }: { odd: number; color?: string; liveKey?: string }) => {
    const { user } = useSelector((state) => state.auth);
    // Zustand selector: only this specific odd button re-renders when its liveKey changes
    const liveEntry = useLiveStore((state) => (liveKey ? state.oddsByKey[liveKey] : undefined));
    const displayOdd = liveEntry?.value !== undefined ? liveEntry.value : odd;
    const dir = liveEntry?.dir ?? null;

    const oddFormat = (params: number) => {
        if (user?.oddsformat === undefined || user?.oddsformat === 'decimal') {
            return Number(params).toFixed(2);
        }
        try {
            const number = oddslib.from('decimal', params).to(user.oddsformat);
            if (user.oddsformat === 'moneyline') {
                return Math.floor(number);
            }
            return Number(number).toFixed(2);
        } catch (error) {
            return 0;
        }
    };

    return (
        <Box sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.4 }}>
            {dir === 'up' && (
                <Box
                    component="span"
                    sx={{
                        color: '#22C55E',
                        fontSize: '10px',
                        lineHeight: 1,
                        fontWeight: 900,
                        animation: 'pulse 0.6s ease-in-out infinite alternate'
                    }}
                >
                    ▲
                </Box>
            )}
            {dir === 'down' && (
                <Box
                    component="span"
                    sx={{
                        color: '#EF4444',
                        fontSize: '10px',
                        lineHeight: 1,
                        fontWeight: 900,
                        animation: 'pulse 0.6s ease-in-out infinite alternate'
                    }}
                >
                    ▼
                </Box>
            )}
            <Typography
                className="odd-num tabular-nums"
                color={dir === 'up' ? '#22C55E' : dir === 'down' ? '#EF4444' : color}
                sx={{ fontVariantNumeric: 'tabular-nums', fontWeight: 700, transition: 'color 0.2s ease' }}
            >
                {oddFormat(displayOdd)}
            </Typography>
        </Box>
    );
};

export default OddNum;
