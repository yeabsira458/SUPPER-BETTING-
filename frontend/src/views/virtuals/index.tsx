import React, { useEffect, useState, useRef, useCallback } from 'react';
import {
    Box,
    Card,
    CardContent,
    Typography,
    Stack,
    Grid,
    Button,
    Chip,
    Table,
    TableBody,
    TableCell,
    TableContainer,
    TableHead,
    TableRow,
    Paper,
    Tabs,
    Tab,
    Divider,
    LinearProgress,
    Tooltip,
    useTheme
} from '@mui/material';
import LockIcon from '@mui/icons-material/Lock';
import SportsSoccerIcon from '@mui/icons-material/SportsSoccer';
import TimerIcon from '@mui/icons-material/Timer';
import HistoryIcon from '@mui/icons-material/History';
import WifiIcon from '@mui/icons-material/Wifi';
import WifiOffIcon from '@mui/icons-material/WifiOff';
import FlashOnIcon from '@mui/icons-material/FlashOn';
import TrendingUpIcon from '@mui/icons-material/TrendingUp';

import { useDispatch } from 'react-redux';
import { useSelector } from 'store';
import { setBetslip } from 'store/reducers/sports';
import { addRemoveBetslip } from 'utils/sports';
import { BetslipProps, OddTypes } from 'types/sports';
import { BASE_URL, WS_VIRTUALS_URL } from 'config';
import Axios from 'utils/axios';
import MatchTrackerCanvas, { VirtualMatchState } from './MatchTrackerCanvas';

interface VirtualHistoryMatch {
    id: string;
    home_team: { name: string; short_name: string };
    away_team: { name: string; short_name: string };
    home_score: number;
    away_score: number;
    completed_at: string;
}

