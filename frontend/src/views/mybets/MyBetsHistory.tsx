import React, { useEffect, useState } from 'react';
import {
    Box,
    Chip,
    CircularProgress,
    Collapse,
    Divider,
    IconButton,
    Stack,
    Tab,
    Tabs,
    Typography
} from '@mui/material';
import {
    IconChevronDown,
    IconChevronRight,
    IconClipboardList,
    IconExternalLink
} from '@tabler/icons';
import useApi from 'hooks/useApi';
import Axios from 'utils/axios';
import snackbar from 'utils/snackbar';
import { useDispatch, useSelector } from 'store';
import { UpdateBalance } from 'store/reducers/auth';

const STATUS_COLORS: Record<string, string> = {
    ACTIVE: '#3B82F6',
    WON: '#00E676',
    LOST: '#EF4444',
    PENDING: '#FFB300',
    CANCELLED: '#64748B',
    CASHOUT: '#8B5CF6'
};

const BetCard = ({ item, onCashOut }: { item: any; onCashOut: (betId: string) => Promise<void> }) => {
    const [expanded, setExpanded] = useState(false);
    const [cashingOut, setCashingOut] = useState(false);
    const status = (item.status || 'PENDING').toUpperCase();
    const statusColor = STATUS_COLORS[status] || '#94A3B8';

    const selections: any[] = item.bettings || item.selections || [];
    const stake = Number(item.stake || 0).toFixed(2);
    const potential = Number(item.potential || 0).toFixed(2);
    const odds = Number(item.odds || 0).toFixed(2);
    const betType = (item.type || 'SINGLE').toUpperCase();
    const dateStr = item.createdAt ? new Date(item.createdAt).toLocaleString() : '—';

    return (
        <Box
            sx={{
                bgcolor: '#151A23',
                border: '1px solid #262F3F',
                borderRadius: '14px',
                mb: 1.5,
                overflow: 'hidden',
                transition: 'border-color 0.2s ease',
                '&:hover': { borderColor: '#334155' }
            }}
        >
            {/* Header Row */}
            <Box
                onClick={() => setExpanded(!expanded)}
                sx={{
                    px: 2,
                    py: 1.5,
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    cursor: 'pointer',
                    bgcolor: 'rgba(0,0,0,0.2)'
                }}
            >
                <Stack direction="row" spacing={1.5} alignItems="center">
                    <Box
                        sx={{
                            width: 10,
                            height: 10,
                            borderRadius: '50%',
                            bgcolor: statusColor,
                            boxShadow: `0 0 6px ${statusColor}`
                        }}
                    />
                    <Typography sx={{ fontWeight: 700, fontSize: '13px', color: '#F1F5F9' }}>
                        {betType}
                    </Typography>
                    <Chip
                        label={status}
                        size="small"
                        sx={{
                            height: 20,
                            fontSize: '10px',
                            fontWeight: 800,
                            bgcolor: `${statusColor}22`,
                            color: statusColor,
                            border: `1px solid ${statusColor}55`,
                            borderRadius: '6px'
                        }}
                    />
                    <Typography sx={{ fontSize: '11px', color: '#64748B' }}>{dateStr}</Typography>
                </Stack>
                <Stack direction="row" spacing={1} alignItems="center">
                    <Typography sx={{ fontSize: '13px', fontWeight: 700, color: '#00E676', fontVariantNumeric: 'tabular-nums' }}>
                        {stake} ETB
                    </Typography>
                    <IconButton
                        size="small"
                        sx={{ color: '#64748B', p: 0.3 }}
                    >
                        {expanded ? <IconChevronDown size="16px" /> : <IconChevronRight size="16px" />}
                    </IconButton>
                </Stack>
            </Box>

            {/* Expanded Detail */}
            <Collapse in={expanded}>
                <Box sx={{ px: 2, pb: 2, pt: 1 }}>
                    {selections.map((sel: any, idx: number) => (
                        <Stack key={idx} spacing={0.3} sx={{ mb: 1 }}>
                            <Typography sx={{ fontSize: '13px', fontWeight: 600, color: '#F1F5F9' }}>
                                {sel.HomeTeam || sel.event_name || 'Match'} {sel.AwayTeam ? `vs ${sel.AwayTeam}` : ''}
                            </Typography>
                            <Stack direction="row" justifyContent="space-between">
                                <Typography sx={{ fontSize: '12px', color: '#94A3B8' }}>
                                    {sel.marketName || sel.market_name || 'Market'} · {sel.oddName || sel.outcome_name || '—'}
                                </Typography>
                                <Typography
                                    sx={{
                                        fontSize: '13px',
                                        fontWeight: 700,
                                        color: '#00E676',
                                        fontVariantNumeric: 'tabular-nums'
                                    }}
                                >
                                    {Number(sel.odds || 0).toFixed(2)}
                                </Typography>
                            </Stack>
                            {idx < selections.length - 1 && <Divider sx={{ borderColor: '#1E2638', mt: 1 }} />}
                        </Stack>
                    ))}

                    <Divider sx={{ borderColor: '#1E2638', my: 1.5 }} />

                    <Stack direction="row" justifyContent="space-between" sx={{ mb: 0.5 }}>
                        <Typography sx={{ fontSize: '12px', color: '#94A3B8' }}>Total Odds</Typography>
                        <Typography sx={{ fontSize: '13px', fontWeight: 700, color: '#F1F5F9', fontVariantNumeric: 'tabular-nums' }}>
                            {odds}
                        </Typography>
                    </Stack>
                    <Stack direction="row" justifyContent="space-between" sx={{ mb: 0.5 }}>
                        <Typography sx={{ fontSize: '12px', color: '#94A3B8' }}>Stake</Typography>
                        <Typography sx={{ fontSize: '13px', fontWeight: 700, color: '#F1F5F9', fontVariantNumeric: 'tabular-nums' }}>
                            {stake} ETB
                        </Typography>
                    </Stack>
                    <Stack direction="row" justifyContent="space-between">
                        <Typography sx={{ fontSize: '12px', color: '#94A3B8' }}>Potential Payout</Typography>
                        <Typography sx={{ fontSize: '13px', fontWeight: 700, color: '#00E676', fontVariantNumeric: 'tabular-nums' }}>
                            {potential} ETB
                        </Typography>
                    </Stack>

                    {/* Cash-out button for active bets */}
                    {status === 'ACTIVE' && (
                        <Box
                            sx={{
                                mt: 1.5,
                                px: 2,
                                py: 1,
                                bgcolor: 'rgba(0, 230, 118, 0.08)',
                                border: '1px solid rgba(0, 230, 118, 0.3)',
                                borderRadius: '10px',
                                cursor: 'pointer',
                                textAlign: 'center',
                                '&:hover': {
                                    bgcolor: 'rgba(0, 230, 118, 0.15)',
                                    borderColor: '#00E676'
                                }
                            }}
                            onClick={async () => {
                                if (cashingOut) return;
                                setCashingOut(true);
                                try {
                                    await onCashOut(item._id || item.id || item.betsId);
                                } finally {
                                    setCashingOut(false);
                                }
                            }}
                        >
                            <Typography sx={{ fontWeight: 800, fontSize: '13px', color: '#00E676' }}>
                                {cashingOut ? '⏳ Cashing Out...' : `💸 CASH OUT · Est. ${(Number(stake) * 0.85).toFixed(2)} ETB`}
                            </Typography>
                        </Box>
                    )}
                </Box>
            </Collapse>
        </Box>
    );
};

