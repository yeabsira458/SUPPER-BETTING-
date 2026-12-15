import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
    Box,
    Button,
    Chip,
    CircularProgress,
    Divider,
    Drawer,
    IconButton,
    InputAdornment,
    OutlinedInput,
    Stack,
    Tab,
    Tabs,
    Typography
} from '@mui/material';
import {
    IconArrowDown,
    IconArrowUp,
    IconClock,
    IconCopy,
    IconShieldCheck,
    IconWallet,
    IconX
} from '@tabler/icons';
import { useDispatch, useSelector } from 'store';
import { UpdateBalance } from 'store/reducers/auth';
import useApi from 'hooks/useApi';
import Axios from 'utils/axios';
import snackbar from 'utils/snackbar';

interface WalletDrawerProps {
    open: boolean;
    onClose: () => void;
}

interface PaymentMethod {
    id: string;
    name: string;
    short_name: string;
    color: string;
    account_no: string;
    account_name: string;
    instructions: string;
    min_deposit: number;
    min_withdraw: number;
}

const DEFAULT_METHODS: PaymentMethod[] = [
    {
        id: 'TELEBIRR',
        name: 'Telebirr',
        short_name: 'Telebirr',
        color: '#8B5CF6',
        account_no: '+251 911 000 111',
        account_name: 'SupperBet ET',
        instructions: 'Send ETB via Telebirr to +251 911 000 111 and paste your Transaction ID below.',
        min_deposit: 10,
        min_withdraw: 50
    },
    {
        id: 'CBE',
        name: 'CBE (Commercial Bank of Ethiopia)',
        short_name: 'CBE',
        color: '#3B82F6',
        account_no: '1000 4589 22109',
        account_name: 'SupperBet Trading PLC',
        instructions: 'Transfer to CBE Account 1000 4589 22109 (SupperBet Trading PLC) and enter your FT reference.',
        min_deposit: 10,
        min_withdraw: 50
    },
    {
        id: 'ABYSSINIA',
        name: 'Bank of Abyssinia (BOA)',
        short_name: 'Abyssinia',
        color: '#F59E0B',
        account_no: '9948 1200 5541',
        account_name: 'SupperBet Trading PLC',
        instructions: 'Transfer to Bank of Abyssinia 9948 1200 5541 and enter your receipt reference.',
        min_deposit: 10,
        min_withdraw: 50
    },
    {
        id: 'MPESA',
        name: 'M-Pesa',
        short_name: 'M-Pesa',
        color: '#22C55E',
        account_no: 'Paybill 522533 · Acc: SUPPERBET',
        account_name: 'SupperBet Mobile Money',
        instructions: 'Send via M-Pesa to Paybill 522533 (Account: SUPPERBET) and enter your M-Pesa code.',
        min_deposit: 10,
        min_withdraw: 50
    }
];

const STATUS_STYLE: Record<string, { bg: string; color: string }> = {
    PENDING: { bg: 'rgba(255, 179, 0, 0.14)', color: '#FFB300' },
    COMPLETED: { bg: 'rgba(0, 230, 118, 0.14)', color: '#00E676' },
    CANCELLED: { bg: 'rgba(239, 68, 68, 0.14)', color: '#EF4444' },
    FAILED: { bg: 'rgba(239, 68, 68, 0.14)', color: '#EF4444' }
};

