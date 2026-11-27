import React, { useEffect, useState } from 'react';
import {
    Badge,
    Box,
    Card,
    CardContent,
    CardHeader,
    Chip,
    Divider,
    Grid,
    IconButton,
    List,
    ListItemButton,
    ListItemText,
    Stack,
    Tooltip,
    Typography,
    Zoom
} from '@mui/material';
import KeyboardArrowLeftIcon from '@mui/icons-material/KeyboardArrowLeft';
import KeyboardArrowDownIcon from '@mui/icons-material/KeyboardArrowDown';
import SportsSoccerIcon from '@mui/icons-material/SportsSoccer';
import SportsBasketballIcon from '@mui/icons-material/SportsBasketball';
import SportsTennisIcon from '@mui/icons-material/SportsTennis';
import SportsFootballIcon from '@mui/icons-material/SportsFootball';
import { useNavigate, useLocation } from 'react-router-dom';

import config, { BASE_URL } from 'config';
import Axios from 'utils/axios';
import useConfig from 'hooks/useConfig';
import Transitions from 'ui-component/extended/Transitions';
import { TeamAvatar } from 'ui-component';

interface SportItem {
    _id: string;
    SportId: number;
    SportName: string;
    color: string;
    count: number;
    icon: string;
    leagues?: Array<{
        LeagueId: number;
        LeagueName: string;
        events: any[];
    }>;
}

const getSportIcon = (sportId: number) => {
    switch (sportId) {
        case 1:
            return <SportsSoccerIcon sx={{ fontSize: '18px', color: '#00E676' }} />;
        case 2:
            return <SportsBasketballIcon sx={{ fontSize: '18px', color: '#FFB300' }} />;
        case 3:
            return <SportsTennisIcon sx={{ fontSize: '18px', color: '#22C55E' }} />;
        case 12:
            return <SportsFootballIcon sx={{ fontSize: '18px', color: '#EF4444' }} />;
        default:
            return <SportsSoccerIcon sx={{ fontSize: '18px', color: '#00E676' }} />;
    }
};