const MyBetsHistory = () => {
    const Api = useApi();
    const dispatch = useDispatch();
    const { isLoggedIn, balance } = useSelector((state) => state.auth);
    const [tab, setTab] = useState(0);
    const [bets, setBets] = useState<any[]>([]);
    const [loading, setLoading] = useState(false);

    const handleCashOut = async (betId: string) => {
        try {
            const { data } = await Axios.post(`/api/v1/bets/${betId}/cashout`);
            setBets((prev) =>
                prev.map((b) => ((b._id || b.id || b.betsId) === betId ? { ...b, status: 'CASHOUT' } : b))
            );
            const newBal = data?.new_balance !== undefined ? Number(data.new_balance) : Number(balance) + Number(data?.payout || 0);
            dispatch(UpdateBalance(newBal));
            snackbar(`💸 Cashed out for ${Number(data?.payout || 0).toFixed(2)} ETB!`);
        } catch (err: any) {
            snackbar(err?.response?.data?.error || 'Unable to cash out bet');
        }
    };

    const fetchBets = () => {
        if (!isLoggedIn) return;
        setLoading(true);
        Api.getMybets('Active')
            .then(({ data }: any) => {
                // Handle both array and {bets:[]} shapes
                const arr = Array.isArray(data) ? data : (data?.bets || []);
                setBets(arr);
                setLoading(false);
            })
            .catch(() => setLoading(false));
    };

    useEffect(() => {
        fetchBets();
        // eslint-disable-next-line
    }, [isLoggedIn]);

    const filtered = bets.filter((b) => {
        const s = (b.status || '').toUpperCase();
        if (tab === 0) return ['ACTIVE', 'PENDING'].includes(s);
        if (tab === 1) return ['WON', 'LOST', 'CANCELLED', 'CASHOUT', 'SETTLED'].includes(s);
        return true;
    });

    return (
        <Box sx={{ minHeight: '100vh', bgcolor: '#0B0E14', p: { xs: 2, md: 3 } }}>
            {/* Page Header */}
            <Stack direction="row" spacing={1.5} alignItems="center" sx={{ mb: 3 }}>
                <Box
                    sx={{
                        width: 40,
                        height: 40,
                        borderRadius: '10px',
                        bgcolor: 'rgba(0, 230, 118, 0.1)',
                        border: '1px solid rgba(0, 230, 118, 0.3)',
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        color: '#00E676'
                    }}
                >
                    <IconClipboardList size="22px" />
                </Box>
                <Box>
                    <Typography sx={{ fontWeight: 900, fontSize: '20px', color: '#F1F5F9' }}>
                        My Bets
                    </Typography>
                    <Typography sx={{ fontSize: '12px', color: '#64748B' }}>
                        {bets.length} bet{bets.length !== 1 ? 's' : ''} total
                    </Typography>
                </Box>
            </Stack>

            {/* Filter Tabs */}
            <Tabs
                value={tab}
                onChange={(_, v) => setTab(v)}
                sx={{
                    mb: 2.5,
                    minHeight: 'unset',
                    '& .MuiTabs-indicator': { bgcolor: '#00E676', height: '2px', borderRadius: '1px' },
                    '& .MuiTab-root': {
                        color: '#64748B',
                        fontWeight: 700,
                        fontSize: '12px',
                        textTransform: 'uppercase',
                        letterSpacing: '0.05em',
                        minHeight: 36,
                        px: 2,
                        '&.Mui-selected': { color: '#00E676' }
                    }
                }}
            >
                <Tab label="Active" />
                <Tab label="Settled" />
                <Tab label="All" />
            </Tabs>

            {/* Not logged in */}
            {!isLoggedIn && (
                <Box sx={{ textAlign: 'center', py: 8 }}>
                    <Typography sx={{ color: '#94A3B8', mb: 1 }}>Log in to view your bets</Typography>
                    <IconExternalLink size="32px" style={{ color: '#334155' }} />
                </Box>
            )}

            {/* Loading */}
            {loading && isLoggedIn && (
                <Box sx={{ display: 'flex', justifyContent: 'center', py: 8 }}>
                    <CircularProgress size={32} sx={{ color: '#00E676' }} />
                </Box>
            )}

            {/* Empty */}
            {!loading && isLoggedIn && filtered.length === 0 && (
                <Box sx={{ textAlign: 'center', py: 8 }}>
                    <Typography sx={{ color: '#64748B', fontSize: '14px' }}>
                        No bets found in this category
                    </Typography>
                </Box>
            )}

            {/* Bet List */}
            {!loading && filtered.map((bet, i) => (
                <BetCard key={bet._id || bet.id || i} item={bet} onCashOut={handleCashOut} />
            ))}
        </Box>
    );
};

export default MyBetsHistory;
