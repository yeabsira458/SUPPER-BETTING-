import { useEffect, useState } from 'react';
import { Box, Button, InputAdornment, OutlinedInput, Stack, Typography } from '@mui/material';
import { FormattedMessage } from 'react-intl';
import classnames from 'classnames';
import config from 'config';
import { useDispatch, useSelector } from 'store';
import { ChangePage } from 'store/reducers/menu';
import snackbar from 'utils/snackbar';
import { chain, Random } from 'utils/games';
import useCasinoPlay from 'hooks/useCasinoPlay';
import VerifyFairModal from 'ui-component/VerifyFairModal';
import Gem from 'assets/images/games/gem.svg';

const kenoOdds: Record<number, number[]> = {
    1: [0, 1.8], 2: [0, 1.96, 3.6], 3: [0, 1.1, 1.38, 24],
    4: [0, 0, 2.1, 7.8, 88.6], 5: [0, 0, 1.5, 4, 12, 292],
    6: [0, 0, 1.1, 1.85, 6, 100, 600], 7: [0, 0, 1.1, 1.6, 3.2, 14, 200, 700],
    8: [0, 0, 1.1, 1.4, 2, 5, 39, 100, 800], 9: [0, 0, 1.1, 1.3, 1.6, 2.3, 7, 40, 200, 900],
    10: [0, 0, 1.1, 1.2, 1.3, 1.4, 2.6, 10, 30, 200, 1000]
};

const Keno = () => {
    const dispatch = useDispatch();
    const { currency, isLoggedIn } = useSelector((state) => state.auth);
    const { play, loading, lastResult } = useCasinoPlay();
    const [amount, setAmount] = useState<number | string>('');
    const [selected, setSelected] = useState<number[]>([]);
    const [response, setResponse] = useState<number[]>([]);
    const [verifyOpen, setVerifyOpen] = useState(false);
    const [autoPickInProcess, setAutoPickInProcess] = useState(false);

    const onPlay = async () => {
        const betAmount = Number(amount);
        if (!betAmount || betAmount < 10) { snackbar('Minimum bet is 10'); return; }
        if (!selected.length) { snackbar('Pick at least 1 number'); return; }
        setResponse([]);
        const data = await play({ gameId: 'keno', amount: betAmount, selected });
        if (!data || !data.picked) return;
        chain(10, 100, (i: number) => {
            setResponse(data.picked!.slice(0, i));
            if (i === 9) snackbar(data.status === 'WIN' ? `🎉 Won! +${data.profit.toFixed(2)}` : `😞 Lost -${data.amount.toFixed(2)}`);
        });
    };

    const tileClick = (n: number) => {
        if (selected.length >= 10 && !selected.includes(n)) return;
        setSelected(prev => prev.includes(n) ? prev.filter(e => e !== n) : [...prev, n]);
    };

    const onAutoPick = () => {
        if (autoPickInProcess) return;
        setAutoPickInProcess(true);
        setSelected([]);
        const picked: number[] = [];
        while (picked.length < 10) { const r = Random(1, 40); if (!picked.includes(r)) picked.push(r); }
        chain(10, 100, (i: number) => { setSelected(picked.slice(0, i)); if (i === 9) setAutoPickInProcess(false); });
    };

    useEffect(() => { if (currency?.minBet) setAmount(currency.minBet); }, [currency]);

    return (
        <Stack className="game-container game-keno" sx={{ flexDirection: 'row', '@media (max-width:767px)': { flexDirection: 'column' } }}>
            <Stack sx={{ boxShadow: config.boxShadow, p: 2, width: '300px', '@media (max-width:767px)': { width: '100%' } }}>
                <Typography><FormattedMessage id="Bet Amount" /></Typography>
                <OutlinedInput size="small" type="number" sx={{ boxShadow: config.boxShadow, width: '100%', borderRadius: 1, mt: 1, pr: 0, '& fieldset': { borderWidth: '2px', borderRadius: 1, borderTopRightRadius: 0, borderBottomRightRadius: 0 } }}
                    value={amount || ''} onChange={(e) => setAmount(e.target.value)}
                    endAdornment={<InputAdornment position="end"><Stack direction="row" spacing={0.5} px={1}><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) / 2)}>½</Button><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) * 2)}>2×</Button></Stack></InputAdornment>}
                />
                <Stack direction="row" mt={1} spacing={1}>
                    <Button fullWidth variant="contained" color="primary" onClick={onAutoPick}><FormattedMessage id="Auto pick" /></Button>
                    <Button fullWidth variant="contained" color="primary" onClick={() => { setSelected([]); setResponse([]); }}><FormattedMessage id="Clear" /></Button>
                </Stack>
                {isLoggedIn ? (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} disabled={loading} onClick={onPlay}><FormattedMessage id="Bet" /></Button>
                ) : (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} onClick={() => dispatch(ChangePage('login'))}><FormattedMessage id="Sign in" /></Button>
                )}
                {lastResult && <Button fullWidth variant="outlined" size="small" sx={{ mt: 1, color: '#64748B', borderColor: '#1E2A3A' }} onClick={() => setVerifyOpen(true)}>🔍 Verify Fair Seed</Button>}
            </Stack>
            <Stack sx={{ background: '#181D2D', width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                <Box className="game-content game-content-keno">
                    <Box className="keno-grid">
                        {Array.from(Array(40).keys()).map((_, idx) => (
                            <Box key={idx} className={classnames({ active: selected.includes(idx+1), selected: response.includes(idx+1) })} onClick={() => tileClick(idx+1)}>
                                <img src={Gem} className="w-100" alt="" /><span>{idx+1}</span>
                            </Box>
                        ))}
                    </Box>
                    {selected.length > 0 && kenoOdds[selected.length] && (
                        <Box className="game-history">
                            {kenoOdds[selected.length].map((item, i) => (
                                <Box key={i} className="history history-keno">
                                    <Box>{item.toFixed(2)}x</Box><Box>{i} <i className="fas fa-square d-none d-lg-inline-block" /></Box>
                                </Box>
                            ))}
                        </Box>
                    )}
                </Box>
            </Stack>
            <VerifyFairModal open={verifyOpen} onClose={() => setVerifyOpen(false)} roundId={lastResult?.round_id ?? null} serverSeedHash={lastResult?.server_seed_hash} />
        </Stack>
    );
};
export default Keno;
