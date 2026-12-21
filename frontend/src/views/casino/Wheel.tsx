import { useEffect, useRef, useState } from 'react';
import { Box, Button, InputAdornment, OutlinedInput, Stack, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material';
import { FormattedMessage } from 'react-intl';
import config from 'config';
import { useDispatch, useSelector } from 'store';
import { ChangePage } from 'store/reducers/menu';
import snackbar from 'utils/snackbar';
import useCasinoPlay from 'hooks/useCasinoPlay';
import VerifyFairModal from 'ui-component/VerifyFairModal';

const colors1 = [
    { color: 'black', value: 2 },
    { color: 'green', value: 14 },
    { color: 'red', value: 2 }
];
const colors2 = [
    { color: 'black', value: 2 },
    { color: 'red', value: 3 },
    { color: 'green', value: 5 },
    { color: 'yellow', value: 50 }
];

const Wheel = () => {
    const dispatch = useDispatch();
    const { currency, isLoggedIn } = useSelector((state) => state.auth);
    const { play, loading, lastResult } = useCasinoPlay();
    const [mode, setMode] = useState(true);
    const [amount, setAmount] = useState<number | string>('');
    const [color, setColor] = useState('black');
    const [verifyOpen, setVerifyOpen] = useState(false);
    const wheelRef = useRef<HTMLDivElement>(null);

    const onPlay = async () => {
        const betAmount = Number(amount);
        if (!betAmount || betAmount < 10) { snackbar('Minimum bet is 10'); return; }
        const data = await play({ gameId: 'wheel', amount: betAmount, color, mode });
        if (!data) return;
        // Spin animation: rotate wheel to show result index
        if (wheelRef.current) {
            const slots = mode ? 15 : 56;
            const slotAngle = 360 / slots;
            const targetAngle = 360 * 5 + (data.index ?? 0) * slotAngle;
            wheelRef.current.style.transition = 'transform 3s cubic-bezier(0.17,0.67,0.12,0.99)';
            wheelRef.current.style.transform = `rotate(${targetAngle}deg)`;
        }
        setTimeout(() => {
            snackbar(data.status === 'WIN' ? `🎡 Won! +${data.profit.toFixed(2)}` : `😞 Lost -${data.amount.toFixed(2)}`);
        }, 3000);
    };

    const onMode = (_: any, v: boolean) => {
        if (v === null) return;
        setMode(v);
        setColor(v ? colors1[0].color : colors2[0].color);
    };

    useEffect(() => { if (currency?.minBet) setAmount(currency.minBet); }, [currency]);

    return (
        <Stack className="game-container game-wheel" sx={{ flexDirection: 'row', '@media (max-width:767px)': { flexDirection: 'column' } }}>
            <Stack sx={{ boxShadow: config.boxShadow, p: 2, width: '300px', '@media (max-width:767px)': { width: '100%' } }}>
                <Typography><FormattedMessage id="Bet Amount" /></Typography>
                <OutlinedInput size="small" type="number" sx={{ boxShadow: config.boxShadow, width: '100%', borderRadius: 1, mt: 1, pr: 0, '& fieldset': { borderWidth: '2px', borderRadius: 1, borderTopRightRadius: 0, borderBottomRightRadius: 0 } }}
                    value={amount || ''} onChange={(e) => setAmount(e.target.value)}
                    endAdornment={<InputAdornment position="end"><Stack direction="row" spacing={0.5} px={1}><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) / 2)}>½</Button><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) * 2)}>2×</Button></Stack></InputAdornment>}
                />
                <Typography sx={{ mt: 1 }}><FormattedMessage id="Color" /></Typography>
                <ToggleButtonGroup size="small" color="primary" fullWidth exclusive value={color} onChange={(_, v) => v && setColor(v)} sx={{ mt: 0.5 }}>
                    {(mode ? colors1 : colors2).map((item) => (
                        <ToggleButton key={item.color} value={item.color} disabled={loading} sx={{ color: item.color === 'black' ? '#fff' : item.color, border: '#343c5b solid 2px' }}>
                            x{item.value.toFixed(2)}
                        </ToggleButton>
                    ))}
                </ToggleButtonGroup>
                <Typography sx={{ mt: 1 }}><FormattedMessage id="Game mode" /></Typography>
                <ToggleButtonGroup size="small" color="primary" fullWidth exclusive value={mode} onChange={onMode} sx={{ mt: 0.5 }}>
                    <ToggleButton value={true} disabled={loading} sx={{ border: '#343c5b solid 2px' }}><FormattedMessage id="Double" /></ToggleButton>
                    <ToggleButton value={false} disabled={loading} sx={{ border: '#343c5b solid 2px' }}>X50</ToggleButton>
                </ToggleButtonGroup>
                {isLoggedIn ? (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} disabled={loading} onClick={onPlay}><FormattedMessage id="Bet" /></Button>
                ) : (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} onClick={() => dispatch(ChangePage('login'))}><FormattedMessage id="Sign in" /></Button>
                )}
                {lastResult && <Button fullWidth variant="outlined" size="small" sx={{ mt: 1, color: '#64748B', borderColor: '#1E2A3A' }} onClick={() => setVerifyOpen(true)}>🔍 Verify Fair Seed</Button>}
            </Stack>
            <Stack sx={{ background: '#181D2D', width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                <Box className="game-content game-content-wheel">
                    <Box className="wheel-container">
                        <Box ref={wheelRef} className="wheel" sx={{ width: 300, height: 300, borderRadius: '50%', border: '8px solid rgba(255,255,255,0.1)', display: 'flex', alignItems: 'center', justifyContent: 'center', background: 'conic-gradient(#272933 0deg, #E7586A 24deg, #272933 48deg, #E7586A 72deg, #272933 96deg, #7FBD35 120deg, #272933 144deg, #E7586A 168deg, #272933 192deg, #E7586A 216deg, #272933 240deg, #E7586A 264deg, #272933 288deg, #E7586A 312deg, #272933 336deg, #272933 360deg)' }}>
                            <Box sx={{ width: 20, height: 20, borderRadius: '50%', bgcolor: '#fff' }} />
                        </Box>
                    </Box>
                </Box>
            </Stack>
            <VerifyFairModal open={verifyOpen} onClose={() => setVerifyOpen(false)} roundId={lastResult?.round_id ?? null} serverSeedHash={lastResult?.server_seed_hash} />
        </Stack>
    );
};
export default Wheel;
