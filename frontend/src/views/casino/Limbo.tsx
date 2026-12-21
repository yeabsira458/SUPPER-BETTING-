import { useEffect, useState } from 'react';
import { Box, Button, InputAdornment, OutlinedInput, Stack, Typography } from '@mui/material';
import { FormattedMessage } from 'react-intl';
import config from 'config';
import { useDispatch, useSelector } from 'store';
import { ChangePage } from 'store/reducers/menu';
import snackbar from 'utils/snackbar';
import useCasinoPlay from 'hooks/useCasinoPlay';
import VerifyFairModal from 'ui-component/VerifyFairModal';
import Limbo1 from 'assets/images/games/limbo1.png';
import Limbo2 from 'assets/images/games/limbo2.png';
import Rocket from 'assets/images/games/rocket.png';
import Mountain from 'assets/images/games/mountain.png';

const Limbo = () => {
    const dispatch = useDispatch();
    const { currency, isLoggedIn } = useSelector((state) => state.auth);
    const { play, loading, lastResult } = useCasinoPlay();
    const [multiplier, setMultiplier] = useState<number | string>(2);
    const [amount, setAmount] = useState<number | string>('');
    const [displayPayout, setDisplayPayout] = useState(1);
    const [verifyOpen, setVerifyOpen] = useState(false);

    const onPlay = async () => {
        const betAmount = Number(amount);
        if (!betAmount || betAmount < 10) { snackbar('Minimum bet is 10'); return; }
        const data = await play({ gameId: 'limbo', amount: betAmount, multiplier: Number(multiplier) });
        if (!data) return;
        setDisplayPayout(data.result ?? 1);
        const rocketWrap = document.querySelector('.rocket-wrap');
        if (rocketWrap) {
            rocketWrap.classList.add('flying');
            setTimeout(() => {
                rocketWrap.classList.add('boom');
                snackbar(data.status === 'WIN' ? `🚀 Won at ${data.result?.toFixed(2)}x!` : `💥 Crashed at ${data.result?.toFixed(2)}x`);
                setTimeout(() => {
                    rocketWrap.classList.remove('flying', 'boom');
                }, 400);
            }, 200);
        }
    };

    useEffect(() => { if (currency?.minBet) setAmount(currency.minBet); }, [currency]);

    return (
        <Stack className="game-container game-limbo" sx={{ flexDirection: 'row', '@media (max-width:767px)': { flexDirection: 'column' } }}>
            <Stack sx={{ boxShadow: config.boxShadow, p: 2, width: '300px', '@media (max-width:767px)': { width: '100%' } }}>
                <Typography><FormattedMessage id="Bet Amount" /></Typography>
                <OutlinedInput size="small" type="number" sx={{ boxShadow: config.boxShadow, width: '100%', borderRadius: 1, mt: 1, pr: 0, '& fieldset': { borderWidth: '2px', borderRadius: 1, borderTopRightRadius: 0, borderBottomRightRadius: 0 } }}
                    value={amount || ''} onChange={(e) => setAmount(e.target.value)}
                    endAdornment={<InputAdornment position="end"><Stack direction="row" spacing={0.5} px={1}><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) / 2)}>½</Button><Button sx={{ background: '#343c5b', width: 25, height: 25, minWidth: 'auto' }} onClick={() => setAmount(Number(amount) * 2)}>2×</Button></Stack></InputAdornment>}
                />
                <Typography sx={{ mt: 1 }}><FormattedMessage id="Tagert" /></Typography>
                <OutlinedInput size="small" type="number" sx={{ boxShadow: config.boxShadow, width: '100%', borderRadius: 1, mt: 0.5, '& fieldset': { borderWidth: '2px' } }} value={multiplier || ''} onChange={(e) => setMultiplier(e.target.value)} />
                {isLoggedIn ? (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} disabled={loading} onClick={onPlay}><FormattedMessage id="Bet" /></Button>
                ) : (
                    <Button fullWidth variant="contained" color="primary" sx={{ mt: 1 }} onClick={() => dispatch(ChangePage('login'))}><FormattedMessage id="Sign in" /></Button>
                )}
                {lastResult && <Button fullWidth variant="outlined" size="small" sx={{ mt: 1, color: '#64748B', borderColor: '#1E2A3A' }} onClick={() => setVerifyOpen(true)}>🔍 Verify Fair Seed</Button>}
            </Stack>
            <Stack sx={{ background: '#181D2D', width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                <Box className="game-content game-content-limbo">
                    <Box className="limbo-canvas">
                        <img src={Limbo1} className="cloud cloud-r" alt="" />
                        <img src={Limbo2} className="cloud cloud-d" alt="" />
                        <img src={Limbo1} className="cloud cloud-v" alt="" />
                        <img src={Limbo2} className="cloud cloud-g" alt="" />
                        <img src={Mountain} className="limbo-bg" alt="" />
                        <Box className="bg-star show-1"><Box className="l-star e-r" /><Box className="l-star s-p" /><Box className="l-star r-p" /></Box>
                        <Box className="game-rocket notranslate">
                            <Box className="rocket-number">
                                <span className="rocket-payout"><span className="counter">{displayPayout.toFixed(2)}</span>x</span>
                                <Box className="rocket-boom" />
                            </Box>
                            <Box className="rocket-wrap fire">
                                <Box className="rocket-img"><img src={Rocket} alt="" /></Box>
                                <Box className="rocket-fire" />
                            </Box>
                        </Box>
                    </Box>
                </Box>
            </Stack>
            <VerifyFairModal open={verifyOpen} onClose={() => setVerifyOpen(false)} roundId={lastResult?.round_id ?? null} serverSeedHash={lastResult?.server_seed_hash} />
        </Stack>
    );
};
export default Limbo;
