import React, { useEffect, useState } from 'react';
import {
    Box,
    Button,
    Card,
    CardContent,
    Chip,
    CircularProgress,
    Stack,
    Tab,
    Tabs,
    Typography
} from '@mui/material';
import { IconCheck, IconRefresh, IconShieldCheck, IconX } from '@tabler/icons';
import Axios from 'utils/axios';
import useApi from 'hooks/useApi';
import { useDispatch, useSelector } from 'store';
import { UpdateBalance } from 'store/reducers/auth';
import snackbar from 'utils/snackbar';

const STATUS_BADGE: Record<string, { bg: string; color: string }> = {
    PENDING: { bg: 'rgba(255, 179, 0, 0.14)', color: '#FFB300' },
    COMPLETED: { bg: 'rgba(0, 230, 118, 0.14)', color: '#00E676' },
    CANCELLED: { bg: 'rgba(239, 68, 68, 0.14)', color: '#EF4444' }
};

const PaymentApprovals = () => {
    const dispatch = useDispatch();
    const Api = useApi();
    const { isLoggedIn } = useSelector((state) => state.auth);

    const [tab, setTab] = useState(0); // 0 = PENDING, 1 = COMPLETED, 2 = ALL
    const [requests, setRequests] = useState<any[]>([]);
    const [loading, setLoading] = useState(false);
    const [actingId, setActingId] = useState<string | null>(null);

    const statusParam = tab === 0 ? 'PENDING' : tab === 1 ? 'COMPLETED' : 'ALL';

    const fetchRequests = () => {
        if (!isLoggedIn) return;
        setLoading(true);
        Axios.get(`/api/v1/payments/admin/requests?status=${statusParam}`)
            .then(({ data }) => {
                setRequests(Array.isArray(data?.requests) ? data.requests : []);
                setLoading(false);
            })
            .catch(() => setLoading(false));
    };

    useEffect(() => {
        fetchRequests();
        // eslint-disable-next-line
    }, [tab, isLoggedIn]);

    const syncBalance = () => {
        Api.getBalances()
            .then(({ data }: any) => {
                const b = data?.balance ?? data?.data?.balance;
                if (b !== undefined) dispatch(UpdateBalance(Number(b)));
            })
            .catch(() => {});
    };

    const handleApprove = async (id: string) => {
        setActingId(id);
        try {
            const { data } = await Axios.post(`/api/v1/payments/admin/${id}/approve`);
            snackbar(`✅ Approved ${data?.type || 'request'} (${id.slice(0, 8)}...)`);
            fetchRequests();
            syncBalance();
        } catch (err: any) {
            snackbar(err?.response?.data?.error || 'Failed to approve request');
        } finally {
            setActingId(null);
        }
    };

    const handleReject = async (id: string) => {
        setActingId(id);
        try {
            const { data } = await Axios.post(`/api/v1/payments/admin/${id}/reject`, {
                reason: 'Rejected by admin'
            });
            snackbar(`❌ Rejected ${data?.type || 'request'} (${id.slice(0, 8)}...)`);
            fetchRequests();
            syncBalance();
        } catch (err: any) {
            snackbar(err?.response?.data?.error || 'Failed to reject request');
        } finally {
            setActingId(null);
        }
    };

    return (
        <Box sx={{ minHeight: '100vh', bgcolor: '#0B0E14', p: { xs: 2, md: 3 }, maxWidth: 1080, mx: 'auto' }}>
            <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ mb: 3 }}>
                <Stack direction="row" spacing={1.5} alignItems="center">
                    <Box
                        sx={{
                            width: 42,
                            height: 42,
                            borderRadius: '10px',
                            bgcolor: 'rgba(255, 179, 0, 0.12)',
                            border: '1px solid rgba(255, 179, 0, 0.35)',
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'center',
                            color: '#FFB300'
                        }}
                    >
                        <IconShieldCheck size="22px" />
                    </Box>
                    <Box>
                        <Typography sx={{ fontWeight: 900, fontSize: '20px', color: '#F1F5F9' }}>
                            Admin Payment Approvals
                        </Typography>
                        <Typography sx={{ fontSize: '12px', color: '#94A3B8' }}>
                            Telebirr · CBE · Bank of Abyssinia · M-Pesa
                        </Typography>
                    </Box>
                </Stack>
                <Button
                    startIcon={<IconRefresh size="16px" />}
                    onClick={fetchRequests}
                    sx={{
                        color: '#00E676',
                        border: '1px solid rgba(0, 230, 118, 0.35)',
                        borderRadius: '8px',
                        fontWeight: 700,
                        fontSize: '12px'
                    }}
                >
                    Refresh
                </Button>
            </Stack>

            <Tabs
                value={tab}
                onChange={(_, v) => setTab(v)}
                sx={{
                    mb: 2.5,
                    '& .MuiTabs-indicator': { bgcolor: '#FFB300' },
                    '& .MuiTab-root': {
                        color: '#64748B',
                        fontWeight: 800,
                        fontSize: '12px',
                        '&.Mui-selected': { color: '#FFB300' }
                    }
                }}
            >
                <Tab label="Pending Approval" />
                <Tab label="Completed" />
                <Tab label="All Requests" />
            </Tabs>

            {!isLoggedIn ? (
                <Card sx={{ bgcolor: '#151A23', border: '1px solid #262F3F', borderRadius: '14px' }}>
                    <CardContent sx={{ textAlign: 'center', py: 6 }}>
                        <Typography sx={{ color: '#94A3B8' }}>
                            Log in to view and approve deposit/withdrawal requests.
                        </Typography>
                    </CardContent>
                </Card>
            ) : loading ? (
                <Box sx={{ display: 'flex', justifyContent: 'center', py: 8 }}>
                    <CircularProgress sx={{ color: '#FFB300' }} />
                </Box>
            ) : requests.length === 0 ? (
                <Card sx={{ bgcolor: '#151A23', border: '1px solid #262F3F', borderRadius: '14px' }}>
                    <CardContent sx={{ textAlign: 'center', py: 6 }}>
                        <Typography sx={{ color: '#64748B' }}>
                            No {statusParam.toLowerCase()} payment requests found.
                        </Typography>
                    </CardContent>
                </Card>
            ) : (
                <Stack spacing={1.5}>
                    {requests.map((req) => {
                        const badge = STATUS_BADGE[req.status] || STATUS_BADGE.PENDING;
                        const busy = actingId === req.id;
                        return (
                            <Card
                                key={req.id}
                                sx={{
                                    bgcolor: '#151A23',
                                    border: '1px solid #262F3F',
                                    borderRadius: '14px'
                                }}
                            >
                                <CardContent sx={{ p: 2.2 }}>
                                    <Stack
                                        direction={{ xs: 'column', sm: 'row' }}
                                        justifyContent="space-between"
                                        alignItems={{ xs: 'flex-start', sm: 'center' }}
                                        spacing={2}
                                    >
                                        <Box>
                                            <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 0.6 }}>
                                                <Chip
                                                    size="small"
                                                    label={req.type}
                                                    sx={{
                                                        height: 22,
                                                        fontSize: '10px',
                                                        fontWeight: 900,
                                                        bgcolor:
                                                            req.type === 'DEPOSIT'
                                                                ? 'rgba(0, 230, 118, 0.14)'
                                                                : 'rgba(56, 189, 248, 0.14)',
                                                        color: req.type === 'DEPOSIT' ? '#00E676' : '#38BDF8'
                                                    }}
                                                />
                                                <Chip
                                                    size="small"
                                                    label={req.provider_name || 'TELEBIRR'}
                                                    sx={{
                                                        height: 22,
                                                        fontSize: '10px',
                                                        fontWeight: 800,
                                                        bgcolor: '#1E2532',
                                                        color: '#F1F5F9'
                                                    }}
                                                />
                                                <Chip
                                                    size="small"
                                                    label={req.status}
                                                    sx={{
                                                        height: 22,
                                                        fontSize: '10px',
                                                        fontWeight: 800,
                                                        bgcolor: badge.bg,
                                                        color: badge.color
                                                    }}
                                                />
                                            </Stack>
                                            <Typography sx={{ fontSize: '14px', fontWeight: 800, color: '#F1F5F9' }}>
                                                {req.user_name || 'Player'} {req.user_phone ? `(${req.user_phone})` : ''}
                                            </Typography>
                                            <Typography sx={{ fontSize: '12px', color: '#94A3B8', mt: 0.3 }}>
                                                {req.description} · Ref: <strong>{req.provider_txn_id || '—'}</strong>
                                            </Typography>
                                            <Typography sx={{ fontSize: '11px', color: '#64748B', mt: 0.3 }}>
                                                {new Date(req.created_at).toLocaleString()}
                                            </Typography>
                                        </Box>

                                        <Stack direction="row" spacing={1.5} alignItems="center">
                                            <Typography
                                                sx={{
                                                    fontSize: '18px',
                                                    fontWeight: 900,
                                                    color: '#00E676',
                                                    fontVariantNumeric: 'tabular-nums',
                                                    mr: 1
                                                }}
                                            >
                                                {Number(req.amount).toFixed(2)} {req.currency || 'ETB'}
                                            </Typography>

                                            {req.status === 'PENDING' && (
                                                <>
                                                    <Button
                                                        size="small"
                                                        disabled={busy}
                                                        startIcon={<IconCheck size="15px" />}
                                                        onClick={() => handleApprove(req.id)}
                                                        sx={{
                                                            bgcolor: '#00E676',
                                                            color: '#0B0E14',
                                                            fontWeight: 800,
                                                            px: 1.8,
                                                            borderRadius: '8px',
                                                            '&:hover': { bgcolor: '#00C853' }
                                                        }}
                                                    >
                                                        Approve
                                                    </Button>
                                                    <Button
                                                        size="small"
                                                        disabled={busy}
                                                        startIcon={<IconX size="15px" />}
                                                        onClick={() => handleReject(req.id)}
                                                        sx={{
                                                            color: '#EF4444',
                                                            border: '1px solid rgba(239, 68, 68, 0.4)',
                                                            fontWeight: 800,
                                                            px: 1.5,
                                                            borderRadius: '8px',
                                                            '&:hover': { bgcolor: 'rgba(239, 68, 68, 0.1)' }
                                                        }}
                                                    >
                                                        Reject
                                                    </Button>
                                                </>
                                            )}
                                        </Stack>
                                    </Stack>
                                </CardContent>
                            </Card>
                        );
                    })}
                </Stack>
            )}
        </Box>
    );
};

export default PaymentApprovals;
