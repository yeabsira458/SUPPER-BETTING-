import { useEffect, useState } from 'react';
import { Box, Button, InputAdornment, OutlinedInput, Stack, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material';
import { FormattedMessage } from 'react-intl';
import config from 'config';
import { useDispatch, useSelector } from 'store';
import { ChangePage } from 'store/reducers/menu';
import snackbar from 'utils/snackbar';
import useCasinoPlay from 'hooks/useCasinoPlay';
import VerifyFairModal from 'ui-component/VerifyFairModal';

const difficulties = ['low', 'medium', 'high'];
const numberPins = [8, 10, 12, 14, 16];

const hex: Record<number, [string, string]> = {
    0: ['#ffc000','#997300'], 1: ['#ffa808','#a16800'], 2: ['#ffa808','#a95b00'],
    3: ['#ff9010','#a95b00'], 4: ['#ff7818','#914209'], 5: ['#ff6020','#b93500'],
    6: ['#ff4827','#c01d00'], 7: ['#ff302f','#c80100'], 8: ['#ff1837','#91071c'], 9: ['#ff003f','#990026']
};
const colorMap: Record<number, [string,string][]> = {
    8: [hex[9],hex[7],hex[4],hex[2],hex[0],hex[2],hex[4],hex[7],hex[9]],
    16: [hex[9],hex[8],hex[7],hex[6],hex[5],hex[4],hex[3],hex[2],hex[1],hex[2],hex[3],hex[4],hex[5],hex[6],hex[7],hex[8],hex[9]]
};
const payoutData: Record<string,Record<number,number[]>> = {
    low:    { 8:[5.6,2.1,1.1,1,0.5,1,1.1,2.1,5.6], 16:[16,9,2,1.4,1.4,1.2,1.1,1,0.5,1,1.1,1.2,1.4,1.4,2,9,16] },
    medium: { 8:[13,3,1.3,0.7,0.4,0.7,1.3,3,13],   16:[110,41,10,5,3,1.5,1,0.5,0.3,0.5,1,1.5,3,5,10,41,110] },
    high:   { 8:[29,4,1.5,0.3,0.2,0.3,1.5,4,29],   16:[1000,130,26,9,4,2,0.3,0.2,0.1,0.2,0.3,2,4,9,26,130,1000] }
};

const Plinko = () => {
    const dispatch = useDispatch();
    const { currency, isLoggedIn } = useSelector((state) => state.auth);
    const { play, loading, lastResult } = useCasinoPlay();
    const [amount, setAmount] = useState<number | string>('');
    const [difficulty, setDifficulty] = useState('low');
    const [pins, setPins] = useState(8);
    const [verifyOpen, setVerifyOpen] = useState(false);

    const onPlay = async () => {
        const betAmount = Number(amount);
        if (!betAmount || betAmount < 10) { snackbar('Minimum bet is 10'); return; }
        const data = await play({ gameId: 'plinko', amount: betAmount, difficulty, pins });
        if (!data) return;
        snackbar(data.status === 'WIN' ? `⚫ Won! +${data.profit.toFixed(2)}` : `😞 Lost -${data.amount.toFixed(2)}`);
    };

    const payoutRow = payoutData[difficulty]?.[pins] ?? payoutData.low[8];
    const cols = colorMap[pins] ?? colorMap[8];

    useEffect(() => { if (currency?.minBet) setAmount(currency.minBet); }, [currency]);

    return (
        <Stack className="game-container game-plinko" sx={{ flexDirection: 'row', '@media (max-width:767px)': { flexDirection: 'column' } }}>
            <Stack sx={{ boxShadow: config.boxShadow, p: 2, width: '300px', '@media (max-width:767px)': { width: '100%' } }}>
                <Typography><FormattedMessage id="Bet Amount" /></Typography>
                <OutlinedInput size="small" type="number" sx={{ boxShadow: config.boxShadow, width: '100%', borderRadius: 1, mt: 1, pr: 0, '& fieldset': { borderWidth: '2px', borderRadius: 1, borderTopRightRadius: 0, borderBottomRightRadius: 0 } }}
                    value={amount || ''} onChange={(e) => setAmount(e.target.value)}
                    endAdornment={<InputAdornment position="end"><Stack direction="row" spacing={0.5} px={1}><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) / 2)}>½</Button><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) * 2)}>2×</Button></Stack></InputAdornment>}
                />
                <ToggleButtonGroup size="small" color="primary" fullWidth exclusive value={difficulty} onChange={(_, v) => v && setDifficulty(v)} sx={{ mt: 1 }}>
                    {difficulties.map(d => <ToggleButton key={d} value={d} disabled={loading} sx={{ border: '#343c5b solid 2px' }}><FormattedMessage id={d} /></ToggleButton>)}
                </ToggleButtonGroup>
                <ToggleButtonGroup size="small" color="primary" fullWidth exclusive value={pins} onChange={(_, v) => v && setPins(v)} sx={{ mt: 1 }}>
                    {numberPins.map(p => <ToggleButton key={p} value={p} disabled={loading} sx={{ border: '#343c5b solid 2px' }}>{p}</ToggleButton>)}
                </ToggleButtonGroup>
                {isLoggedIn ? (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} disabled={loading || !pins || !difficulty} onClick={onPlay}><FormattedMessage id="Bet" /></Button>
                ) : (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} onClick={() => dispatch(ChangePage('login'))}><FormattedMessage id="Sign in" /></Button>
                )}
                {lastResult && <Button fullWidth variant="outlined" size="small" sx={{ mt: 1, color: '#64748B', borderColor: '#1E2A3A' }} onClick={() => setVerifyOpen(true)}>🔍 Verify Fair Seed</Button>}
            </Stack>
            <Stack sx={{ background: '#181D2D', width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                <Box className="game-content game-content-plinko">
                    <Box className="plinkoContainer">
                        <Stack direction="row" justifyContent="center" spacing={0.5} mt={2}>
                            {payoutRow.map((v, i) => (
                                <Box key={i} sx={{ width: 40, height: 28, borderRadius: '4px', bgcolor: cols[i]?.[0] ?? '#ff003f', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 11, fontWeight: 700, color: '#fff' }}>
                                    {v}x
                                </Box>
                            ))}
                        </Stack>
                    </Box>
                </Box>
            </Stack>
            <VerifyFairModal open={verifyOpen} onClose={() => setVerifyOpen(false)} roundId={lastResult?.round_id ?? null} serverSeedHash={lastResult?.server_seed_hash} />
        </Stack>
    );
};
export default Plinko;
