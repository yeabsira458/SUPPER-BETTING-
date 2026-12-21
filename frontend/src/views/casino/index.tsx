import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Box, Card, Skeleton, Stack, Typography } from '@mui/material';
import PlayArrowIcon from '@mui/icons-material/PlayArrow';
import axios from 'utils/axios';
import useConfig from 'hooks/useConfig';
import Transitions from 'ui-component/extended/Transitions';

interface GameMeta {
    id: string;
    name: string;
    icon: string;
    overlay: string;
    type: string;
    status: boolean;
}

const CasinoPage = () => {
    const { boxShadow } = useConfig();
    const navigate = useNavigate();
    const [loading, setLoading] = useState(false);
    const [gameList, setGameList] = useState<GameMeta[]>([]);

    useEffect(() => {
        setLoading(true);
        axios.get('/api/v1/games/list')
            .then(({ data }: { data: GameMeta[] }) => {
                setGameList(data);
                setLoading(false);
            })
            .catch(() => {
                // Fallback static list so the lobby always renders.
                setGameList([
                    { id: 'coinflip',  name: 'Coin Flip',  icon: '🪙', overlay: '', type: 'casino', status: true },
                    { id: 'dice',      name: 'Dice',       icon: '🎲', overlay: '', type: 'casino', status: true },
                    { id: 'wheel',     name: 'Wheel',      icon: '🎡', overlay: '', type: 'casino', status: true },
                    { id: 'plinko',    name: 'Plinko',     icon: '⚫', overlay: '', type: 'casino', status: true },
                    { id: 'limbo',     name: 'Limbo',      icon: '🚀', overlay: '', type: 'casino', status: true },
                    { id: 'keno',      name: 'Keno',       icon: '💎', overlay: '', type: 'casino', status: true },
                    { id: 'diamonds',  name: 'Diamonds',   icon: '💠', overlay: '', type: 'casino', status: true },
                    { id: 'roulette',  name: 'Roulette',   icon: '🎰', overlay: '', type: 'casino', status: true },
                    { id: 'blackjack', name: 'Blackjack',  icon: '🃏', overlay: '', type: 'casino', status: true },
                ]);
                setLoading(false);
            });
    }, []);

    if (loading) return <Skeleton variant="rectangular" height={300} sx={{ borderRadius: '8px', boxShadow }} />;

    return (
        <Card sx={{ p: { xs: 0, sm: 3 }, borderRadius: '8px', background: '#181D2D', boxShadow }}>
            <Transitions in direction="up" type="slide">
                <Stack direction="row" flexWrap="wrap" justifyContent="center">
                    {gameList.map((item) => (
                        <Box
                            key={item.id}
                            sx={{
                                m: 1,
                                cursor: 'pointer',
                                display: 'inline-flex',
                                flexDirection: 'column',
                                width: '140px',
                                height: '190px',
                                position: 'relative',
                                borderRadius: '8px',
                                overflow: 'hidden',
                                background: '#1E2532',
                                border: '1px solid #262F3F',
                                transition: 'all .3s ease',
                                ':hover': { transform: 'translateY(-8px)', borderColor: '#00E676', '& .cover': { opacity: 1 } },
                                '@media (max-width:767px)': { m: 0.3, width: '90px', height: '125px' }
                            }}
                            onClick={() => navigate(`/casino/${item.id}`)}
                        >
                            {/* Game icon */}
                            <Stack alignItems="center" justifyContent="center" sx={{ height: '100%', fontSize: '48px' }}>
                                {item.icon}
                            </Stack>
                            {/* Hover overlay */}
                            <Box
                                className="cover"
                                sx={{ p: 1, width: '100%', height: '100%', position: 'absolute', background: 'rgba(0,230,118,0.15)', opacity: 0, transition: 'all .3s ease', display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 1 }}
                            >
                                <Typography sx={{ textAlign: 'center', color: '#fff', fontSize: '14px', fontWeight: 700 }}>{item.name}</Typography>
                                <Box sx={{ p: 0.8, borderRadius: '50%', background: '#00E676', display: 'flex' }}>
                                    <PlayArrowIcon sx={{ width: '1.8rem', height: '1.8rem', color: '#0B0E14' }} />
                                </Box>
                            </Box>
                            {/* Game name bar */}
                            <Box sx={{ position: 'absolute', bottom: 0, width: '100%', p: 0.8, background: 'rgba(0,0,0,0.6)', textAlign: 'center' }}>
                                <Typography sx={{ fontSize: '11px', fontWeight: 600, color: '#CBD5E1', noWrap: true }}>{item.name}</Typography>
                            </Box>
                        </Box>
                    ))}
                </Stack>
            </Transitions>
        </Card>
    );
};

export default CasinoPage;