const WalletDrawer = ({ open, onClose }: WalletDrawerProps) => {
    const dispatch = useDispatch();
    const navigate = useNavigate();
    const { balance, isLoggedIn } = useSelector((state) => state.auth);
    const Api = useApi();

    const [tab, setTab] = useState(0); // 0 = Deposit, 1 = Withdraw, 2 = Requests
    const [methods, setMethods] = useState<PaymentMethod[]>(DEFAULT_METHODS);
    const [selectedMethod, setSelectedMethod] = useState('TELEBIRR');
    const [amount, setAmount] = useState('');
    const [senderAccount, setSenderAccount] = useState('');
    const [referenceId, setReferenceId] = useState('');
    const [withdrawAddress, setWithdrawAddress] = useState('');
    const [withdrawAccountName, setWithdrawAccountName] = useState('');
    const [history, setHistory] = useState<any[]>([]);
    const [loading, setLoading] = useState(false);

    const activeMethod = methods.find((m) => m.id === selectedMethod) || methods[0];

    const loadPaymentData = () => {
        Axios.get('/api/v1/payments/methods')
            .then(({ data }) => {
                if (Array.isArray(data?.methods) && data.methods.length > 0) {
                    setMethods(data.methods);
                }
            })
            .catch(() => {});

        if (isLoggedIn) {
            Axios.get('/api/v1/payments/history')
                .then(({ data }) => {
                    if (Array.isArray(data?.transactions)) {
                        setHistory(data.transactions);
                    }
                })
                .catch(() => {});

            Api.getBalances()
                .then(({ data }: any) => {
                    const b = data?.balance ?? data?.data?.balance;
                    if (b !== undefined) dispatch(UpdateBalance(Number(b)));
                })
                .catch(() => {});
        }
    };

    useEffect(() => {
        if (open) {
            loadPaymentData();
        }
        // eslint-disable-next-line
    }, [open, isLoggedIn]);

    const handleDeposit = async () => {
        const amt = parseFloat(amount);
        if (!amt || amt < 10) {
            snackbar('Minimum deposit is 10 ETB');
            return;
        }
        if (!referenceId.trim()) {
            snackbar('Please enter the Transaction Reference / Receipt ID');
            return;
        }
        setLoading(true);
        try {
            await (Api.deposit as any)({
                amount: amt,
                method: selectedMethod,
                sender_account: senderAccount.trim(),
                reference_id: referenceId.trim()
            });
            snackbar(
                <>
                    ⏳ Deposit of <strong>{amt} ETB</strong> ({activeMethod.short_name}) submitted. Pending admin approval.
                </>
            );
            setAmount('');
            setReferenceId('');
            loadPaymentData();
            setTab(2);
        } catch (err: any) {
            snackbar(err?.response?.data?.error || 'Could not submit deposit request.');
        } finally {
            setLoading(false);
        }
    };

    const handleWithdraw = async () => {
        const amt = parseFloat(amount);
        if (!amt || amt < 50) {
            snackbar('Minimum withdrawal is 50 ETB');
            return;
        }
        if (!withdrawAddress.trim()) {
            snackbar(`Please enter your ${activeMethod.short_name} phone or account number`);
            return;
        }
        if (amt > balance) {
            snackbar('Insufficient balance');
            return;
        }
        setLoading(true);
        try {
            const res: any = await (Api.withdrawal as any)(
                withdrawAddress.trim(),
                selectedMethod,
                amt,
                withdrawAccountName.trim()
            );
            const newBal = res?.data?.new_balance !== undefined ? Number(res.data.new_balance) : Math.max(0, Number(balance) - amt);
            dispatch(UpdateBalance(newBal));
            snackbar(
                <>
                    ⏳ Withdrawal of <strong>{amt} ETB</strong> ({activeMethod.short_name}) submitted. Pending admin approval.
                </>
            );
            setAmount('');
            loadPaymentData();
            setTab(2);
        } catch (err: any) {
            snackbar(err?.response?.data?.error || 'Could not submit withdrawal request.');
        } finally {
            setLoading(false);
        }
    };

    const QUICK_AMOUNTS = tab === 0 ? [50, 100, 250, 500, 1000, 2000] : [50, 100, 200, 500];

    return (
        <Drawer
            anchor="right"
            open={open}
            onClose={onClose}
            PaperProps={{
                sx: {
                    width: { xs: '100vw', sm: 420 },
                    bgcolor: '#0F1520',
                    color: '#F1F5F9',
                    borderLeft: '1px solid #1E2638'
                }
            }}
        >
            {/* Header */}
            <Box
                sx={{
                    px: 2.5,
                    py: 2,
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    borderBottom: '1px solid #1E2638',
                    bgcolor: '#0B0E14'
                }}
            >
                <Stack direction="row" spacing={1.5} alignItems="center">
                    <Box
                        sx={{
                            width: 36,
                            height: 36,
                            borderRadius: '10px',
                            bgcolor: 'rgba(0, 230, 118, 0.1)',
                            border: '1px solid rgba(0, 230, 118, 0.3)',
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'center',
                            color: '#00E676'
                        }}
                    >
                        <IconWallet size="20px" />
                    </Box>
                    <Box>
                        <Typography sx={{ fontWeight: 900, fontSize: '15px', color: '#F1F5F9' }}>
                            Player Vault
                        </Typography>
                        <Typography sx={{ fontSize: '11px', color: '#00E676', fontWeight: 700, fontVariantNumeric: 'tabular-nums' }}>
                            Balance: {Number(balance).toLocaleString('en-ET', { minimumFractionDigits: 2 })} ETB
                        </Typography>
                    </Box>
                </Stack>
                <Stack direction="row" spacing={1} alignItems="center">
                    <Button
                        size="small"
                        onClick={() => {
                            onClose();
                            navigate('/admin/payments');
                        }}
                        sx={{
                            fontSize: '10px',
                            fontWeight: 800,
                            color: '#FFB300',
                            border: '1px solid rgba(255, 179, 0, 0.35)',
                            borderRadius: '6px',
                            px: 1,
                            py: 0.4
                        }}
                    >
                        Admin Queue
                    </Button>
                    <IconButton size="small" onClick={onClose} sx={{ color: '#64748B', '&:hover': { color: '#F1F5F9' } }}>
                        <IconX size="20px" />
                    </IconButton>
                </Stack>
            </Box>

            {/* Tabs */}
            <Tabs
                value={tab}
                onChange={(_, v) => setTab(v)}
                variant="fullWidth"
                sx={{
                    px: 1.5,
                    '& .MuiTabs-indicator': { bgcolor: '#00E676', height: '2px' },
                    '& .MuiTab-root': {
                        color: '#64748B',
                        fontWeight: 800,
                        fontSize: '12px',
                        textTransform: 'uppercase',
                        minHeight: 42,
                        '&.Mui-selected': { color: '#00E676' }
                    }
                }}
            >
                <Tab icon={<IconArrowDown size="14px" />} iconPosition="start" label="Deposit" />
                <Tab icon={<IconArrowUp size="14px" />} iconPosition="start" label="Withdraw" />
                <Tab icon={<IconClock size="14px" />} iconPosition="start" label={`Requests (${history.length})`} />
            </Tabs>
            <Divider sx={{ borderColor: '#1E2638' }} />

            {/* Content */}
            <Box sx={{ p: 2.5, flex: 1, overflowY: 'auto' }}>
                {!isLoggedIn ? (
                    <Box sx={{ textAlign: 'center', py: 6 }}>
                        <Typography sx={{ color: '#94A3B8', mb: 1 }}>Please log in to access your wallet</Typography>
                    </Box>
                ) : tab === 2 ? (
                    <Stack spacing={1.2}>
                        {history.length === 0 ? (
                            <Typography sx={{ color: '#64748B', textAlign: 'center', py: 6, fontSize: '13px' }}>
                                No deposit or withdrawal requests yet.
                            </Typography>
                        ) : (
                            history.map((item) => {
                                const st = STATUS_STYLE[item.status] || STATUS_STYLE.PENDING;
                                return (
                                    <Box
                                        key={item.id}
                                        sx={{
                                            p: 1.5,
                                            borderRadius: '12px',
                                            bgcolor: '#151A23',
                                            border: '1px solid #262F3F'
                                        }}
                                    >
                                        <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ mb: 0.6 }}>
                                            <Stack direction="row" spacing={1} alignItems="center">
                                                <Typography sx={{ fontWeight: 800, fontSize: '12px', color: '#F1F5F9' }}>
                                                    {item.type} · {item.provider_name || 'TELEBIRR'}
                                                </Typography>
                                            </Stack>
                                            <Chip
                                                size="small"
                                                label={item.status}
                                                sx={{
                                                    height: 20,
                                                    fontSize: '10px',
                                                    fontWeight: 800,
                                                    bgcolor: st.bg,
                                                    color: st.color
                                                }}
                                            />
                                        </Stack>
                                        <Stack direction="row" justifyContent="space-between" alignItems="center">
                                            <Typography sx={{ fontSize: '11px', color: '#94A3B8', maxWidth: '65%' }} noWrap>
                                                {item.description || item.provider_txn_id}
                                            </Typography>
                                            <Typography sx={{ fontWeight: 800, fontSize: '13px', color: '#00E676', fontVariantNumeric: 'tabular-nums' }}>
                                                {Number(item.amount).toFixed(2)} {item.currency || 'ETB'}
                                            </Typography>
                                        </Stack>
                                    </Box>
                                );
                            })
                        )}
                    </Stack>
                ) : (
                    <Stack spacing={2.2}>
                        {/* 4 Payment Options: Telebirr, CBE, Abyssinia, M-Pesa */}
                        <Box>
                            <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#94A3B8', mb: 1 }}>
                                Payment Method
                            </Typography>
                            <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, 1fr)', gap: 1 }}>
                                {methods.map((m) => {
                                    const active = selectedMethod === m.id;
                                    return (
                                        <Box
                                            key={m.id}
                                            onClick={() => setSelectedMethod(m.id)}
                                            sx={{
                                                py: 1.1,
                                                px: 1.2,
                                                borderRadius: '10px',
                                                border: `1.5px solid ${active ? m.color : '#1E2638'}`,
                                                bgcolor: active ? `${m.color}1F` : '#111622',
                                                cursor: 'pointer',
                                                textAlign: 'center',
                                                transition: 'all 0.2s ease'
                                            }}
                                        >
                                            <Typography
                                                sx={{
                                                    fontSize: '12px',
                                                    fontWeight: 800,
                                                    color: active ? m.color : '#94A3B8'
                                                }}
                                            >
                                                {m.short_name}
                                            </Typography>
                                        </Box>
                                    );
                                })}
                            </Box>
                        </Box>

                        {/* Deposit Receiver Instructions */}
                        {tab === 0 && (
                            <Box
                                sx={{
                                    p: 1.5,
                                    borderRadius: '12px',
                                    bgcolor: '#111622',
                                    border: `1px solid ${activeMethod.color}44`
                                }}
                            >
                                <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ mb: 0.5 }}>
                                    <Typography sx={{ fontSize: '11px', fontWeight: 800, color: activeMethod.color }}>
                                        Send To ({activeMethod.account_name})
                                    </Typography>
                                    <IconButton
                                        size="small"
                                        onClick={() => {
                                            navigator.clipboard?.writeText(activeMethod.account_no);
                                            snackbar('Account copied');
                                        }}
                                        sx={{ color: '#94A3B8', p: 0.3 }}
                                    >
                                        <IconCopy size="14px" />
                                    </IconButton>
                                </Stack>
                                <Typography sx={{ fontSize: '14px', fontWeight: 900, color: '#F1F5F9', fontVariantNumeric: 'tabular-nums' }}>
                                    {activeMethod.account_no}
                                </Typography>
                                <Typography sx={{ fontSize: '11px', color: '#94A3B8', mt: 0.5, lineHeight: 1.4 }}>
                                    {activeMethod.instructions}
                                </Typography>
                            </Box>
                        )}

                        {/* Amount */}
                        <Box>
                            <Stack direction="row" justifyContent="space-between" sx={{ mb: 0.8 }}>
                                <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#94A3B8' }}>
                                    Amount (ETB)
                                </Typography>
                                {tab === 1 && (
                                    <Typography sx={{ fontSize: '11px', color: '#64748B' }}>
                                        Available: {Number(balance).toFixed(2)} ETB
                                    </Typography>
                                )}
                            </Stack>
                            <OutlinedInput
                                fullWidth
                                type="number"
                                value={amount}
                                onChange={(e) => setAmount(e.target.value)}
                                placeholder={tab === 0 ? 'Min 10 ETB' : 'Min 50 ETB'}
                                startAdornment={
                                    <InputAdornment position="start">
                                        <Typography sx={{ color: '#00E676', fontWeight: 900, fontSize: '14px', mr: 0.5 }}>
                                            ETB
                                        </Typography>
                                    </InputAdornment>
                                }
                                sx={{
                                    height: 48,
                                    borderRadius: '12px',
                                    bgcolor: '#0A0E15',
                                    color: '#F1F5F9',
                                    fontSize: '18px',
                                    fontWeight: 800,
                                    fontVariantNumeric: 'tabular-nums',
                                    '& fieldset': { borderColor: '#1E2638' },
                                    '&:hover fieldset': { borderColor: '#334155' },
                                    '&.Mui-focused fieldset': { borderColor: '#00E676' }
                                }}
                            />
                        </Box>

                        {/* Quick Amount Chips */}
                        <Stack direction="row" flexWrap="wrap" gap={0.8}>
                            {QUICK_AMOUNTS.map((q) => (
                                <Box
                                    key={q}
                                    onClick={() => setAmount(String(q))}
                                    sx={{
                                        px: 1.4,
                                        py: 0.5,
                                        borderRadius: '8px',
                                        bgcolor: amount === String(q) ? 'rgba(0, 230, 118, 0.15)' : '#151A23',
                                        border: `1px solid ${amount === String(q) ? '#00E676' : '#262F3F'}`,
                                        cursor: 'pointer',
                                        color: amount === String(q) ? '#00E676' : '#94A3B8',
                                        fontSize: '11px',
                                        fontWeight: 700,
                                        fontVariantNumeric: 'tabular-nums'
                                    }}
                                >
                                    {q.toLocaleString()}
                                </Box>
                            ))}
                        </Stack>

                        {/* Deposit Proof Fields */}
                        {tab === 0 && (
                            <>
                                <Box>
                                    <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#94A3B8', mb: 0.6 }}>
                                        Your {activeMethod.short_name} Phone / Account
                                    </Typography>
                                    <OutlinedInput
                                        fullWidth
                                        value={senderAccount}
                                        onChange={(e) => setSenderAccount(e.target.value)}
                                        placeholder="e.g. +251 912 345 678"
                                        sx={{
                                            height: 44,
                                            borderRadius: '10px',
                                            bgcolor: '#0A0E15',
                                            color: '#F1F5F9',
                                            fontSize: '13px',
                                            '& fieldset': { borderColor: '#1E2638' }
                                        }}
                                    />
                                </Box>
                                <Box>
                                    <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#94A3B8', mb: 0.6 }}>
                                        Transaction Reference / Receipt ID *
                                    </Typography>
                                    <OutlinedInput
                                        fullWidth
                                        value={referenceId}
                                        onChange={(e) => setReferenceId(e.target.value)}
                                        placeholder="e.g. BHG719X8Q2"
                                        sx={{
                                            height: 44,
                                            borderRadius: '10px',
                                            bgcolor: '#0A0E15',
                                            color: '#F1F5F9',
                                            fontSize: '13px',
                                            '& fieldset': { borderColor: '#1E2638' }
                                        }}
                                    />
                                </Box>
                            </>
                        )}

                        {/* Withdraw Destination Fields */}
                        {tab === 1 && (
                            <>
                                <Box>
                                    <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#94A3B8', mb: 0.6 }}>
                                        Recipient {activeMethod.short_name} Phone / Account *
                                    </Typography>
                                    <OutlinedInput
                                        fullWidth
                                        value={withdrawAddress}
                                        onChange={(e) => setWithdrawAddress(e.target.value)}
                                        placeholder={
                                            selectedMethod === 'TELEBIRR' || selectedMethod === 'MPESA'
                                                ? 'e.g. +251 912 345 678'
                                                : 'e.g. 1000012345678'
                                        }
                                        sx={{
                                            height: 44,
                                            borderRadius: '10px',
                                            bgcolor: '#0A0E15',
                                            color: '#F1F5F9',
                                            fontSize: '13px',
                                            '& fieldset': { borderColor: '#1E2638' }
                                        }}
                                    />
                                </Box>
                                <Box>
                                    <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#94A3B8', mb: 0.6 }}>
                                        Account Holder Name
                                    </Typography>
                                    <OutlinedInput
                                        fullWidth
                                        value={withdrawAccountName}
                                        onChange={(e) => setWithdrawAccountName(e.target.value)}
                                        placeholder="e.g. Abebe Bikila"
                                        sx={{
                                            height: 44,
                                            borderRadius: '10px',
                                            bgcolor: '#0A0E15',
                                            color: '#F1F5F9',
                                            fontSize: '13px',
                                            '& fieldset': { borderColor: '#1E2638' }
                                        }}
                                    />
                                </Box>
                            </>
                        )}

                        {/* Admin Approval Notice */}
                        <Box
                            sx={{
                                p: 1.4,
                                borderRadius: '12px',
                                bgcolor: 'rgba(255, 179, 0, 0.06)',
                                border: '1px solid rgba(255, 179, 0, 0.28)'
                            }}
                        >
                            <Stack direction="row" spacing={1} alignItems="center">
                                <IconShieldCheck size="18px" style={{ color: '#FFB300', flexShrink: 0 }} />
                                <Typography sx={{ fontSize: '11px', color: '#CBD5E1', lineHeight: 1.4 }}>
                                    {tab === 0
                                        ? 'All deposits require Admin approval after reference verification before funds are credited.'
                                        : 'All withdrawals are reviewed and approved by Admin. Funds are reserved upon submission and refunded if rejected.'}
                                </Typography>
                            </Stack>
                        </Box>

                        {/* Submit CTA */}
                        <Button
                            fullWidth
                            onClick={tab === 0 ? handleDeposit : handleWithdraw}
                            disabled={loading}
                            sx={{
                                height: 48,
                                borderRadius: '12px',
                                bgcolor: '#00E676',
                                color: '#0B0E14',
                                fontWeight: 900,
                                fontSize: '14px',
                                textTransform: 'uppercase',
                                '&:hover': { bgcolor: '#00C853' }
                            }}
                        >
                            {loading ? (
                                <CircularProgress size={22} sx={{ color: '#0B0E14' }} />
                            ) : tab === 0 ? (
                                `Submit Deposit Request`
                            ) : (
                                `Request Withdrawal`
                            )}
                        </Button>
                    </Stack>
                )}
            </Box>
        </Drawer>
    );
};

export default WalletDrawer;
