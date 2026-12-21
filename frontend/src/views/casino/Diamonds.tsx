import { useEffect, useState } from 'react';
import { Box, Button, InputAdornment, OutlinedInput, Stack, Typography } from '@mui/material';
import { FormattedMessage } from 'react-intl';
import gsap from 'gsap';
import config, { BASE_URL } from 'config';
import { useDispatch, useSelector } from 'store';
import { ChangePage } from 'store/reducers/menu';
import snackbar from 'utils/snackbar';
import { chain, Random } from 'utils/games';
import useCasinoPlay from 'hooks/useCasinoPlay';
import VerifyFairModal from 'ui-component/VerifyFairModal';

const Diamonds = () => {
    const dispatch = useDispatch();
    const { currency, isLoggedIn } = useSelector((state) => state.auth);
    const { play, loading, lastResult } = useCasinoPlay();
    const [amount, setAmount] = useState<number | string>('');
    const [verifyOpen, setVerifyOpen] = useState(false);

    const setDiamond = (slot: number, color: string, highlight: boolean) => {
        const container = document.querySelector('.game-diamonds');
        const el = container?.querySelector(`[data-diamonds-slot='${slot}']`) as HTMLElement;
        if (!el) return;
        el.className = highlight ? color : '';
        el.className += ' dropShadow';
        const img = document.createElement('img');
        img.src = `${BASE_URL}/diamonds/${color}.svg`;
        el.appendChild(img);
        el.style.display = 'none';
        el.style.opacity = '0';
        setTimeout(() => { el.style.display = ''; el.style.opacity = '1'; }, 10);

        const down = (): void => { gsap.to(`[data-diamonds-slot='${slot}'] img`, { duration: 0.45, y: '+=4px', rotate: 0.2 + Random(1,2)/10, ease: 'sine.out', onComplete: up }); };
        const up = (): void => { gsap.to(`[data-diamonds-slot='${slot}'] img`, { duration: 0.4, y: '-=4px', rotate: 0.1 - Random(1,2)/10, ease: 'sine.out', onComplete: down }); };
        up();
    };

    const clear = () => {
        for (let i = 1; i <= 5; i++) {
            const el = document.querySelector(`[data-diamonds-slot='${i}']`) as HTMLElement;
            if (el) { gsap.killTweensOf(`[data-diamonds-slot='${i}'] img`); el.className = ''; el.innerHTML = `<div class="shadow" data-shadow-id="${i}"></div>`; }
        }
    };

    const onPlay = async () => {
        const betAmount = Number(amount);
        if (!betAmount || betAmount < 10) { snackbar('Minimum bet is 10'); return; }
        clear();
        const data = await play({ gameId: 'diamonds', amount: betAmount });
        if (!data || !data.color) return;
        const colorCount: Record<string,number> = {};
        data.color.forEach(c => { colorCount[c] = (colorCount[c] || 0) + 1; });
        chain(5, 200, (i: number) => {
            const c = data.color![i-1];
            const maxMatch = Math.max(...Object.values(colorCount));
            setDiamond(i, c, colorCount[c] >= 2 && colorCount[c] === maxMatch);
            if (i === 5) snackbar(data.status === 'WIN' ? `💎 Won! +${data.profit.toFixed(2)}` : `😞 Lost -${data.amount.toFixed(2)}`);
        });
    };

    useEffect(() => { if (currency?.minBet) setAmount(currency.minBet); }, [currency]);

    return (
        <Stack className="game-container game-diamonds" sx={{ flexDirection: 'row', '@media (max-width:767px)': { flexDirection: 'column' } }}>
            <Stack sx={{ boxShadow: config.boxShadow, p: 2, width: '300px', '@media (max-width:767px)': { width: '100%' } }}>
                <Typography><FormattedMessage id="Bet Amount" /></Typography>
                <OutlinedInput size="small" type="number" sx={{ boxShadow: config.boxShadow, width: '100%', borderRadius: 1, mt: 1, pr: 0, '& fieldset': { borderWidth: '2px', borderRadius: 1, borderTopRightRadius: 0, borderBottomRightRadius: 0 } }}
                    value={amount || ''} onChange={(e) => setAmount(e.target.value)}
                    endAdornment={<InputAdornment position="end"><Stack direction="row" spacing={0.5} px={1}><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) / 2)}>½</Button><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) * 2)}>2×</Button></Stack></InputAdornment>}
                />
                {isLoggedIn ? (
                    <Button disabled={loading} fullWidth variant="contained" color="primary" sx={{ mt: 1 }} onClick={onPlay}><FormattedMessage id="Bet" /></Button>
                ) : (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} onClick={() => dispatch(ChangePage('login'))}><FormattedMessage id="Sign in" /></Button>
                )}
                {lastResult && <Button fullWidth variant="outlined" size="small" sx={{ mt: 1, color: '#64748B', borderColor: '#1E2A3A' }} onClick={() => setVerifyOpen(true)}>🔍 Verify Fair Seed</Button>}
            </Stack>
            <Stack sx={{ background: '#181D2D', width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                <Box className="game-content game-content-diamonds">
                    <Box className="diamonds-grid">
                        {[1,2,3,4,5].map(i => (
                            <Box key={i} data-diamonds-slot={i}><Box className="shadow" data-shadow-id={i} /></Box>
                        ))}
                    </Box>
                </Box>
            </Stack>
            <VerifyFairModal open={verifyOpen} onClose={() => setVerifyOpen(false)} roundId={lastResult?.round_id ?? null} serverSeedHash={lastResult?.server_seed_hash} />
        </Stack>
    );
};
export default Diamonds;