const VirtualsPage: React.FC = () => {
    const theme = useTheme();
    const dispatch = useDispatch();
    const { betslipData } = useSelector((state) => state.sports);

    const [match, setMatch] = useState<VirtualMatchState | null>(null);
    const [history, setHistory] = useState<VirtualHistoryMatch[]>([]);
    const [connected, setConnected] = useState<boolean>(false);
    const [activeTab, setActiveTab] = useState<number>(0);

    const wsRef = useRef<WebSocket | null>(null);
    const reconnectTimeoutRef = useRef<any>(null);

    // Fetch match history from Gateway API
    const fetchHistory = useCallback(async () => {
        try {
            const resp = await Axios.get('/api/v1/virtuals/history');
            if (resp.data && Array.isArray(resp.data.matches)) {
                setHistory(resp.data.matches);
            }
        } catch {
            // Ignore background fetch error
        }
    }, []);

    // WebSocket / Polling Connection Manager
    useEffect(() => {
        let isMounted = true;

        const connectWs = () => {
            try {
                const ws = new WebSocket(WS_VIRTUALS_URL);
                wsRef.current = ws;

                ws.onopen = () => {
                    if (isMounted) setConnected(true);
                };

                ws.onmessage = (event) => {
                    if (!isMounted) return;
                    try {
                        const data: VirtualMatchState = JSON.parse(event.data);
                        setMatch(data);

                        // If match just settled, update history list
                        if (data.phase === 'SETTLED' && data.phase_time_remaining <= 1) {
                            fetchHistory();
                        }
                    } catch (e) {
                        // Ignore malformed packet
                    }
                };

                ws.onclose = () => {
                    if (isMounted) {
                        setConnected(false);
                        reconnectTimeoutRef.current = setTimeout(connectWs, 3000);
                    }
                };

                ws.onerror = () => {
                    if (ws.readyState === WebSocket.OPEN) {
                        ws.close();
                    }
                };
            } catch {
                if (isMounted) {
                    setConnected(false);
                    reconnectTimeoutRef.current = setTimeout(connectWs, 5000);
                }
            }
        };

        connectWs();
        fetchHistory();

        // Fallback polling if WebSocket fails or takes too long to connect
        const pollInterval = setInterval(async () => {
            if (!wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) {
                try {
                    const resp = await Axios.get('/api/v1/virtuals/current');
                    if (resp.data && isMounted) {
                        setMatch(resp.data);
                        setConnected(true);
                    }
                } catch {
                    if (isMounted) setConnected(false);
                }
            }
        }, 2000);

        return () => {
            isMounted = false;
            clearInterval(pollInterval);
            if (reconnectTimeoutRef.current) clearTimeout(reconnectTimeoutRef.current);
            if (wsRef.current) {
                wsRef.current.close();
            }
        };
    }, [fetchHistory]);

    // Check if an odd is already selected in Redux betslip
    const isOddSelected = (marketId: string, oddType: OddTypes) => {
        if (!match) return false;
        const oddId = `${match.id}_${marketId}_${oddType}`;
        return betslipData.some((item) => item.oddId === oddId);
    };

    // Handle adding/removing virtual odds to betslip
    const handleSelectOdd = (
        marketId: string,
        marketName: string,
        oddType: OddTypes,
        oddName: string,
        oddValueStr: string
    ) => {
        if (!match) return;
        if (match.phase !== 'BETTING') return;

        const oddsNum = parseFloat(oddValueStr);
        if (isNaN(oddsNum) || oddsNum <= 1) return;

        const numericId = parseInt(match.id.replace(/\D/g, '').slice(0, 8), 10) || 8888;
        const oddId = `${match.id}_${marketId}_${oddType}`;

        const item: BetslipProps = {
            eventId: numericId,
            SportId: 9999, // Virtual Football
            SportName: 'Virtual Football',
            LeagueId: 101,
            LeagueName: 'Virtual Premier League',
            TimeStatus: 0,
            Time: Date.now() + match.phase_time_remaining * 1000,
            HomeTeam: match.home_team.name,
            AwayTeam: match.away_team.name,
            marketId,
            marketName,
            oddId,
            oddName,
            oddType,
            odds: oddsNum,
            oddData: {
                id: oddId,
                marketId,
                marketName,
                [`${oddType}_od`]: oddsNum
            } as any,
            stake: 0,
            potential: 0,
            sports: {
                _id: 'virtual_football',
                SportId: 9999,
                SportName: 'Virtual Football',
                color: '#10b981',
                count: 1,
                icon: 'football',
                img: '',
                live: true,
                upcoming: true
            }
        };

        dispatch(setBetslip(addRemoveBetslip(betslipData, item)));
    };

    const isBettingOpen = match?.phase === 'BETTING';

    return (
        <Box sx={{ p: { xs: 1.5, md: 3 }, maxWidth: 1400, mx: 'auto' }}>
            {/* Header with Title & Phase Status */}
            <Card
                sx={{
                    mb: 3,
                    p: 2.5,
                    background: 'linear-gradient(135deg, #131922 0%, #1a222d 100%)',
                    borderRadius: '16px',
                    border: '1px solid rgba(255, 255, 255, 0.08)',
                    boxShadow: '0 8px 32px rgba(0, 0, 0, 0.3)'
                }}
            >
                <Stack
                    direction={{ xs: 'column', sm: 'row' }}
                    alignItems={{ xs: 'flex-start', sm: 'center' }}
                    justifyContent="space-between"
                    spacing={2}
                >
                    <Stack direction="row" alignItems="center" spacing={1.5}>
                        <Box
                            sx={{
                                width: 44,
                                height: 44,
                                borderRadius: '12px',
                                background: 'linear-gradient(135deg, #10b981 0%, #059669 100%)',
                                display: 'flex',
                                alignItems: 'center',
                                justifyContent: 'center',
                                boxShadow: '0 4px 12px rgba(16, 185, 129, 0.3)'
                            }}
                        >
                            <SportsSoccerIcon sx={{ color: '#fff', fontSize: 26 }} />
                        </Box>
                        <Box>
                            <Typography variant="h4" sx={{ fontWeight: 800, color: '#fff', letterSpacing: '-0.5px' }}>
                                Virtual Premier League
                            </Typography>
                            <Typography variant="caption" sx={{ color: 'rgba(255, 255, 255, 0.6)' }}>
                                Ultra-Realistic Bivariate Poisson Simulation Engine • 90s Cycle
                            </Typography>
                        </Box>
                    </Stack>

                    <Stack direction="row" alignItems="center" spacing={1.5}>
                        {connected ? (
                            <Chip
                                icon={<WifiIcon sx={{ fontSize: '16px !important' }} />}
                                label="Live Stream"
                                size="small"
                                sx={{
                                    backgroundColor: 'rgba(16, 185, 129, 0.15)',
                                    color: '#10b981',
                                    fontWeight: 600,
                                    border: '1px solid rgba(16, 185, 129, 0.3)'
                                }}
                            />
                        ) : (
                            <Chip
                                icon={<WifiOffIcon sx={{ fontSize: '16px !important' }} />}
                                label="Reconnecting..."
                                size="small"
                                sx={{
                                    backgroundColor: 'rgba(239, 68, 68, 0.15)',
                                    color: '#ef4444',
                                    fontWeight: 600,
                                    border: '1px solid rgba(239, 68, 68, 0.3)'
                                }}
                            />
                        )}

                        {match?.phase === 'BETTING' && (
                            <Chip
                                icon={<TimerIcon sx={{ fontSize: '16px !important' }} />}
                                label={`BETTING OPEN: ${match.phase_time_remaining}s`}
                                color="success"
                                sx={{
                                    fontWeight: 700,
                                    animation: 'pulse 1.5s infinite',
                                    '@keyframes pulse': {
                                        '0%': { opacity: 1 },
                                        '50%': { opacity: 0.75 },
                                        '100%': { opacity: 1 }
                                    }
                                }}
                            />
                        )}

                        {match?.phase === 'SIMULATING' && (
                            <Chip
                                icon={<FlashOnIcon sx={{ fontSize: '16px !important' }} />}
                                label={`MATCH IN PLAY: ${match.minute}'`}
                                color="error"
                                sx={{ fontWeight: 700 }}
                            />
                        )}

                        {match?.phase === 'SETTLED' && (
                            <Chip
                                icon={<TrendingUpIcon sx={{ fontSize: '16px !important' }} />}
                                label="MATCH ENDED — SETTLING"
                                sx={{
                                    backgroundColor: 'rgba(245, 158, 11, 0.2)',
                                    color: '#f59e0b',
                                    fontWeight: 700,
                                    border: '1px solid rgba(245, 158, 11, 0.4)'
                                }}
                            />
                        )}
                    </Stack>
                </Stack>
            </Card>

            {/* Scoreboard & Stadium Canvas Grid */}
            <Grid container spacing={3}>
                <Grid item xs={12} lg={8}>
                    {/* Live Match Scoreboard Banner */}
                    <Card
                        sx={{
                            mb: 2,
                            p: 2,
                            borderRadius: '16px',
                            background: '#151b24',
                            border: '1px solid rgba(255, 255, 255, 0.08)'
                        }}
                    >
                        <Stack
                            direction="row"
                            alignItems="center"
                            justifyContent="space-between"
                            sx={{ px: { xs: 1, sm: 3 }, py: 1 }}
                        >
                            {/* Home Team */}
                            <Stack alignItems="center" spacing={1} sx={{ minWidth: 120 }}>
                                <Box
                                    sx={{
                                        width: 56,
                                        height: 56,
                                        borderRadius: '50%',
                                        backgroundColor: '#1e293b',
                                        border: '2px solid #3b82f6',
                                        display: 'flex',
                                        alignItems: 'center',
                                        justifyContent: 'center',
                                        fontWeight: 800,
                                        fontSize: 20,
                                        color: '#3b82f6'
                                    }}
                                >
                                    {match?.home_team.short_name || 'HOM'}
                                </Box>
                                <Typography variant="h6" sx={{ fontWeight: 700, color: '#fff', textAlign: 'center' }}>
                                    {match?.home_team.name || 'Home Team'}
                                </Typography>
                                <Chip
                                    label={`ATK: ${((match?.home_team.attack || 1) * 10).toFixed(0)} | DEF: ${((match?.home_team.defense || 1) * 10).toFixed(0)}`}
                                    size="small"
                                    sx={{ fontSize: '10px', height: 20, backgroundColor: 'rgba(59, 130, 246, 0.15)', color: '#60a5fa' }}
                                />
                            </Stack>

                            {/* Center Score & Match Clock */}
                            <Stack alignItems="center" spacing={0.5}>
                                <Box
                                    sx={{
                                        px: 3,
                                        py: 0.8,
                                        borderRadius: '24px',
                                        backgroundColor: '#0f172a',
                                        border: '1px solid rgba(255, 255, 255, 0.12)'
                                    }}
                                >
                                    <Typography
                                        variant="h2"
                                        sx={{
                                            fontWeight: 900,
                                            color: '#fff',
                                            letterSpacing: '4px',
                                            fontFamily: 'monospace'
                                        }}
                                    >
                                        {match?.home_score ?? 0} : {match?.away_score ?? 0}
                                    </Typography>
                                </Box>
                                <Typography
                                    variant="caption"
                                    sx={{
                                        fontWeight: 800,
                                        color: match?.phase === 'SIMULATING' ? '#ef4444' : '#10b981',
                                        letterSpacing: '1px'
                                    }}
                                >
                                    {match?.phase === 'SIMULATING'
                                        ? `${match.minute}' IN PLAY`
                                        : match?.phase === 'BETTING'
                                        ? `STARTS IN ${match.phase_time_remaining}s`
                                        : 'FT (FULL TIME)'}
                                </Typography>
                            </Stack>

                            {/* Away Team */}
                            <Stack alignItems="center" spacing={1} sx={{ minWidth: 120 }}>
                                <Box
                                    sx={{
                                        width: 56,
                                        height: 56,
                                        borderRadius: '50%',
                                        backgroundColor: '#1e293b',
                                        border: '2px solid #ef4444',
                                        display: 'flex',
                                        alignItems: 'center',
                                        justifyContent: 'center',
                                        fontWeight: 800,
                                        fontSize: 20,
                                        color: '#ef4444'
                                    }}
                                >
                                    {match?.away_team.short_name || 'AWY'}
                                </Box>
                                <Typography variant="h6" sx={{ fontWeight: 700, color: '#fff', textAlign: 'center' }}>
                                    {match?.away_team.name || 'Away Team'}
                                </Typography>
                                <Chip
                                    label={`ATK: ${((match?.away_team.attack || 1) * 10).toFixed(0)} | DEF: ${((match?.away_team.defense || 1) * 10).toFixed(0)}`}
                                    size="small"
                                    sx={{ fontSize: '10px', height: 20, backgroundColor: 'rgba(239, 68, 68, 0.15)', color: '#f87171' }}
                                />
                            </Stack>
                        </Stack>

                        {/* Match Progress Bar */}
                        <Box sx={{ mt: 1.5, px: 2 }}>
                            <LinearProgress
                                variant="determinate"
                                value={
                                    match?.phase === 'SIMULATING'
                                        ? (match.minute / 90) * 100
                                        : match?.phase === 'SETTLED'
                                        ? 100
                                        : 0
                                }
                                sx={{
                                    height: 6,
                                    borderRadius: 3,
                                    backgroundColor: 'rgba(255, 255, 255, 0.08)',
                                    '& .MuiLinearProgress-bar': {
                                        backgroundColor: match?.phase === 'SIMULATING' ? '#ef4444' : '#10b981'
                                    }
                                }}
                            />
                        </Box>
                    </Card>

                    {/* 2D Canvas Stadium Pitch */}
                    <MatchTrackerCanvas match={match} />

                    {/* Live Commentary Ticker */}
                    <Box
                        sx={{
                            mt: 2,
                            p: 1.5,
                            borderRadius: '12px',
                            backgroundColor: '#111720',
                            border: '1px solid rgba(255, 255, 255, 0.08)',
                            display: 'flex',
                            alignItems: 'center',
                            gap: 1.5
                        }}
                    >
                        <Chip
                            label="LIVE TICKER"
                            size="small"
                            color="primary"
                            sx={{ fontWeight: 800, fontSize: '10px', height: 22 }}
                        />
                        <Typography
                            variant="body2"
                            sx={{
                                color: '#e2e8f0',
                                fontWeight: 500,
                                whiteSpace: 'nowrap',
                                overflow: 'hidden',
                                textOverflow: 'ellipsis',
                                flex: 1
                            }}
                        >
                            {match?.commentary || 'Match waiting to kick off. Place your bets before the clock expires!'}
                        </Typography>
                    </Box>
                </Grid>

                {/* Right Side: Betting Markets & History */}
                <Grid item xs={12} lg={4}>
                    <Card
                        sx={{
                            borderRadius: '16px',
                            background: '#151b24',
                            border: '1px solid rgba(255, 255, 255, 0.08)',
                            height: '100%',
                            display: 'flex',
                            flexDirection: 'column'
                        }}
                    >
                        <Tabs
                            value={activeTab}
                            onChange={(_, val) => setActiveTab(val)}
                            variant="fullWidth"
                            sx={{
                                borderBottom: '1px solid rgba(255, 255, 255, 0.08)',
                                '& .MuiTab-root': {
                                    fontWeight: 700,
                                    color: 'rgba(255, 255, 255, 0.6)',
                                    '&.Mui-selected': { color: '#10b981' }
                                },
                                '& .MuiTabs-indicator': { backgroundColor: '#10b981' }
                            }}
                        >
                            <Tab icon={<FlashOnIcon sx={{ fontSize: 18 }} />} iconPosition="start" label="Markets" />
                            <Tab icon={<HistoryIcon sx={{ fontSize: 18 }} />} iconPosition="start" label="History" />
                        </Tabs>

                        <CardContent sx={{ flex: 1, p: 2 }}>
                            {activeTab === 0 ? (
                                <Stack spacing={2.5}>
                                    {!isBettingOpen && (
                                        <Box
                                            sx={{
                                                p: 1.5,
                                                borderRadius: '8px',
                                                backgroundColor: 'rgba(239, 68, 68, 0.1)',
                                                border: '1px solid rgba(239, 68, 68, 0.25)',
                                                display: 'flex',
                                                alignItems: 'center',
                                                gap: 1
                                            }}
                                        >
                                            <LockIcon sx={{ color: '#ef4444', fontSize: 20 }} />
                                            <Typography variant="body2" sx={{ color: '#ef4444', fontWeight: 600 }}>
                                                Markets suspended while match is in progress.
                                            </Typography>
                                        </Box>
                                    )}

                                    {/* Market 1: Match Result (1X2) */}
                                    <Box>
                                        <Typography variant="subtitle2" sx={{ fontWeight: 700, color: '#94a3b8', mb: 1 }}>
                                            Full Time Result (1X2)
                                        </Typography>
                                        <Grid container spacing={1}>
                                            <Grid item xs={4}>
                                                <Button
                                                    fullWidth
                                                    variant={isOddSelected('1X2', OddTypes.Home) ? 'contained' : 'outlined'}
                                                    disabled={!isBettingOpen}
                                                    onClick={() =>
                                                        handleSelectOdd(
                                                            '1X2',
                                                            'Match Result',
                                                            OddTypes.Home,
                                                            match?.home_team.name || 'Home',
                                                            match?.odds.home_win || '2.00'
                                                        )
                                                    }
                                                    sx={{
                                                        py: 1,
                                                        display: 'flex',
                                                        flexDirection: 'column',
                                                        backgroundColor: isOddSelected('1X2', OddTypes.Home) ? '#10b981' : '#1e293b',
                                                        borderColor: 'rgba(255, 255, 255, 0.1)',
                                                        '&:hover': { backgroundColor: isOddSelected('1X2', OddTypes.Home) ? '#059669' : '#2d3b4e' }
                                                    }}
                                                >
                                                    <Typography variant="caption" sx={{ color: '#94a3b8' }}>
                                                        1 (Home)
                                                    </Typography>
                                                    <Typography variant="body1" sx={{ fontWeight: 800, color: '#fff' }}>
                                                        {match?.odds.home_win || '2.00'}
                                                    </Typography>
                                                </Button>
                                            </Grid>
                                            <Grid item xs={4}>
                                                <Button
                                                    fullWidth
                                                    variant={isOddSelected('1X2', OddTypes.Draw) ? 'contained' : 'outlined'}
                                                    disabled={!isBettingOpen}
                                                    onClick={() =>
                                                        handleSelectOdd(
                                                            '1X2',
                                                            'Match Result',
                                                            OddTypes.Draw,
                                                            'Draw',
                                                            match?.odds.draw || '3.20'
                                                        )
                                                    }
                                                    sx={{
                                                        py: 1,
                                                        display: 'flex',
                                                        flexDirection: 'column',
                                                        backgroundColor: isOddSelected('1X2', OddTypes.Draw) ? '#10b981' : '#1e293b',
                                                        borderColor: 'rgba(255, 255, 255, 0.1)',
                                                        '&:hover': { backgroundColor: isOddSelected('1X2', OddTypes.Draw) ? '#059669' : '#2d3b4e' }
                                                    }}
                                                >
                                                    <Typography variant="caption" sx={{ color: '#94a3b8' }}>
                                                        X (Draw)
                                                    </Typography>
                                                    <Typography variant="body1" sx={{ fontWeight: 800, color: '#fff' }}>
                                                        {match?.odds.draw || '3.20'}
                                                    </Typography>
                                                </Button>
                                            </Grid>
                                            <Grid item xs={4}>
                                                <Button
                                                    fullWidth
                                                    variant={isOddSelected('1X2', OddTypes.Away) ? 'contained' : 'outlined'}
                                                    disabled={!isBettingOpen}
                                                    onClick={() =>
                                                        handleSelectOdd(
                                                            '1X2',
                                                            'Match Result',
                                                            OddTypes.Away,
                                                            match?.away_team.name || 'Away',
                                                            match?.odds.away_win || '2.80'
                                                        )
                                                    }
                                                    sx={{
                                                        py: 1,
                                                        display: 'flex',
                                                        flexDirection: 'column',
                                                        backgroundColor: isOddSelected('1X2', OddTypes.Away) ? '#10b981' : '#1e293b',
                                                        borderColor: 'rgba(255, 255, 255, 0.1)',
                                                        '&:hover': { backgroundColor: isOddSelected('1X2', OddTypes.Away) ? '#059669' : '#2d3b4e' }
                                                    }}
                                                >
                                                    <Typography variant="caption" sx={{ color: '#94a3b8' }}>
                                                        2 (Away)
                                                    </Typography>
                                                    <Typography variant="body1" sx={{ fontWeight: 800, color: '#fff' }}>
                                                        {match?.odds.away_win || '2.80'}
                                                    </Typography>
                                                </Button>
                                            </Grid>
                                        </Grid>
                                    </Box>

                                    <Divider sx={{ borderColor: 'rgba(255, 255, 255, 0.06)' }} />

                                    {/* Market 2: Over / Under 2.5 Goals */}
                                    <Box>
                                        <Typography variant="subtitle2" sx={{ fontWeight: 700, color: '#94a3b8', mb: 1 }}>
                                            Total Goals (Over / Under 2.5)
                                        </Typography>
                                        <Grid container spacing={1}>
                                            <Grid item xs={6}>
                                                <Button
                                                    fullWidth
                                                    variant={isOddSelected('OU25', OddTypes.Over) ? 'contained' : 'outlined'}
                                                    disabled={!isBettingOpen}
                                                    onClick={() =>
                                                        handleSelectOdd(
                                                            'OU25',
                                                            'Total Goals 2.5',
                                                            OddTypes.Over,
                                                            'Over 2.5',
                                                            match?.odds.over_25 || '1.85'
                                                        )
                                                    }
                                                    sx={{
                                                        py: 1,
                                                        display: 'flex',
                                                        justifyContent: 'space-between',
                                                        px: 2,
                                                        backgroundColor: isOddSelected('OU25', OddTypes.Over) ? '#10b981' : '#1e293b',
                                                        borderColor: 'rgba(255, 255, 255, 0.1)',
                                                        '&:hover': { backgroundColor: isOddSelected('OU25', OddTypes.Over) ? '#059669' : '#2d3b4e' }
                                                    }}
                                                >
                                                    <Typography variant="body2" sx={{ color: '#94a3b8' }}>
                                                        Over 2.5
                                                    </Typography>
                                                    <Typography variant="body1" sx={{ fontWeight: 800, color: '#fff' }}>
                                                        {match?.odds.over_25 || '1.85'}
                                                    </Typography>
                                                </Button>
                                            </Grid>
                                            <Grid item xs={6}>
                                                <Button
                                                    fullWidth
                                                    variant={isOddSelected('OU25', OddTypes.Under) ? 'contained' : 'outlined'}
                                                    disabled={!isBettingOpen}
                                                    onClick={() =>
                                                        handleSelectOdd(
                                                            'OU25',
                                                            'Total Goals 2.5',
                                                            OddTypes.Under,
                                                            'Under 2.5',
                                                            match?.odds.under_25 || '1.95'
                                                        )
                                                    }
                                                    sx={{
                                                        py: 1,
                                                        display: 'flex',
                                                        justifyContent: 'space-between',
                                                        px: 2,
                                                        backgroundColor: isOddSelected('OU25', OddTypes.Under) ? '#10b981' : '#1e293b',
                                                        borderColor: 'rgba(255, 255, 255, 0.1)',
                                                        '&:hover': { backgroundColor: isOddSelected('OU25', OddTypes.Under) ? '#059669' : '#2d3b4e' }
                                                    }}
                                                >
                                                    <Typography variant="body2" sx={{ color: '#94a3b8' }}>
                                                        Under 2.5
                                                    </Typography>
                                                    <Typography variant="body1" sx={{ fontWeight: 800, color: '#fff' }}>
                                                        {match?.odds.under_25 || '1.95'}
                                                    </Typography>
                                                </Button>
                                            </Grid>
                                        </Grid>
                                    </Box>

                                    <Divider sx={{ borderColor: 'rgba(255, 255, 255, 0.06)' }} />

                                    {/* Market 3: Both Teams to Score (BTTS) */}
                                    <Box>
                                        <Typography variant="subtitle2" sx={{ fontWeight: 700, color: '#94a3b8', mb: 1 }}>
                                            Both Teams To Score (BTTS)
                                        </Typography>
                                        <Grid container spacing={1}>
                                            <Grid item xs={6}>
                                                <Button
                                                    fullWidth
                                                    variant={isOddSelected('BTTS', OddTypes.Home) ? 'contained' : 'outlined'}
                                                    disabled={!isBettingOpen}
                                                    onClick={() =>
                                                        handleSelectOdd(
                                                            'BTTS',
                                                            'Both Teams To Score',
                                                            OddTypes.Home,
                                                            'GG (Yes)',
                                                            match?.odds.both_score || '1.75'
                                                        )
                                                    }
                                                    sx={{
                                                        py: 1,
                                                        display: 'flex',
                                                        justifyContent: 'space-between',
                                                        px: 2,
                                                        backgroundColor: isOddSelected('BTTS', OddTypes.Home) ? '#10b981' : '#1e293b',
                                                        borderColor: 'rgba(255, 255, 255, 0.1)',
                                                        '&:hover': { backgroundColor: isOddSelected('BTTS', OddTypes.Home) ? '#059669' : '#2d3b4e' }
                                                    }}
                                                >
                                                    <Typography variant="body2" sx={{ color: '#94a3b8' }}>
                                                        Yes (GG)
                                                    </Typography>
                                                    <Typography variant="body1" sx={{ fontWeight: 800, color: '#fff' }}>
                                                        {match?.odds.both_score || '1.75'}
                                                    </Typography>
                                                </Button>
                                            </Grid>
                                            <Grid item xs={6}>
                                                <Button
                                                    fullWidth
                                                    variant={isOddSelected('BTTS', OddTypes.Away) ? 'contained' : 'outlined'}
                                                    disabled={!isBettingOpen}
                                                    onClick={() =>
                                                        handleSelectOdd(
                                                            'BTTS',
                                                            'Both Teams To Score',
                                                            OddTypes.Away,
                                                            'NG (No)',
                                                            match?.odds.no_goal || '2.05'
                                                        )
                                                    }
                                                    sx={{
                                                        py: 1,
                                                        display: 'flex',
                                                        justifyContent: 'space-between',
                                                        px: 2,
                                                        backgroundColor: isOddSelected('BTTS', OddTypes.Away) ? '#10b981' : '#1e293b',
                                                        borderColor: 'rgba(255, 255, 255, 0.1)',
                                                        '&:hover': { backgroundColor: isOddSelected('BTTS', OddTypes.Away) ? '#059669' : '#2d3b4e' }
                                                    }}
                                                >
                                                    <Typography variant="body2" sx={{ color: '#94a3b8' }}>
                                                        No (NG)
                                                    </Typography>
                                                    <Typography variant="body1" sx={{ fontWeight: 800, color: '#fff' }}>
                                                        {match?.odds.no_goal || '2.05'}
                                                    </Typography>
                                                </Button>
                                            </Grid>
                                        </Grid>
                                    </Box>
                                </Stack>
                            ) : (
                                /* History Tab: Recent Match Results Table */
                                <Box>
                                    <Typography variant="subtitle2" sx={{ fontWeight: 700, color: '#94a3b8', mb: 1.5 }}>
                                        Recently Completed Matches
                                    </Typography>
                                    <TableContainer component={Paper} sx={{ backgroundColor: 'transparent', boxShadow: 'none' }}>
                                        <Table size="small">
                                            <TableHead>
                                                <TableRow>
                                                    <TableCell sx={{ color: '#64748b', fontWeight: 700, pl: 0 }}>Fixture</TableCell>
                                                    <TableCell align="center" sx={{ color: '#64748b', fontWeight: 700 }}>
                                                        Score
                                                    </TableCell>
                                                    <TableCell align="right" sx={{ color: '#64748b', fontWeight: 700, pr: 0 }}>
                                                        Result
                                                    </TableCell>
                                                </TableRow>
                                            </TableHead>
                                            <TableBody>
                                                {history.length === 0 ? (
                                                    <TableRow>
                                                        <TableCell colSpan={3} align="center" sx={{ color: '#64748b', py: 4 }}>
                                                            No completed matches in this session yet.
                                                        </TableCell>
                                                    </TableRow>
                                                ) : (
                                                    history.slice(0, 8).map((h) => {
                                                        const homeWon = h.home_score > h.away_score;
                                                        const awayWon = h.away_score > h.home_score;
                                                        const isDraw = h.home_score === h.away_score;
                                                        return (
                                                            <TableRow key={h.id} sx={{ '&:last-child td, &:last-child th': { border: 0 } }}>
                                                                <TableCell sx={{ color: '#cbd5e1', pl: 0 }}>
                                                                    <Typography variant="caption" sx={{ fontWeight: 600 }}>
                                                                        {h.home_team.name} vs {h.away_team.name}
                                                                    </Typography>
                                                                </TableCell>
                                                                <TableCell align="center" sx={{ color: '#fff', fontWeight: 800 }}>
                                                                    {h.home_score} - {h.away_score}
                                                                </TableCell>
                                                                <TableCell align="right" sx={{ pr: 0 }}>
                                                                    <Chip
                                                                        label={homeWon ? '1' : awayWon ? '2' : 'X'}
                                                                        size="small"
                                                                        sx={{
                                                                            height: 20,
                                                                            fontSize: 10,
                                                                            fontWeight: 800,
                                                                            backgroundColor: homeWon
                                                                                ? 'rgba(59, 130, 246, 0.2)'
                                                                                : awayWon
                                                                                ? 'rgba(239, 68, 68, 0.2)'
                                                                                : 'rgba(16, 185, 129, 0.2)',
                                                                            color: homeWon ? '#60a5fa' : awayWon ? '#f87171' : '#34d399'
                                                                        }}
                                                                    />
                                                                </TableCell>
                                                            </TableRow>
                                                        );
                                                    })
                                                )}
                                            </TableBody>
                                        </Table>
                                    </TableContainer>
                                </Box>
                            )}
                        </CardContent>
                    </Card>
                </Grid>
            </Grid>
        </Box>
    );
};

export default VirtualsPage;