export default function LiveMatches() {
    const navigate = useNavigate();
    const location = useLocation();
    const { boxShadow } = useConfig();

    const [sportsList, setSportsList] = useState<SportItem[]>([
        {
            _id: 'sp_1',
            SportId: 1,
            SportName: 'Soccer',
            color: '#00E676',
            count: 12,
            icon: 'soccer',
            leagues: [
                { LeagueId: 1, LeagueName: 'English Premier League', events: [] },
                { LeagueId: 2, LeagueName: 'UEFA Champions League', events: [] }
            ]
        },
        {
            _id: 'sp_2',
            SportId: 2,
            SportName: 'Basketball',
            color: '#FFB300',
            count: 8,
            icon: 'basketball',
            leagues: [{ LeagueId: 201, LeagueName: 'NBA', events: [] }]
        },
        {
            _id: 'sp_3',
            SportId: 3,
            SportName: 'Tennis',
            color: '#22C55E',
            count: 6,
            icon: 'tennis',
            leagues: [{ LeagueId: 301, LeagueName: 'ATP Tour', events: [] }]
        }
    ]);

    const [expandedSports, setExpandedSports] = useState<number[]>([1, 2, 3]);

    useEffect(() => {
        // Dynamically fetch sports lists from backend
        Axios.post('/api/v1/sports/lists', {})
            .then(({ data }) => {
                if (data && Array.isArray(data) && data.length > 0) {
                    const mapped = data.map((s: any) => {
                        let leagues = [
                            { LeagueId: 1, LeagueName: 'English Premier League', events: [] },
                            { LeagueId: 2, LeagueName: 'UEFA Champions League', events: [] }
                        ];
                        if (s.SportId === 2) {
                            leagues = [{ LeagueId: 201, LeagueName: 'NBA', events: [] }];
                        } else if (s.SportId === 3) {
                            leagues = [{ LeagueId: 301, LeagueName: 'ATP Tour', events: [] }];
                        } else if (s.SportId === 12) {
                            leagues = [{ LeagueId: 401, LeagueName: 'NFL', events: [] }];
                        }
                        return {
                            ...s,
                            leagues
                        };
                    });
                    setSportsList(mapped);
                    setExpandedSports(mapped.map((m: any) => m.SportId));
                }
            })
            .catch(() => {});
    }, []);

    const toggleSport = (sportId: number) => {
        setExpandedSports((prev) =>
            prev.includes(sportId) ? prev.filter((id) => id !== sportId) : [...prev, sportId]
        );
    };

    const handleSelectSport = (sportId: number) => {
        navigate(`/sports/${sportId}`);
    };

    const handleSelectLeague = (sportId: number, leagueId: number) => {
        navigate(`/sports/${sportId}`);
    };

    return (
        <Card
            sx={{
                p: 1.5,
                borderRadius: '10px',
                bgcolor: 'var(--surface-card)',
                border: '1px solid var(--border-subtle)',
                boxShadow
            }}
        >
            <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ mb: 1.5, px: 0.5 }}>
                <Typography
                    sx={{
                        fontWeight: 700,
                        fontSize: '0.85rem',
                        textTransform: 'uppercase',
                        letterSpacing: '0.05em',
                        color: 'var(--text-secondary)'
                    }}
                >
                    Sports & Leagues
                </Typography>
                <Chip
                    label="LIVE"
                    size="small"
                    sx={{
                        height: '18px',
                        fontSize: '9px',
                        fontWeight: 800,
                        bgcolor: 'rgba(239, 68, 68, 0.15)',
                        color: 'var(--odds-drift-down)',
                        border: '1px solid rgba(239, 68, 68, 0.3)'
                    }}
                />
            </Stack>

            <Stack spacing={1}>
                {sportsList.map((sport) => {
                    const isExpanded = expandedSports.includes(sport.SportId);
                    const isCurrentSport = location.pathname.includes(`/sports/${sport.SportId}`);

                    return (
                        <Card
                            key={sport.SportId}
                            sx={{
                                bgcolor: 'var(--surface-hover)',
                                border: isCurrentSport ? '1px solid var(--brand-primary)' : '1px solid var(--border-subtle)',
                                borderRadius: '8px',
                                overflow: 'hidden'
                            }}
                        >
                            {/* Sport Header Button */}
                            <Box
                                sx={{
                                    p: 1.2,
                                    display: 'flex',
                                    alignItems: 'center',
                                    justifyContent: 'space-between',
                                    cursor: 'pointer',
                                    '&:hover': { bgcolor: 'rgba(255, 255, 255, 0.03)' }
                                }}
                                onClick={() => handleSelectSport(sport.SportId)}
                            >
                                <Stack direction="row" alignItems="center" spacing={1}>
                                    {getSportIcon(sport.SportId)}
                                    <Typography variant="body2" sx={{ fontWeight: 700, color: 'var(--text-primary)' }}>
                                        {sport.SportName}
                                    </Typography>
                                </Stack>

                                <Stack direction="row" alignItems="center" spacing={0.5}>
                                    <Chip
                                        label={sport.count}
                                        size="small"
                                        sx={{
                                            height: '18px',
                                            fontSize: '10px',
                                            fontWeight: 700,
                                            fontVariantNumeric: 'tabular-nums',
                                            bgcolor: 'rgba(0, 230, 118, 0.1)',
                                            color: 'var(--brand-primary)',
                                            border: '1px solid rgba(0, 230, 118, 0.25)'
                                        }}
                                    />
                                    <IconButton
                                        size="small"
                                        onClick={(e) => {
                                            e.stopPropagation();
                                            toggleSport(sport.SportId);
                                        }}
                                        sx={{ p: 0.2, color: 'var(--text-secondary)' }}
                                    >
                                        {isExpanded ? <KeyboardArrowDownIcon fontSize="small" /> : <KeyboardArrowLeftIcon fontSize="small" />}
                                    </IconButton>
                                </Stack>
                            </Box>

                            {/* Leagues Sublist */}
                            {isExpanded && sport.leagues && (
                                <Box sx={{ bgcolor: 'var(--surface-card)', py: 0.5 }}>
                                    {sport.leagues.map((lg) => (
                                        <Box
                                            key={lg.LeagueId}
                                            onClick={() => handleSelectLeague(sport.SportId, lg.LeagueId)}
                                            sx={{
                                                px: 2,
                                                py: 0.7,
                                                display: 'flex',
                                                alignItems: 'center',
                                                cursor: 'pointer',
                                                fontSize: '12px',
                                                color: 'var(--text-secondary)',
                                                transition: 'all 0.15s ease',
                                                '&:hover': {
                                                    color: 'var(--brand-primary)',
                                                    bgcolor: 'rgba(0, 230, 118, 0.05)',
                                                    pl: 2.3
                                                }
                                            }}
                                        >
                                            <Box
                                                sx={{
                                                    width: 4,
                                                    height: 4,
                                                    borderRadius: '50%',
                                                    bgcolor: 'var(--border-subtle)',
                                                    mr: 1.2
                                                }}
                                            />
                                            <Typography variant="caption" sx={{ fontWeight: 600 }}>
                                                {lg.LeagueName}
                                            </Typography>
                                        </Box>
                                    ))}
                                </Box>
                            )}
                        </Card>
                    );
                })}
            </Stack>
        </Card>
    );
}
