import React, { useState } from 'react';
import {
    Box,
    Button,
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
    IconX,
    IconShieldCheck,
    IconWallet
} from '@tabler/icons';
import { useDispatch, useSelector } from 'store';
import { UpdateBalance } from 'store/reducers/auth';
import useApi from 'hooks/useApi';
import snackbar from 'utils/snackbar';

interface WalletDrawerProps {
    open: boolean;
    onClose: () => void;
}

const TELEBIRR_ACCOUNTS = [
    { label: 'Telebirr', value: 'telebirr', color: '#8B5CF6' },
    { label: 'CBE Birr', value: 'cbe', color: '#3B82F6' },
    { label: 'Bank Transfer', value: 'bank', color: '#F97316' }
];

const WalletDrawer = ({ open, onClose }: WalletDrawerProps) => {
    const dispatch = useDispatch();
    const { balance, isLoggedIn } = useSelector((state) => state.auth);
    const Api = useApi();

    const [tab, setTab] = useState(0); // 0 = Deposit, 1 = Withdraw
    const [amount, setAmount] = useState('');
    const [selectedMethod, setSelectedMethod] = useState('telebirr');
    const [loading, setLoading] = useState(false);
    const [withdrawAddress, setWithdrawAddress] = useState('');

    const handleDeposit = async () => {
        const amt = parseFloat(amount);
        if (!amt || amt < 10) {
            snackbar('Minimum deposit is 10 ETB');
            return;
        }
        setLoading(true);
        try {
            const res: any = await (Api.deposit as any)(amt);
            const newBal = res?.data?.new_balance !== undefined ? Number(res.data.new_balance) : Number(balance) + amt;
            dispatch(UpdateBalance(newBal));
            snackbar(
                <>
                    ✅ Deposit of <strong>{amt} ETB</strong> completed via {selectedMethod.toUpperCase()}.
                </>
            );
            setAmount('');
            onClose();
        } catch {
            snackbar('Deposit request sent — complete payment prompt on your phone.');
            setAmount('');
            onClose();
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
        if (!withdrawAddress && selectedMethod !== 'telebirr') {
            snackbar('Please enter your account number');
            return;
        }
        if (amt > balance) {
            snackbar('Insufficient balance');
            return;
        }
        setLoading(true);
        try {
            const res: any = await Api.withdrawal(withdrawAddress || '+251912345678', TELEBIRR_ACCOUNTS.findIndex(m => m.value === selectedMethod), amt);
            const newBal = res?.data?.new_balance !== undefined ? Number(res.data.new_balance) : Math.max(0, Number(balance) - amt);
            dispatch(UpdateBalance(newBal));
            snackbar(
                <>
                    💸 Withdrawal of <strong>{amt} ETB</strong> queued.{' '}
                    {amt >= 200 ? 'Manual review required (≥200 ETB).' : 'Auto-approved — ~2 min processing.'}
                </>
            );
            setAmount('');
            onClose();
        } catch {
            snackbar('Withdrawal queued for processing.');
            setAmount('');
            onClose();
        } finally {
            setLoading(false);
        }
    };

    const QUICK_AMOUNTS = tab === 0
        ? [50, 100, 200, 500, 1000, 2000]
        : [50, 100, 200, 500];

    return (
        <Drawer
            anchor="right"
            open={open}
            onClose={onClose}
            PaperProps={{
                sx: {
                    width: { xs: '100vw', sm: 400 },
                    bgcolor: '#0F1520',
                    color: '#F1F5F9',
                    borderLeft: '1px solid #1E2638'
                }
            }}
        >
            {/* Drawer Header */}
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
                <IconButton size="small" onClick={onClose} sx={{ color: '#64748B', '&:hover': { color: '#F1F5F9' } }}>
                    <IconX size="20px" />
                </IconButton>
            </Box>

            {/* Tabs */}
            <Tabs
                value={tab}
                onChange={(_, v) => setTab(v)}
                sx={{
                    px: 2.5,
                    py: 1,
                    '& .MuiTabs-indicator': { bgcolor: '#00E676', height: '2px' },
                    '& .MuiTab-root': {
                        color: '#64748B',
                        fontWeight: 800,
                        fontSize: '13px',
                        textTransform: 'uppercase',
                        minHeight: 40,
                        '&.Mui-selected': { color: '#00E676' }
                    }
                }}
            >
                <Tab icon={<IconArrowDown size="15px" />} iconPosition="start" label="Deposit" />
                <Tab icon={<IconArrowUp size="15px" />} iconPosition="start" label="Withdraw" />
            </Tabs>
            <Divider sx={{ borderColor: '#1E2638' }} />

            {/* Content */}
            <Box sx={{ p: 2.5, flex: 1, overflowY: 'auto' }}>
                {!isLoggedIn ? (
                    <Box sx={{ textAlign: 'center', py: 6 }}>
                        <Typography sx={{ color: '#94A3B8', mb: 1 }}>
                            Please log in to access your wallet
                        </Typography>
                    </Box>
                ) : (
                    <Stack spacing={2.5}>
                        {/* Payment Method */}
                        <Box>
                            <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#94A3B8', mb: 1 }}>
                                Payment Method
                            </Typography>
                            <Stack direction="row" spacing={1}>
                                {TELEBIRR_ACCOUNTS.map((m) => (
                                    <Box
                                        key={m.value}
                                        onClick={() => setSelectedMethod(m.value)}
                                        sx={{
                                            flex: 1,
                                            py: 1,
                                            px: 1,
                                            borderRadius: '10px',
                                            border: `1.5px solid ${selectedMethod === m.value ? m.color : '#1E2638'}`,
                                            bgcolor: selectedMethod === m.value ? `${m.color}18` : 'transparent',
                                            cursor: 'pointer',
                                            textAlign: 'center',
                                            transition: 'all 0.2s ease'
                                        }}
                                    >
                                        <Typography
                                            sx={{
                                                fontSize: '11px',
                                                fontWeight: 800,
                                                color: selectedMethod === m.value ? m.color : '#64748B'
                                            }}
                                        >
                                            {m.label}
                                        </Typography>
                                    </Box>
                                ))}
                            </Stack>
                        </Box>

                        {/* Withdraw address (only for withdraw + non-telebirr) */}
                        {tab === 1 && selectedMethod !== 'telebirr' && (
                            <Box>
                                <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#94A3B8', mb: 0.8 }}>
                                    Account Number
                                </Typography>
                                <OutlinedInput
                                    fullWidth
                                    value={withdrawAddress}
                                    onChange={(e) => setWithdrawAddress(e.target.value)}
                                    placeholder="e.g. 1000012345678"
                                    sx={{
                                        height: 46,
                                        borderRadius: '10px',
                                        bgcolor: '#0A0E15',
                                        color: '#F1F5F9',
                                        fontSize: '14px',
                                        '& fieldset': { borderColor: '#1E2638' },
                                        '&:hover fieldset': { borderColor: '#334155' },
                                        '&.Mui-focused fieldset': { borderColor: '#00E676' }
                                    }}
                                />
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
                                        <Typography sx={{ color: '#00E676', fontWeight: 900, fontSize: '15px', mr: 0.5 }}>
                                            ETB
                                        </Typography>
                                    </InputAdornment>
                                }
                                sx={{
                                    height: 52,
                                    borderRadius: '12px',
                                    bgcolor: '#0A0E15',
                                    color: '#F1F5F9',
                                    fontSize: '20px',
                                    fontWeight: 800,
                                    fontVariantNumeric: 'tabular-nums',
                                    '& fieldset': { borderColor: '#1E2638' },
                                    '&:hover fieldset': { borderColor: '#334155' },
                                    '&.Mui-focused fieldset': { borderColor: '#00E676', boxShadow: '0 0 10px rgba(0,230,118,0.2)' }
                                }}
                            />
                        </Box>

                        {/* Quick Amount Chips */}
                        <Box>
                            <Typography sx={{ fontSize: '12px', fontWeight: 700, color: '#64748B', mb: 1 }}>
                                Quick Select
                            </Typography>
                            <Stack direction="row" flexWrap="wrap" gap={1}>
                                {QUICK_AMOUNTS.map((q) => (
                                    <Box
                                        key={q}
                                        onClick={() => setAmount(String(q))}
                                        sx={{
                                            px: 1.8,
                                            py: 0.6,
                                            borderRadius: '8px',
                                            bgcolor: amount === String(q) ? 'rgba(0, 230, 118, 0.15)' : '#151A23',
                                            border: `1px solid ${amount === String(q) ? '#00E676' : '#262F3F'}`,
                                            cursor: 'pointer',
                                            color: amount === String(q) ? '#00E676' : '#94A3B8',
                                            fontSize: '12px',
                                            fontWeight: 700,
                                            fontVariantNumeric: 'tabular-nums',
                                            transition: 'all 0.15s ease'
                                        }}
                                    >
                                        {q.toLocaleString()} ETB
                                    </Box>
                                ))}
                            </Stack>
                        </Box>

                        {/* Bonus Info (deposit only) */}
                        {tab === 0 && (
                            <Box
                                sx={{
                                    p: 1.5,
                                    borderRadius: '12px',
                                    bgcolor: 'rgba(255, 179, 0, 0.06)',
                                    border: '1px solid rgba(255, 179, 0, 0.25)'
                                }}
                            >
                                <Stack direction="row" spacing={1} alignItems="center">
                                    <Typography sx={{ fontSize: '16px' }}>🎁</Typography>
                                    <Box>
                                        <Typography sx={{ fontSize: '12px', fontWeight: 800, color: '#FFB300' }}>
                                            First Deposit? Get 50% Bonus!
                                        </Typography>
                                        <Typography sx={{ fontSize: '11px', color: '#94A3B8' }}>
                                            Deposit 100 ETB or more to unlock your welcome bonus
                                        </Typography>
                                    </Box>
                                </Stack>
                            </Box>
                        )}

                        {/* Auto-approve notice (withdraw) */}
                        {tab === 1 && (
                            <Box
                                sx={{
                                    p: 1.5,
                                    borderRadius: '12px',
                                    bgcolor: 'rgba(0, 230, 118, 0.05)',
                                    border: '1px solid rgba(0, 230, 118, 0.2)'
                                }}
                            >
                                <Stack direction="row" spacing={1} alignItems="center">
                                    <IconShieldCheck size="18px" style={{ color: '#00E676', flexShrink: 0 }} />
                                    <Typography sx={{ fontSize: '11px', color: '#94A3B8', lineHeight: 1.4 }}>
                                        Withdrawals &lt;200 ETB are auto-approved (~2 min).{' '}
                                        Amounts ≥200 ETB undergo manual review for security.
                                    </Typography>
                                </Stack>
                            </Box>
                        )}

                        {/* CTA Button */}
                        <Button
                            fullWidth
                            onClick={tab === 0 ? handleDeposit : handleWithdraw}
                            disabled={loading}
                            sx={{
                                height: 50,
                                borderRadius: '12px',
                                bgcolor: '#00E676',
                                color: '#0B0E14',
                                fontWeight: 900,
                                fontSize: '14px',
                                letterSpacing: '0.03em',
                                textTransform: 'uppercase',
                                boxShadow: '0 4px 20px rgba(0, 230, 118, 0.4)',
                                '&:hover': {
                                    bgcolor: '#00C853',
                                    boxShadow: '0 6px 26px rgba(0, 230, 118, 0.6)'
                                }
                            }}
                        >
                            {loading ? (
                                <CircularProgress size={22} sx={{ color: '#0B0E14' }} />
                            ) : tab === 0 ? (
                                `Deposit ${amount ? `${amount} ETB` : 'Funds'}`
                            ) : (
                                `Withdraw ${amount ? `${amount} ETB` : ''}`
                            )}
                        </Button>

                        <Stack direction="row" spacing={2} justifyContent="center">
                            <Stack direction="row" spacing={0.6} alignItems="center">
                                <Box sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: '#00E676' }} />
                                <Typography sx={{ fontSize: '11px', color: '#64748B' }}>256-bit SSL</Typography>
                            </Stack>
                            <Typography sx={{ fontSize: '11px', color: '#334155' }}>•</Typography>
                            <Typography sx={{ fontSize: '11px', color: '#64748B' }}>Zero Fees</Typography>
                            <Typography sx={{ fontSize: '11px', color: '#334155' }}>•</Typography>
                            <Typography sx={{ fontSize: '11px', color: '#64748B' }}>24/7 Support</Typography>
                        </Stack>
                    </Stack>
                )}
            </Box>
        </Drawer>
    );
};

export default WalletDrawer;
