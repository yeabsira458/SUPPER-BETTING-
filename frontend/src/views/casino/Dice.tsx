import { useEffect, useState } from 'react';
import { Box, Button, InputAdornment, OutlinedInput, Stack, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material';
import { FormattedMessage } from 'react-intl';
import config from 'config';
import { useDispatch, useSelector } from 'store';
import { ChangePage } from 'store/reducers/menu';
import snackbar from 'utils/snackbar';
import useCasinoPlay from 'hooks/useCasinoPlay';
import VerifyFairModal from 'ui-component/VerifyFairModal';
import darkPanel from 'assets/images/games/darkPanel.png';

const Dice = () => {
    const dispatch = useDispatch();
    const { currency, isLoggedIn } = useSelector((state) => state.auth);
    const { play, loading, lastResult } = useCasinoPlay();
    const [amount, setAmount] = useState<number | string>('');
    const [mode, setMode] = useState(true);
    const [multiplier, setMultiplier] = useState(2);
    const [verifyOpen, setVerifyOpen] = useState(false);

    const numberSpin = (id: string) => {
        const el = document.getElementById(id) as HTMLElement | null;
        if (!el) return { stop: (_d: number, _x: number) => {} };
        const factor = 10 + Math.floor(Math.random() * 10);
        const num = 10;
        const section = 100 / (num + 1);
        let stopValue = 1;
        const spin = (flag?: boolean, x?: number): boolean => {
            let raw = el.style.transform;
            let value = raw ? parseFloat(raw.split('(')[1]) : 0;
            if (flag) {
                const isStop = stopValue === 0 ? 0 : 0.5;
                if (stopValue !== 1 && (value <= stopValue || value - section / factor <= stopValue) && x !== undefined && value >= x * -section && value <= ((x - 0.5 >= 0 ? x - 0.5 : isStop) * -section)) {
                    el.style.transform = `translateY(${stopValue}%)`;
                    stopValue = 1;
                    return true;
                }
                stopValue = Math.floor(value / section) >= -num ? Math.floor(value / section) * section : 0;
            }
            if (value && value <= -(section * num)) { el.style.transform = `translateY(${section}%)`; value = 0; }
            else { value -= section / factor; }
            el.style.transform = `translateY(${value}%)`;
            return false;
        };
        const timer = setInterval(spin, 5);
        return {
            stop: (delay: number, x: number) => setTimeout(() => {
                clearInterval(timer);
                const stopTimer = setInterval(() => { if (spin(true, x)) clearInterval(stopTimer); }, 5);
            }, delay)
        };
    };

    const onPlay = async () => {
        const betAmount = Number(amount);
        if (!betAmount || betAmount < 10) { snackbar('Minimum bet is 10'); return; }
        if (multiplier < 1 || multiplier > 2000) { snackbar('Invalid odds!'); return; }

        const pct = 100 / multiplier;
        const odds = pct - pct * 0.01;
        const target = mode
            ? 10000 - Math.ceil((odds / 100) * 10000)
            : Math.ceil((odds / 100) * 10000);

        const data = await play({ gameId: 'dice', amount: betAmount, mode, multiplier, target });
        if (!data) return;

        const roll = String(data.roll ?? 0).padStart(4, '0').split('');
        numberSpin('scroll1').stop(500, Number(roll[0]));
        numberSpin('scroll2').stop(600, Number(roll[1]));
        numberSpin('scroll3').stop(700, Number(roll[2]));
        numberSpin('scroll4').stop(800, Number(roll[3]));

        const cls = data.status === 'WIN' ? 'text-success' : 'text-danger';
        setTimeout(() => {
            ['scroll1','scroll2','scroll3','scroll4'].forEach(id => {
                const el = document.getElementById(id);
                if (el) el.className = cls;
            });
        }, 1500);
        setTimeout(() => {
            snackbar(data.status === 'WIN' ? `🎉 Won! +${data.profit.toFixed(2)}` : `😞 Lost -${data.amount.toFixed(2)}`);
        }, 2500);
    };

    useEffect(() => { if (currency?.minBet) setAmount(currency.minBet); }, [currency]);

    const digits = [0,1,2,3,4,5,6,7,8,9,0];
    const pct = 100 / multiplier;
    const odds = pct - pct * 0.01;
    const target = mode ? 10000 - Math.ceil((odds / 100) * 10000) : Math.ceil((odds / 100) * 10000);

    return (
        <Stack className="game-container game-dice" sx={{ flexDirection: 'row', '@media (max-width:767px)': { flexDirection: 'column' } }}>
            <Stack sx={{ boxShadow: config.boxShadow, p: 2, width: '300px', '@media (max-width:767px)': { width: '100%' } }}>
                <Typography><FormattedMessage id="Bet Amount" /></Typography>
                <OutlinedInput size="small" type="number" sx={{ boxShadow: config.boxShadow, width: '100%', borderRadius: 1, mt: 1, pr: 0, '& fieldset': { borderWidth: '2px', borderRadius: 1, borderTopRightRadius: 0, borderBottomRightRadius: 0 } }}
                    value={amount || ''} onChange={(e) => setAmount(e.target.value)}
                    endAdornment={<InputAdornment position="end"><Stack direction="row" spacing={0.5} px={1}><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) / 2)}>½</Button><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) * 2)}>2×</Button></Stack></InputAdornment>}
                />
                <Typography sx={{ mt: 1 }}><FormattedMessage id="Odds" /></Typography>
                <OutlinedInput size="small" type="number" sx={{ boxShadow: config.boxShadow, width: '100%', borderRadius: 1, mt: 0.5, '& fieldset': { borderWidth: '2px' } }} value={multiplier || ''} onChange={(e) => setMultiplier(Number(e.target.value))} />
                <Typography sx={{ mt: 1 }}><FormattedMessage id="Game mode" /></Typography>
                <ToggleButtonGroup size="small" color="primary" fullWidth exclusive value={mode} onChange={(_, v) => v !== null && setMode(v)} sx={{ mt: 0.5 }}>
                    <ToggleButton value={true} disabled={loading} sx={{ border: '#343c5b solid 2px' }}><FormattedMessage id="HIGH" /></ToggleButton>
                    <ToggleButton value={false} disabled={loading} sx={{ border: '#343c5b solid 2px' }}><FormattedMessage id="LOW" /></ToggleButton>
                </ToggleButtonGroup>
                {isLoggedIn ? (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} disabled={loading} onClick={onPlay}><FormattedMessage id="Bet" /></Button>
                ) : (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} onClick={() => dispatch(ChangePage('login'))}><FormattedMessage id="Sign in" /></Button>
                )}
                {lastResult && <Button fullWidth variant="outlined" size="small" sx={{ mt: 1, color: '#64748B', borderColor: '#1E2A3A' }} onClick={() => setVerifyOpen(true)}>🔍 Verify Fair Seed</Button>}
            </Stack>
            <Stack sx={{ background: '#181D2D', width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                <Box className="game-content game-content-dice game-type-local">
                    <Box className="slots">
                        <Box className="target">{mode ? '>' : '<'} {target}</Box>
                        <img src={darkPanel} alt="slot panel" className="slot-panel" />
                        <Box className="slotcontainer">
                            {['scroll1','scroll2','scroll3','scroll4'].map(id => (
                                <Box key={id} className="slot"><Box id={id}>{digits.map((d,i) => <Box key={i}>{d}</Box>)}</Box></Box>
                            ))}
                        </Box>
                    </Box>
                </Box>
            </Stack>
            <VerifyFairModal open={verifyOpen} onClose={() => setVerifyOpen(false)} roundId={lastResult?.round_id ?? null} serverSeedHash={lastResult?.server_seed_hash} />
        </Stack>
    );
};
export default Dice;
