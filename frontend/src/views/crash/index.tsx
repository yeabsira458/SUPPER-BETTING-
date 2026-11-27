import React, { useState, useEffect, useRef } from 'react';
import {
    Box,
    Button,
    Card,
    CardContent,
    Chip,
    Grid,
    InputAdornment,
    OutlinedInput,
    Stack,
    Typography,
    useTheme
} from '@mui/material';
import Axios from 'utils/axios';
import { useDispatch, useSelector } from 'store';
import { UpdateBalance } from 'store/reducers/auth';
import snackbar from 'utils/snackbar';

interface GameHistory {
    round: number;
    crash_point: number;
}

const CrashGame = () => {
    const theme = useTheme();
    const dispatch = useDispatch();
    const { isLoggedIn, balance } = useSelector((state) => state.auth);

    const [stake, setStake] = useState<string>('10');
    const [autoCashout, setAutoCashout] = useState<string>('2.00');
    const [multiplier, setMultiplier] = useState<number>(1.0);
    const [gameState, setGameState] = useState<'IDLE' | 'RUNNING' | 'CRASHED'>('IDLE');
    const [roundNumber, setRoundNumber] = useState<number>(42);
    const [history, setHistory] = useState<GameHistory[]>([
        { round: 41, crash_point: 3.52 },
        { round: 40, crash_point: 1.23 },
        { round: 39, crash_point: 8.45 },
        { round: 38, crash_point: 2.10 },
        { round: 37, crash_point: 1.05 }
    ]);
    const [hasBet, setHasBet] = useState<boolean>(false);
    const [cashedOut, setCashedOut] = useState<boolean>(false);

    const animationRef = useRef<number | null>(null);
    const startTimeRef = useRef<number>(0);
    const targetCrashRef = useRef<number>(2.45);

    // Load initial game history from Go API Gateway
    useEffect(() => {
        Axios.get('/api/v1/games/crash/history')
            .then(({ data }) => {
                if (data && Array.isArray(data.games)) {
                    setHistory(data.games);
                }
            })
            .catch(() => {});

        Axios.get('/api/v1/games/crash/current')
            .then(({ data }) => {
                if (data && data.round_number) {
                    setRoundNumber(data.round_number);
                }
            })
            .catch(() => {});
    }, []);

    // Simulated high-concurrency game loop with realistic exponential rise
    const startNewRound = () => {
        setGameState('RUNNING');
        setCashedOut(false);
        const randomCrash = parseFloat((1.1 + Math.random() * Math.random() * 15).toFixed(2));
        targetCrashRef.current = randomCrash;
        startTimeRef.current = performance.now();

        const step = (now: number) => {
            const elapsedSeconds = (now - startTimeRef.current) / 1000;
            // Exponential curve: 1.0 * e^(0.06 * elapsed^1.4)
            const current = 1.0 + Math.pow(elapsedSeconds * 0.45, 1.8);

            if (current >= targetCrashRef.current) {
                setMultiplier(targetCrashRef.current);
                setGameState('CRASHED');
                setHasBet(false);
                setHistory((prev) => [
                    { round: roundNumber, crash_point: targetCrashRef.current },
                    ...prev.slice(0, 9)
                ]);
                setRoundNumber((r) => r + 1);
            } else {
                setMultiplier(parseFloat(current.toFixed(2)));
                // Check auto-cashout
                const autoTarget = parseFloat(autoCashout);
                if (hasBet && !cashedOut && autoTarget > 1.0 && current >= autoTarget) {
                    handleCashOut(autoTarget);
                }
                animationRef.current = requestAnimationFrame(step);
            }
        };

        animationRef.current = requestAnimationFrame(step);
    };

    const handlePlaceBet = () => {
        const betAmt = parseFloat(stake);
        if (isNaN(betAmt) || betAmt <= 0) {
            snackbar(<>Please enter a valid bet amount</>);
            return;
        }
        if (betAmt > balance) {
            snackbar(<>Insufficient balance</>);
            return;
        }

        dispatch(UpdateBalance(balance - betAmt));
        setHasBet(true);
        setCashedOut(false);
        snackbar(<>Bet placed for Round #{roundNumber}: ${betAmt.toFixed(2)}</>);

        if (gameState !== 'RUNNING') {
            startNewRound();
        }
    };

    const handleCashOut = (cashoutMultiplier?: number) => {
        if (!hasBet || cashedOut || gameState !== 'RUNNING') return;
        const mult = cashoutMultiplier || multiplier;
        const winAmount = parseFloat(stake) * mult;
        dispatch(UpdateBalance(balance + winAmount));
        setCashedOut(true);
        setHasBet(false);
        snackbar(
            <>
                🎉 Cashed Out at <strong>{mult.toFixed(2)}x</strong>! Won <strong>${winAmount.toFixed(2)}</strong>
            </>
        );
    };

    useEffect(() => {
        return () => {
            if (animationRef.current) cancelAnimationFrame(animationRef.current);
        };
    }, []);

    return (
        <Box sx={{ p: { xs: 1, md: 3 }, maxWidth: 1280, mx: 'auto' }}>
            {/* Top Multiplier History Bar */}
            <Stack direction="row" spacing={1} sx={{ overflowX: 'auto', py: 1, mb: 2 }}>
                <Typography variant="body2" sx={{ color: 'var(--text-secondary)', alignSelf: 'center', mr: 1, whiteSpace: 'nowrap' }}>
                    Past Rounds:
                </Typography>
                {history.map((h, i) => (
                    <Chip
                        key={i}
                        size="small"
                        label={`${h.crash_point.toFixed(2)}x`}
                        sx={{
                            fontWeight: 700,
                            fontVariantNumeric: 'tabular-nums',
                            bgcolor: h.crash_point >= 2.0 ? 'rgba(34, 197, 94, 0.15)' : 'rgba(239, 68, 68, 0.15)',
                            color: h.crash_point >= 2.0 ? 'var(--odds-drift-up)' : 'var(--odds-drift-down)',
                            border: `1px solid ${h.crash_point >= 2.0 ? 'rgba(34, 197, 94, 0.3)' : 'rgba(239, 68, 68, 0.3)'}`
                        }}
                    />
                ))}
            </Stack>

            <Grid container spacing={3}>
                {/* Visual Canvas Display */}
                <Grid item xs={12} md={8}>
                    <Card
                        sx={{
                            height: 480,
                            display: 'flex',
                            flexDirection: 'column',
                            alignItems: 'center',
                            justifyContent: 'center',
                            position: 'relative',
                            bgcolor: 'var(--surface-card)',
                            border: '1px solid var(--border-subtle)',
                            borderRadius: '12px',
                            overflow: 'hidden'
                        }}
                    >
                        {/* Background Grid Lines */}
                        <Box
                            sx={{
                                position: 'absolute',
                                inset: 0,
                                opacity: 0.05,
                                backgroundImage: `linear-gradient(var(--border-subtle) 1px, transparent 1px), linear-gradient(90deg, var(--border-subtle) 1px, transparent 1px)`,
                                backgroundSize: '40px 40px'
                            }}
                        />

                        {/* Central Multiplier Indicator */}
                        <Stack spacing={1} alignItems="center" sx={{ zIndex: 1 }}>
                            <Typography
                                sx={{
                                    fontSize: { xs: '3.5rem', sm: '5.5rem' },
                                    fontWeight: 900,
                                    lineHeight: 1,
                                    fontVariantNumeric: 'tabular-nums',
                                    color:
                                        gameState === 'CRASHED'
                                            ? 'var(--odds-drift-down)'
                                            : gameState === 'RUNNING'
                                            ? 'var(--brand-primary)'
                                            : 'var(--text-primary)',
                                    textShadow:
                                        gameState === 'RUNNING'
                                            ? '0 0 30px rgba(0, 230, 118, 0.4)'
                                            : gameState === 'CRASHED'
                                            ? '0 0 30px rgba(239, 68, 68, 0.4)'
                                            : 'none',
                                    transition: 'color 0.1s ease'
                                }}
                            >
                                {multiplier.toFixed(2)}x
                            </Typography>
                            <Typography
                                variant="subtitle1"
                                sx={{
                                    fontWeight: 700,
                                    letterSpacing: '0.1em',
                                    textTransform: 'uppercase',
                                    color:
                                        gameState === 'CRASHED'
                                            ? 'var(--odds-drift-down)'
                                            : gameState === 'RUNNING'
                                            ? 'var(--text-secondary)'
                                            : 'var(--brand-primary)'
                                }}
                            >
                                {gameState === 'CRASHED' ? 'CRASHED' : gameState === 'RUNNING' ? `ROUND #${roundNumber}` : 'READY TO LAUNCH'}
                            </Typography>
                        </Stack>
                    </Card>
                </Grid>

                {/* Bet Control Drawer */}
                <Grid item xs={12} md={4}>
                    <Card
                        sx={{
                            height: 480,
                            p: 3,
                            display: 'flex',
                            flexDirection: 'column',
                            justifyContent: 'space-between',
                            bgcolor: 'var(--surface-card)',
                            border: '1px solid var(--border-subtle)',
                            borderRadius: '12px'
                        }}
                    >
                        <Stack spacing={2.5}>
                            <Typography variant="h6" sx={{ fontWeight: 700, color: 'var(--text-primary)' }}>
                                Crash Controls
                            </Typography>

                            {/* Stake Input */}
                            <Stack spacing={1}>
                                <Typography variant="caption" sx={{ color: 'var(--text-secondary)', fontWeight: 600 }}>
                                    BET AMOUNT
                                </Typography>
                                <OutlinedInput
                                    value={stake}
                                    onChange={(e) => setStake(e.target.value)}
                                    disabled={hasBet && gameState === 'RUNNING'}
                                    startAdornment={<InputAdornment position="start">$</InputAdornment>}
                                    sx={{
                                        bgcolor: 'var(--surface-hover)',
                                        borderRadius: '8px',
                                        '& input': { fontVariantNumeric: 'tabular-nums', fontWeight: 700 }
                                    }}
                                />
                                <Stack direction="row" spacing={1}>
                                    {['5', '10', '25', '50'].map((amt) => (
                                        <Button
                                            key={amt}
                                            size="small"
                                            onClick={() => setStake(amt)}
                                            disabled={hasBet && gameState === 'RUNNING'}
                                            sx={{
                                                flex: 1,
                                                bgcolor: 'var(--surface-hover)',
                                                color: 'var(--text-primary)',
                                                border: '1px solid var(--border-subtle)',
                                                borderRadius: '6px',
                                                fontSize: '11px',
                                                fontWeight: 700
                                            }}
                                        >
                                            ${amt}
                                        </Button>
                                    ))}
                                </Stack>
                            </Stack>

                            {/* Auto Cashout Input */}
                            <Stack spacing={1}>
                                <Typography variant="caption" sx={{ color: 'var(--text-secondary)', fontWeight: 600 }}>
                                    AUTO CASHOUT (MULTIPLIER)
                                </Typography>
                                <OutlinedInput
                                    value={autoCashout}
                                    onChange={(e) => setAutoCashout(e.target.value)}
                                    disabled={hasBet && gameState === 'RUNNING'}
                                    endAdornment={<InputAdornment position="end">x</InputAdornment>}
                                    sx={{
                                        bgcolor: 'var(--surface-hover)',
                                        borderRadius: '8px',
                                        '& input': { fontVariantNumeric: 'tabular-nums', fontWeight: 700 }
                                    }}
                                />
                            </Stack>
                        </Stack>

                        {/* Action CTA Button */}
                        <Box sx={{ mt: 3 }}>
                            {hasBet && gameState === 'RUNNING' && !cashedOut ? (
                                <Button
                                    fullWidth
                                    variant="contained"
                                    onClick={() => handleCashOut()}
                                    sx={{
                                        py: 1.8,
                                        fontSize: '16px',
                                        fontWeight: 800,
                                        bgcolor: 'var(--brand-primary)',
                                        color: '#0B0E14',
                                        borderRadius: '8px',
                                        boxShadow: '0 0 20px rgba(0, 230, 118, 0.4)',
                                        '&:hover': { bgcolor: '#00c853' }
                                    }}
                                >
                                    CASH OUT ${(parseFloat(stake || '0') * multiplier).toFixed(2)}
                                </Button>
                            ) : (
                                <Button
                                    fullWidth
                                    variant="contained"
                                    onClick={handlePlaceBet}
                                    disabled={gameState === 'RUNNING' && hasBet}
                                    sx={{
                                        py: 1.8,
                                        fontSize: '16px',
                                        fontWeight: 800,
                                        bgcolor: 'var(--brand-primary)',
                                        color: '#0B0E14',
                                        borderRadius: '8px',
                                        boxShadow: '0 0 20px rgba(0, 230, 118, 0.3)',
                                        '&:hover': { bgcolor: '#00c853' }
                                    }}
                                >
                                    PLACE BET
                                </Button>
                            )}
                        </Box>
                    </Card>
                </Grid>
            </Grid>
        </Box>
    );
};

export default CrashGame;
