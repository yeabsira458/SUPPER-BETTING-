import { useEffect, useState } from 'react';
import { Box, Button, InputAdornment, OutlinedInput, Stack, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material';
import { FormattedMessage } from 'react-intl';
import gsap from 'gsap';
import config from 'config';
import { useDispatch, useSelector } from 'store';
import { ChangePage } from 'store/reducers/menu';
import snackbar from 'utils/snackbar';
import useCasinoPlay from 'hooks/useCasinoPlay';
import VerifyFairModal from 'ui-component/VerifyFairModal';

const BLUE = 'blue';
const YELLOW = 'yellow';
const colors = [BLUE, YELLOW];

const CoinFlip = () => {
    const dispatch = useDispatch();
    const { currency, isLoggedIn } = useSelector((state) => state.auth);
    const { play, loading, lastResult } = useCasinoPlay();
    const [amount, setAmount] = useState<number | string>('');
    const [color, setColor] = useState('blue');
    const [verifyOpen, setVerifyOpen] = useState(false);

    const onPlay = async () => {
        const betAmount = Number(amount);
        if (!betAmount || betAmount < 10) { snackbar('Minimum bet is 10'); return; }
        const data = await play({ gameId: 'coinflip', amount: betAmount, color });
        if (!data) return;

        const side = data.index === 0 ? 'blue' : 'yellow';
        const coin = document.querySelector('[data-coin]') as HTMLElement;
        if (coin) {
            coin.className = `coin ${side}`;
            const tl = gsap.timeline();
            tl.set('.game-content-coinflip', { perspective: 400, transformStyle: 'preserve-3d' });
            tl.fromTo('[data-coin]', { rotationY: -720 }, { duration: 0.4, rotationY: -190, z: 120, ease: 'power2.out' });
            tl.to('[data-coin]', { duration: 0.1, rotationY: -170 });
            tl.to('[data-coin]', { duration: 0.4, rotationY: 0, z: -15, ease: 'power2.in' });
        }
        const msg = data.status === 'WIN'
            ? `🎉 You won! +${data.profit.toFixed(2)}`
            : `😞 You lost -${data.amount.toFixed(2)}`;
        snackbar(msg);
    };

    useEffect(() => { if (currency?.minBet) setAmount(currency.minBet); }, [currency]);

    return (
        <Stack className="game-container game-coinflip" sx={{ flexDirection: 'row', '@media (max-width:767px)': { flexDirection: 'column' } }}>
            <Stack sx={{ boxShadow: config.boxShadow, p: 2, width: '300px', '@media (max-width:767px)': { width: '100%' } }}>
                <Typography><FormattedMessage id="Bet Amount" /></Typography>
                <OutlinedInput
                    size="small" type="number"
                    sx={{ boxShadow: config.boxShadow, width: '100%', borderRadius: 1, mt: 1, pr: 0, '& fieldset': { borderWidth: '2px', borderRadius: 1, borderTopRightRadius: 0, borderBottomRightRadius: 0 } }}
                    value={amount || ''}
                    onChange={(e) => setAmount(e.target.value)}
                    endAdornment={
                        <InputAdornment position="end">
                            <Stack direction="row" spacing={0.5} px={1}>
                                <Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) / 2)}>½</Button>
                                <Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) * 2)}>2×</Button>
                            </Stack>
                        </InputAdornment>
                    }
                />
                <Stack direction="row" mt={1}>
                    <ToggleButtonGroup size="small" color="primary" fullWidth exclusive value={color} onChange={(_, v) => v && setColor(v)}>
                        {colors.map((item) => (
                            <ToggleButton key={item} value={item} disabled={loading} sx={{ border: '#343c5b solid 2px', boxShadow: config.boxShadow }}>
                                <FormattedMessage id={item} />
                            </ToggleButton>
                        ))}
                    </ToggleButtonGroup>
                </Stack>
                {isLoggedIn ? (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} disabled={loading || !color} onClick={onPlay}>
                        <FormattedMessage id="Bet" />
                    </Button>
                ) : (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} onClick={() => dispatch(ChangePage('login'))}>
                        <FormattedMessage id="Sign in" />
                    </Button>
                )}
                {lastResult && (
                    <Button fullWidth variant="outlined" size="small" sx={{ mt: 1, color: '#64748B', borderColor: '#1E2A3A' }} onClick={() => setVerifyOpen(true)}>
                        🔍 Verify Fair Seed
                    </Button>
                )}
            </Stack>
            <Stack sx={{ background: '#181D2D', width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                <Box className="game-content game-content-coinflip">
                    <Box className="coin front" data-coin>
                        <Box className="front" /><Box className="back" />
                    </Box>
                </Box>
            </Stack>
            <VerifyFairModal open={verifyOpen} onClose={() => setVerifyOpen(false)} roundId={lastResult?.round_id ?? null} serverSeedHash={lastResult?.server_seed_hash} />
        </Stack>
    );
};

export default CoinFlip;
