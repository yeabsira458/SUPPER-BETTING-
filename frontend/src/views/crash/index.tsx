import React, { useState, useEffect, useRef } from 'react';
import {
    Box,
    Button,
    Card,
    CardContent,
    Chip,
    Divider,
    Grid,
    InputAdornment,
    OutlinedInput,
    Stack,
    Typography
} from '@mui/material';
import Axios from 'utils/axios';
import { useDispatch, useSelector } from 'store';
import { UpdateBalance } from 'store/reducers/auth';
import { crashLiveRef, useLiveStore } from 'store/useLiveStore';
import snackbar from 'utils/snackbar';

const CrashGame = () => {
    const dispatch = useDispatch();
    const { balance, user } = useSelector((state) => state.auth);

    const connected = useLiveStore((s) => s.connected);
    const gameState = useLiveStore((s) => s.crashStatus);
    const roundNumber = useLiveStore((s) => s.crashRound);
    const countdown = useLiveStore((s) => s.crashCountdown);
    const crashPoint = useLiveStore((s) => s.crashPoint);
    const history = useLiveStore((s) => s.crashHistory);
    const players = useLiveStore((s) => s.crashPlayers);
    const sendWS = useLiveStore((s) => s.sendWS);

    const [stake, setStake] = useState<string>('10');
    const [autoCashout, setAutoCashout] = useState<string>('2.00');
    const [hasBet, setHasBet] = useState<boolean>(false);
    const [cashedOut, setCashedOut] = useState<boolean>(false);

    // Refs for 60fps Canvas & direct DOM multiplier updates (zero React re-renders during ticks)
    const canvasRef = useRef<HTMLCanvasElement | null>(null);
    const multiplierTextRef = useRef<HTMLDivElement | null>(null);
    const cashoutBtnTextRef = useRef<HTMLSpanElement | null>(null);
    const betStateRef = useRef({ hasBet: false, cashedOut: false, stake: 10, autoTarget: 2.0 });

    useEffect(() => {
        betStateRef.current = {
            hasBet,
            cashedOut,
            stake: parseFloat(stake) || 0,
            autoTarget: parseFloat(autoCashout) || 0
        };
    }, [hasBet, cashedOut, stake, autoCashout]);

    // Reset bet state when a new round enters WAITING
    useEffect(() => {
        if (gameState === 'WAITING') {
            setHasBet(false);
            setCashedOut(false);
        } else if (gameState === 'CRASHED') {
            setHasBet(false);
        }
    }, [gameState, roundNumber]);

    // Load initial game history from Go API Gateway
    useEffect(() => {
        Axios.get('/api/v1/games/crash/history').catch(() => {});
        Axios.get('/api/v1/games/crash/current').catch(() => {});
    }, []);

    const triggerCashOut = (mult: number) => {
        if (!betStateRef.current.hasBet || betStateRef.current.cashedOut || crashLiveRef.status !== 'RUNNING') return;
        betStateRef.current.cashedOut = true;
        setCashedOut(true);
        setHasBet(false);
        const winAmount = betStateRef.current.stake * mult;
        dispatch(UpdateBalance(Number(balance) + winAmount));
        sendWS({
            type: 'crash_cashout',
            name: (user as any)?.full_name || 'You',
            multiplier: Number(mult.toFixed(2))
        });
        snackbar(
            <>
                🎉 Cashed Out at <strong>{mult.toFixed(2)}x</strong>! Won <strong>{winAmount.toFixed(2)} ETB</strong>
            </>
        );
    };

    // 60fps HTML5 Canvas loop driven by requestAnimationFrame + mutable crashLiveRef
    useEffect(() => {
        let rafId = 0;

        const draw = () => {
            const canvas = canvasRef.current;
            if (canvas) {
                const dpr = window.devicePixelRatio || 1;
                const rect = canvas.getBoundingClientRect();
                if (rect.width > 0 && rect.height > 0) {
                    const targetW = Math.floor(rect.width * dpr);
                    const targetH = Math.floor(rect.height * dpr);
                    if (canvas.width !== targetW || canvas.height !== targetH) {
                        canvas.width = targetW;
                        canvas.height = targetH;
                    }

                    const ctx = canvas.getContext('2d');
                    if (ctx) {
                        ctx.save();
                        ctx.scale(dpr, dpr);
                        const w = rect.width;
                        const h = rect.height;

                        // Clear background
                        ctx.fillStyle = '#0B0E14';
                        ctx.fillRect(0, 0, w, h);

                        const status = crashLiveRef.status;
                        // Interpolate smoothly between 100ms WS ticks during RUNNING
                        let liveMult = crashLiveRef.multiplier;
                        if (status === 'RUNNING') {
                            const sinceTick = (performance.now() - crashLiveRef.lastTickAt) / 1000;
                            if (sinceTick > 0 && sinceTick < 0.2) {
                                liveMult = Math.max(1.0, liveMult * Math.exp(0.085 * sinceTick));
                            }
                            // Check auto-cashout at 60fps
                            const { hasBet: hb, cashedOut: co, autoTarget } = betStateRef.current;
                            if (hb && !co && autoTarget > 1.0 && liveMult >= autoTarget) {
                                triggerCashOut(autoTarget);
                            }
                        }

                        // Update direct DOM refs without React re-render
                        if (multiplierTextRef.current) {
                            if (status === 'CRASHED') {
                                multiplierTextRef.current.textContent = `${(crashLiveRef.crashPoint || liveMult).toFixed(2)}x`;
                            } else {
                                multiplierTextRef.current.textContent = `${liveMult.toFixed(2)}x`;
                            }
                        }
                        if (cashoutBtnTextRef.current && betStateRef.current.hasBet && !betStateRef.current.cashedOut) {
                            const est = (betStateRef.current.stake * liveMult).toFixed(2);
                            cashoutBtnTextRef.current.textContent = `CASH OUT (${est} ETB)`;
                        }

                        // Grid lines
                        const padLeft = 48;
                        const padBottom = 30;
                        const padTop = 24;
                        const padRight = 24;
                        const plotW = w - padLeft - padRight;
                        const plotH = h - padTop - padBottom;

                        const maxMult = Math.max(2.0, liveMult * 1.2);
                        ctx.strokeStyle = 'rgba(38, 47, 63, 0.55)';
                        ctx.lineWidth = 1;
                        ctx.font = '600 11px Inter, system-ui, sans-serif';
                        ctx.fillStyle = '#64748B';

                        const steps = 4;
                        for (let i = 0; i <= steps; i++) {
                            const yVal = 1.0 + ((maxMult - 1.0) * i) / steps;
                            const y = padTop + plotH - (i / steps) * plotH;
                            ctx.beginPath();
                            ctx.moveTo(padLeft, y);
                            ctx.lineTo(w - padRight, y);
                            ctx.stroke();
                            ctx.fillText(`${yVal.toFixed(1)}x`, 6, y + 4);
                        }

                        // Curve
                        if (status === 'RUNNING' || status === 'CRASHED') {
                            const progress = Math.min(1, Math.log(Math.max(1.0, liveMult)) / Math.log(maxMult));
                            const endX = padLeft + Math.max(0.05, progress) * plotW;
                            const endY = padTop + plotH - ((liveMult - 1.0) / (maxMult - 1.0)) * plotH;

                            const lineColor = status === 'CRASHED' ? '#EF4444' : '#00E676';

                            // Gradient fill
                            const grad = ctx.createLinearGradient(0, padTop, 0, padTop + plotH);
                            grad.addColorStop(0, status === 'CRASHED' ? 'rgba(239, 68, 68, 0.28)' : 'rgba(0, 230, 118, 0.28)');
                            grad.addColorStop(1, 'rgba(0, 0, 0, 0)');

                            ctx.beginPath();
                            ctx.moveTo(padLeft, padTop + plotH);
                            const pts = 40;
                            for (let i = 1; i <= pts; i++) {
                                const t = i / pts;
                                const px = padLeft + t * (endX - padLeft);
                                const curvedT = Math.pow(t, 1.85);
                                const py = padTop + plotH - curvedT * (padTop + plotH - endY);
                                ctx.lineTo(px, py);
                            }
                            ctx.lineTo(endX, padTop + plotH);
                            ctx.closePath();
                            ctx.fillStyle = grad;
                            ctx.fill();

                            // Stroke curve
                            ctx.beginPath();
                            ctx.moveTo(padLeft, padTop + plotH);
                            for (let i = 1; i <= pts; i++) {
                                const t = i / pts;
                                const px = padLeft + t * (endX - padLeft);
                                const curvedT = Math.pow(t, 1.85);
                                const py = padTop + plotH - curvedT * (padTop + plotH - endY);
                                ctx.lineTo(px, py);
                            }
                            ctx.strokeStyle = lineColor;
                            ctx.lineWidth = 3.5;
                            ctx.shadowColor = lineColor;
                            ctx.shadowBlur = 14;
                            ctx.stroke();
                            ctx.shadowBlur = 0;

                            // Tip dot
                            ctx.beginPath();
                            ctx.arc(endX, endY, 6, 0, Math.PI * 2);
                            ctx.fillStyle = '#FFFFFF';
                            ctx.fill();
                            ctx.beginPath();
                            ctx.arc(endX, endY, 10, 0, Math.PI * 2);
                            ctx.strokeStyle = lineColor;
                            ctx.lineWidth = 2;
                            ctx.stroke();
                        }

                        ctx.restore();
                    }
                }
            }
            rafId = requestAnimationFrame(draw);
        };

        rafId = requestAnimationFrame(draw);
        return () => cancelAnimationFrame(rafId);
    }, []); // eslint-disable-line react-hooks/exhaustive-deps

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

        dispatch(UpdateBalance(Number(balance) - betAmt));
        setHasBet(true);
        setCashedOut(false);
        sendWS({
            type: 'crash_bet',
            name: (user as any)?.full_name || 'You',
            stake: betAmt
        });
        snackbar(<>Bet placed for Round #{roundNumber}: {betAmt.toFixed(2)} ETB</>);
    };

    return (
        <Box sx={{ p: { xs: 1.5, md: 3 }, maxWidth: 1320, mx: 'auto' }}>
            {/* Top Multiplier History Badges */}
            <Stack direction="row" spacing={1} alignItems="center" sx={{ overflowX: 'auto', py: 1, mb: 2 }}>
                <Chip
                    size="small"
                    label={connected ? '● LIVE WS' : '○ RECONNECTING'}
                    sx={{
                        fontWeight: 800,
                        fontSize: '10px',
                        bgcolor: connected ? 'rgba(0, 230, 118, 0.14)' : 'rgba(255, 179, 0, 0.14)',
                        color: connected ? '#00E676' : '#FFB300',
                        border: `1px solid ${connected ? 'rgba(0, 230, 118, 0.35)' : 'rgba(255, 179, 0, 0.35)'}`
                    }}
                />
                <Typography variant="body2" sx={{ color: '#94A3B8', mr: 0.5, whiteSpace: 'nowrap', fontSize: '12px' }}>
                    Past Rounds:
                </Typography>
                {history.map((h, i) => (
                    <Chip
                        key={`${h.round}-${i}`}
                        size="small"
                        label={`${Number(h.crash_point).toFixed(2)}x`}
                        sx={{
                            fontWeight: 700,
                            fontVariantNumeric: 'tabular-nums',
                            bgcolor: h.crash_point >= 2.0 ? 'rgba(34, 197, 94, 0.15)' : 'rgba(239, 68, 68, 0.15)',
                            color: h.crash_point >= 2.0 ? '#22C55E' : '#EF4444',
                            border: '1px solid',
                            borderColor: h.crash_point >= 2.0 ? 'rgba(34, 197, 94, 0.35)' : 'rgba(239, 68, 68, 0.35)'
                        }}
                    />
                ))}
            </Stack>

            <Grid container spacing={2.5}>
                {/* Left Column: 60fps HTML5 Canvas + Betting Controls */}
                <Grid item xs={12} lg={8}>
                    <Card
                        sx={{
                            bgcolor: '#151A23',
                            border: '1px solid #262F3F',
                            borderRadius: '16px',
                            overflow: 'hidden',
                            mb: 2
                        }}
                    >
                        <Box sx={{ position: 'relative', height: { xs: 280, md: 360 }, bgcolor: '#0B0E14' }}>
                            <canvas
                                ref={canvasRef}
                                style={{ width: '100%', height: '100%', display: 'block' }}
                            />
                            {/* Center Overlay Multiplier */}
                            <Box
                                sx={{
                                    position: 'absolute',
                                    inset: 0,
                                    display: 'flex',
                                    flexDirection: 'column',
                                    alignItems: 'center',
                                    justifyContent: 'center',
                                    pointerEvents: 'none'
                                }}
                            >
                                <Typography
                                    ref={multiplierTextRef}
                                    sx={{
                                        fontWeight: 900,
                                        fontSize: { xs: '3rem', md: '4.5rem' },
                                        fontVariantNumeric: 'tabular-nums',
                                        lineHeight: 1.05,
                                        color:
                                            gameState === 'CRASHED'
                                                ? '#EF4444'
                                                : gameState === 'RUNNING'
                                                ? '#00E676'
                                                : '#F1F5F9',
                                        textShadow:
                                            gameState === 'RUNNING'
                                                ? '0 0 28px rgba(0, 230, 118, 0.45)'
                                                : gameState === 'CRASHED'
                                                ? '0 0 28px rgba(239, 68, 68, 0.45)'
                                                : 'none'
                                    }}
                                >
                                    {gameState === 'CRASHED' ? `${crashPoint.toFixed(2)}x` : '1.00x'}
                                </Typography>
                                <Typography
                                    sx={{
                                        mt: 1,
                                        fontSize: '13px',
                                        fontWeight: 800,
                                        letterSpacing: '0.08em',
                                        textTransform: 'uppercase',
                                        color:
                                            gameState === 'CRASHED'
                                                ? '#EF4444'
                                                : gameState === 'WAITING'
                                                ? '#FFB300'
                                                : '#94A3B8'
                                    }}
                                >
                                    {gameState === 'CRASHED' && `CRASHED — ROUND #${roundNumber}`}
                                    {gameState === 'WAITING' && `NEXT ROUND #${roundNumber} IN ${countdown.toFixed(1)}s`}
                                    {gameState === 'RUNNING' && `ROUND #${roundNumber} IN FLIGHT`}
                                </Typography>
                            </Box>
                        </Box>

                        {/* Bet Controls Bar */}
                        <CardContent sx={{ p: 2.5, borderTop: '1px solid #262F3F' }}>
                            <Grid container spacing={2} alignItems="flex-end">
                                <Grid item xs={12} sm={4}>
                                    <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#94A3B8', mb: 0.8 }}>
                                        Bet Amount (ETB)
                                    </Typography>
                                    <OutlinedInput
                                        fullWidth
                                        type="number"
                                        value={stake}
                                        onChange={(e) => setStake(e.target.value)}
                                        startAdornment={<InputAdornment position="start">ETB</InputAdornment>}
                                        sx={{
                                            height: 46,
                                            bgcolor: '#0B0E14',
                                            color: '#F1F5F9',
                                            fontVariantNumeric: 'tabular-nums',
                                            '& fieldset': { borderColor: '#262F3F' }
                                        }}
                                    />
                                </Grid>
                                <Grid item xs={12} sm={4}>
                                    <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#94A3B8', mb: 0.8 }}>
                                        Auto-Cashout (x)
                                    </Typography>
                                    <OutlinedInput
                                        fullWidth
                                        type="number"
                                        value={autoCashout}
                                        onChange={(e) => setAutoCashout(e.target.value)}
                                        endAdornment={<InputAdornment position="end">x</InputAdornment>}
                                        sx={{
                                            height: 46,
                                            bgcolor: '#0B0E14',
                                            color: '#F1F5F9',
                                            fontVariantNumeric: 'tabular-nums',
                                            '& fieldset': { borderColor: '#262F3F' }
                                        }}
                                    />
                                </Grid>
                                <Grid item xs={12} sm={4}>
                                    {hasBet && !cashedOut && gameState === 'RUNNING' ? (
                                        <Button
                                            fullWidth
                                            onClick={() => triggerCashOut(crashLiveRef.multiplier)}
                                            sx={{
                                                height: 46,
                                                borderRadius: '10px',
                                                bgcolor: '#FFB300',
                                                color: '#0B0E14',
                                                fontWeight: 900,
                                                fontSize: '14px',
                                                fontVariantNumeric: 'tabular-nums',
                                                '&:hover': { bgcolor: '#FFA000' }
                                            }}
                                        >
                                            <span ref={cashoutBtnTextRef}>CASH OUT</span>
                                        </Button>
                                    ) : (
                                        <Button
                                            fullWidth
                                            disabled={hasBet}
                                            onClick={handlePlaceBet}
                                            sx={{
                                                height: 46,
                                                borderRadius: '10px',
                                                bgcolor: '#00E676',
                                                color: '#0B0E14',
                                                fontWeight: 900,
                                                fontSize: '14px',
                                                '&:hover': { bgcolor: '#00C853' },
                                                '&.Mui-disabled': {
                                                    bgcolor: 'rgba(0, 230, 118, 0.25)',
                                                    color: '#94A3B8'
                                                }
                                            }}
                                        >
                                            {hasBet ? 'BET LOCKED' : 'PLACE BET'}
                                        </Button>
                                    )}
                                </Grid>
                            </Grid>
                        </CardContent>
                    </Card>
                </Grid>

                {/* Right Column: Live Players-in-Round Feed */}
                <Grid item xs={12} lg={4}>
                    <Card
                        sx={{
                            bgcolor: '#151A23',
                            border: '1px solid #262F3F',
                            borderRadius: '16px',
                            height: '100%'
                        }}
                    >
                        <CardContent sx={{ p: 2 }}>
                            <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ mb: 1.5 }}>
                                <Typography sx={{ fontWeight: 800, fontSize: '14px', color: '#F1F5F9' }}>
                                    Live Players ({players.length})
                                </Typography>
                                <Typography sx={{ fontSize: '11px', fontWeight: 700, color: '#00E676' }}>
                                    Round #{roundNumber}
                                </Typography>
                            </Stack>
                            <Divider sx={{ borderColor: '#262F3F', mb: 1.5 }} />

                            <Stack spacing={1}>
                                {players.length === 0 ? (
                                    <Typography sx={{ fontSize: '12px', color: '#64748B', py: 3, textAlign: 'center' }}>
                                        Waiting for players in round...
                                    </Typography>
                                ) : (
                                    players.map((p, idx) => (
                                        <Box
                                            key={`${p.id}-${idx}`}
                                            sx={{
                                                px: 1.5,
                                                py: 1,
                                                borderRadius: '10px',
                                                bgcolor: p.cashed_out ? 'rgba(0, 230, 118, 0.08)' : '#0B0E14',
                                                border: `1px solid ${p.cashed_out ? 'rgba(0, 230, 118, 0.35)' : '#1E2638'}`,
                                                display: 'flex',
                                                alignItems: 'center',
                                                justifyContent: 'space-between'
                                            }}
                                        >
                                            <Box>
                                                <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#F1F5F9' }}>
                                                    {p.name}
                                                </Typography>
                                                <Typography sx={{ fontSize: '11px', color: '#64748B', fontVariantNumeric: 'tabular-nums' }}>
                                                    Stake: {Number(p.stake).toFixed(0)} ETB
                                                </Typography>
                                            </Box>
                                            {p.cashed_out ? (
                                                <Box sx={{ textAlign: 'right' }}>
                                                    <Typography sx={{ fontSize: '12px', fontWeight: 800, color: '#22C55E', fontVariantNumeric: 'tabular-nums' }}>
                                                        {Number(p.cashout_at || 0).toFixed(2)}x
                                                    </Typography>
                                                    <Typography sx={{ fontSize: '11px', fontWeight: 700, color: '#00E676', fontVariantNumeric: 'tabular-nums' }}>
                                                        +{Number(p.profit || 0).toFixed(2)}
                                                    </Typography>
                                                </Box>
                                            ) : (
                                                <Typography sx={{ fontSize: '11px', fontWeight: 700, color: '#94A3B8' }}>
                                                    IN ROUND
                                                </Typography>
                                            )}
                                        </Box>
                                    ))
                                )}
                            </Stack>
                        </CardContent>
                    </Card>
                </Grid>
            </Grid>
        </Box>
    );
};

export default CrashGame;
