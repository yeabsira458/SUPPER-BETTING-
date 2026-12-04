import React, { useEffect, useState } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import {
    Box,
    Button,
    ButtonGroup,
    IconButton,
    Menu,
    MenuItem,
    Stack,
    Tooltip,
    Typography,
    useMediaQuery,
    useTheme
} from '@mui/material';
import moment from 'moment';
import {
    IconBallFootball,
    IconChevronDown,
    IconClipboardList,
    IconDice,
    IconDots,
    IconFlame,
    IconGift,
    IconMenu2,
    IconMoon,
    IconRocket,
    IconSpeakerphone,
    IconSun,
    IconTrophy,
    IconWallet
} from '@tabler/icons';

import useConfig from 'hooks/useConfig';
import { toNumber } from 'utils/number';
import { useDispatch, useSelector } from 'store';
import { ChangePage, openDrawer } from 'store/reducers/menu';
import ProfileSection from './ProfileSection';
import BetslipSection from './BetslipSection';
import Logo1Img from 'assets/images/logo/logo.png';
import WalletDrawer from 'ui-component/WalletDrawer';

// Inline Gold Coin SVG Icon for balance
const HeaderCoinIcon = ({ size = 16 }: { size?: number }) => (
    <Box
        component="span"
        sx={{
            display: 'inline-flex',
            alignItems: 'center',
            justifyContent: 'center',
            width: size,
            height: size,
            minWidth: size,
            borderRadius: '50%',
            background: 'linear-gradient(135deg, #FFD700 0%, #FFA000 100%)',
            boxShadow: '0 1px 3px rgba(255, 179, 0, 0.4)',
            color: '#1A1300',
            fontWeight: 900,
            fontSize: `${size * 0.65}px`,
            lineHeight: 1,
            userSelect: 'none'
        }}
    >
        $
    </Box>
);

// Inline Horse / Jockey SVG Icon for Virtual Sport
const VirtualSportIcon = ({ size = 16 }: { size?: number }) => (
    <svg
        width={size}
        height={size}
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
        style={{ display: 'inline-block', verticalAlign: 'middle' }}
    >
        <path d="M4 16c1.5-2 3.5-3 6-3 2 0 4 1 6 3" />
        <path d="M7 10l3-3 4 1 3-3" />
        <path d="M14 8l2 4" />
        <path d="M12 5l-2-2" />
        <path d="M19 12l2 4" />
        <path d="M2 19l4-2" />
    </svg>
);

const Header = () => {
    const theme = useTheme();
    const { navType, onChangeNavType } = useConfig();
    const navigate = useNavigate();
    const location = useLocation();
    const dispatch = useDispatch();
    const isMobile = useMediaQuery('(max-width:767px)');
    const isTablet = useMediaQuery('(max-width:1100px)');

    const { drawerOpen } = useSelector((state) => state.menu);
    const { balance, currency, isLoggedIn } = useSelector((state) => state.auth);

    // Live clock string formatted like 27.11.2026 · GMT+3
    const [currentTimeStr, setCurrentTimeStr] = useState<string>('');
    const [moreAnchorEl, setMoreAnchorEl] = useState<null | HTMLElement>(null);
    const [langAnchorEl, setLangAnchorEl] = useState<null | HTMLElement>(null);
    const [currentLang, setCurrentLang] = useState<string>('ENGLISH');
    const [walletOpen, setWalletOpen] = useState<boolean>(false);

    useEffect(() => {
        const updateTime = () => {
            const now = moment();
            setCurrentTimeStr(`${now.format('DD.MM.YYYY')} · GMT+3`);
        };
        updateTime();
        const timer = setInterval(updateTime, 60000);
        return () => clearInterval(timer);
    }, []);

    // Primary Tier 1 Navigation Items
    const navItems = [
        {
            id: 'deposit',
            label: 'DEPOSIT',
            icon: <IconWallet size="16px" />,
            action: () => (isLoggedIn ? setWalletOpen(true) : dispatch(ChangePage('login')))
        },
        {
            id: 'virtuals',
            label: 'VIRTUAL SPORT',
            icon: <VirtualSportIcon size={16} />,
            path: '/virtuals'
        },
        {
            id: 'casino',
            label: 'LIVE CASINO',
            icon: <IconDice size="16px" />,
            path: '/sports'
        },
        {
            id: 'tvgames',
            label: 'TV GAMES',
            icon: <IconRocket size="16px" />,
            path: '/crash'
        },
        {
            id: 'sports',
            label: 'SPORTS',
            icon: <IconBallFootball size="16px" />,
            path: '/sports'
        },
        {
            id: 'tournaments',
            label: 'TOURNAMENTS',
            icon: <IconTrophy size="16px" />,
            badge: { text: 'BONUS', color: '#8B5CF6', textColor: '#FFFFFF' },
            path: '/sports'
        },
        {
            id: 'bonuses',
            label: 'BONUSES',
            icon: <IconGift size="16px" />,
            path: '/ev-picks'
        },
        {
            id: 'topleagues',
            label: 'TOPLEAGUES',
            icon: <IconBallFootball size="16px" />,
            badge: { text: 'HOT', color: '#EF4444', textColor: '#FFFFFF' },
            path: '/sports/1'
        },
        {
            id: 'crash',
            label: 'CRASH',
            icon: <IconRocket size="16px" />,
            path: '/crash'
        },
        {
            id: 'evpicks',
            label: 'AI +EV PICKS',
            icon: <IconFlame size="16px" />,
            badge: { text: 'AI', color: '#FFB300', textColor: '#0B0E14' },
            path: '/ev-picks'
        }
    ];

    return (
        <Box sx={{ width: '100%', bgcolor: '#0B0E14', color: '#F1F5F9', borderBottom: '1px solid #1E2532' }}>
            {/* ============================================================ */}
            {/* TIER 0: Top Cashback Announcement Bar                         */}
            {/* ============================================================ */}
            <Box
                sx={{
                    py: 0.4,
                    px: 2,
                    bgcolor: '#070A0F',
                    borderBottom: '1px solid rgba(255, 255, 255, 0.05)',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center'
                }}
            >
                <Stack direction="row" spacing={0.8} alignItems="center">
                    <Box
                        sx={{
                            width: 17,
                            height: 17,
                            borderRadius: '50%',
                            bgcolor: 'rgba(0, 230, 118, 0.15)',
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'center',
                            color: '#00E676',
                            fontSize: '10px',
                            fontWeight: 900
                        }}
                    >
                        ⚡
                    </Box>
                    <Typography
                        sx={{
                            fontSize: '11px',
                            fontWeight: 600,
                            letterSpacing: '0.02em',
                            color: '#CBD5E1'
                        }}
                    >
                        5% daily cashback
                    </Typography>
                </Stack>
            </Box>

            {/* ============================================================ */}
            {/* TIER 1: Main Brand Navigation & Action Bar                   */}
            {/* ============================================================ */}
            <Box
                sx={{
                    px: { xs: 1, md: 2.5 },
                    py: 0.8,
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: 1.5,
                    borderBottom: '1px solid rgba(255, 255, 255, 0.06)'
                }}
            >
                {/* Left: Hamburger + Logo + Theme Switcher Pill */}
                <Stack direction="row" alignItems="center" spacing={1.5} sx={{ flexShrink: 0 }}>
                    {/* Hamburger Drawer Toggle */}
                    <IconButton
                        size="small"
                        onClick={() => dispatch(openDrawer(!drawerOpen))}
                        sx={{
                            color: '#F1F5F9',
                            p: 0.8,
                            borderRadius: '6px',
                            '&:hover': { bgcolor: 'rgba(255, 255, 255, 0.08)' }
                        }}
                    >
                        <IconMenu2 size="22px" />
                    </IconButton>

                    {/* Branding Logo: Eagle + Gradient Brand Text */}
                    <Box
                        component="button"
                        onClick={() => navigate('/sports')}
                        sx={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: 1,
                            bgcolor: 'transparent',
                            border: 0,
                            cursor: 'pointer',
                            p: 0
                        }}
                    >
                        <img
                            alt="SupperBet Logo"
                            src={Logo1Img}
                            style={{ height: '36px', objectFit: 'contain' }}
                        />
                        <Typography
                            sx={{
                                fontWeight: 900,
                                fontSize: '19px',
                                letterSpacing: '0.04em',
                                background: 'linear-gradient(135deg, #00E676 0%, #00B0FF 55%, #D500F9 100%)',
                                WebkitBackgroundClip: 'text',
                                WebkitTextFillColor: 'transparent',
                                display: { xs: 'none', sm: 'block' }
                            }}
                        >
                            SUPPER<span style={{ color: '#F1F5F9', WebkitTextFillColor: '#F1F5F9' }}>BET</span>
                        </Typography>
                    </Box>

                    {/* Dark / Light Mode Pill Switch */}
                    <Box
                        onClick={() => onChangeNavType(navType === 'dark' ? 'light' : 'dark')}
                        sx={{
                            display: { xs: 'none', sm: 'flex' },
                            alignItems: 'center',
                            justifyContent: navType === 'dark' ? 'flex-end' : 'flex-start',
                            width: 50,
                            height: 24,
                            borderRadius: '12px',
                            bgcolor: '#00E676',
                            px: '3px',
                            cursor: 'pointer',
                            transition: 'all 0.2s ease',
                            position: 'relative',
                            userSelect: 'none'
                        }}
                        title={navType === 'dark' ? 'Switch to Light Mode' : 'Switch to Dark Mode'}
                    >
                        <Box
                            sx={{
                                position: 'absolute',
                                left: navType === 'dark' ? '6px' : 'auto',
                                right: navType === 'dark' ? 'auto' : '6px',
                                fontSize: '11px',
                                color: '#0B0E14',
                                fontWeight: 900,
                                lineHeight: 1
                            }}
                        >
                            {navType === 'dark' ? '☾' : '☀'}
                        </Box>
                        <Box
                            sx={{
                                width: 18,
                                height: 18,
                                borderRadius: '50%',
                                bgcolor: '#FFFFFF',
                                boxShadow: '0 2px 4px rgba(0,0,0,0.3)',
                                transition: 'all 0.2s ease'
                            }}
                        />
                    </Box>
                </Stack>

                {/* Center: Main Horizontal Nav Items */}
                <Box
                    sx={{
                        display: { xs: 'none', md: 'flex' },
                        alignItems: 'center',
                        gap: 0.6,
                        overflowX: 'auto',
                        scrollbarWidth: 'none',
                        '&::-webkit-scrollbar': { display: 'none' },
                        mx: 1
                    }}
                >
                    {navItems.map((item) => {
                        const isActive = item.path
                            ? item.path === '/sports'
                                ? location.pathname === '/sports' || location.pathname === '/'
                                : location.pathname.startsWith(item.path)
                            : false;

                        return (
                            <Button
                                key={item.id}
                                onClick={() => (item.action ? item.action() : item.path && navigate(item.path))}
                                size="small"
                                sx={{
                                    px: 1.2,
                                    py: 0.6,
                                    minWidth: 'auto',
                                    whiteSpace: 'nowrap',
                                    borderRadius: '6px',
                                    fontWeight: 700,
                                    fontSize: '12px',
                                    textTransform: 'uppercase',
                                    letterSpacing: '0.03em',
                                    color: isActive ? '#00E676' : '#CBD5E1',
                                    bgcolor: isActive ? 'rgba(0, 230, 118, 0.12)' : 'transparent',
                                    display: 'inline-flex',
                                    alignItems: 'center',
                                    gap: 0.6,
                                    '&:hover': {
                                        color: '#00E676',
                                        bgcolor: 'rgba(255, 255, 255, 0.04)'
                                    }
                                }}
                            >
                                {item.icon}
                                <span>{item.label}</span>
                                {item.badge && (
                                    <Box
                                        component="span"
                                        sx={{
                                            fontSize: '9px',
                                            fontWeight: 900,
                                            bgcolor: item.badge.color,
                                            color: item.badge.textColor,
                                            px: 0.6,
                                            py: 0.1,
                                            borderRadius: '3px',
                                            lineHeight: 1.1,
                                            letterSpacing: '0.04em'
                                        }}
                                    >
                                        {item.badge.text}
                                    </Box>
                                )}
                            </Button>
                        );
                    })}

                    {/* More ... Dropdown Button */}
                    <IconButton
                        size="small"
                        onClick={(e) => setMoreAnchorEl(e.currentTarget)}
                        sx={{
                            color: '#94A3B8',
                            p: 0.6,
                            borderRadius: '6px',
                            '&:hover': { color: '#00E676', bgcolor: 'rgba(255, 255, 255, 0.06)' }
                        }}
                    >
                        <IconDots size="18px" />
                    </IconButton>
                    <Menu
                        anchorEl={moreAnchorEl}
                        open={Boolean(moreAnchorEl)}
                        onClose={() => setMoreAnchorEl(null)}
                        PaperProps={{
                            sx: {
                                bgcolor: '#151A23',
                                color: '#F1F5F9',
                                border: '1px solid #262F3F',
                                borderRadius: '8px'
                            }
                        }}
                    >
                        <MenuItem
                            onClick={() => {
                                setMoreAnchorEl(null);
                                navigate('/virtuals');
                            }}
                        >
                            🏇 Virtual Greyhound & Racing
                        </MenuItem>
                        <MenuItem
                            onClick={() => {
                                setMoreAnchorEl(null);
                                navigate('/ev-picks');
                            }}
                        >
                            ⚡ Value Bets & Analytics
                        </MenuItem>
                        <MenuItem
                            onClick={() => {
                                setMoreAnchorEl(null);
                                navigate('/my-bets');
                            }}
                        >
                            📊 My Bets History
                        </MenuItem>
                    </Menu>
                </Box>

                {/* Right: Auth Action Buttons (Register / Login or User Balance) */}
                <Stack direction="row" alignItems="center" spacing={1.2} sx={{ flexShrink: 0 }}>
                    {isLoggedIn ? (
                        <>
                            <ButtonGroup
                                disableElevation
                                variant="contained"
                                sx={{
                                    bgcolor: '#151A23',
                                    border: '1px solid #262F3F',
                                    borderRadius: '6px',
                                    overflow: 'hidden'
                                }}
                            >
                                <Button
                                    sx={{
                                        bgcolor: '#151A23',
                                        color: '#F1F5F9',
                                        fontWeight: 700,
                                        fontVariantNumeric: 'tabular-nums',
                                        '&:hover': { bgcolor: '#1E2532' }
                                    }}
                                >
                                    <Stack direction="row" alignItems="center" spacing={0.6}>
                                        <HeaderCoinIcon size={15} />
                                        <span>{toNumber(balance, 2, true)}</span>
                                    </Stack>
                                </Button>
                                <Button
                                    onClick={() => setWalletOpen(true)}
                                    sx={{
                                        bgcolor: '#00E676',
                                        color: '#0B0E14',
                                        fontWeight: 800,
                                        '&:hover': { bgcolor: '#00C853' }
                                    }}
                                >
                                    DEPOSIT
                                </Button>
                            </ButtonGroup>
                            {!isMobile && <BetslipSection />}
                            <ProfileSection />
                        </>
                    ) : (
                        <>
                            {/* Register Button (Solid Vibrant Green) */}
                            <Button
                                variant="contained"
                                onClick={() => dispatch(ChangePage('register'))}
                                sx={{
                                    bgcolor: '#00E676',
                                    color: '#0B0E14',
                                    fontWeight: 800,
                                    fontSize: '13px',
                                    px: { xs: 1.5, sm: 2.2 },
                                    py: 0.7,
                                    borderRadius: '6px',
                                    textTransform: 'none',
                                    letterSpacing: '0.02em',
                                    boxShadow: '0 2px 8px rgba(0, 230, 118, 0.25)',
                                    '&:hover': {
                                        bgcolor: '#00C853',
                                        boxShadow: '0 4px 14px rgba(0, 230, 118, 0.45)'
                                    }
                                }}
                            >
                                Register
                            </Button>

                            {/* Login Button (Outlined Green) */}
                            <Button
                                variant="outlined"
                                onClick={() => dispatch(ChangePage('login'))}
                                sx={{
                                    color: '#00E676',
                                    border: '1.5px solid #00E676',
                                    bgcolor: 'rgba(0, 230, 118, 0.04)',
                                    fontWeight: 800,
                                    fontSize: '13px',
                                    px: { xs: 1.2, sm: 2 },
                                    py: 0.65,
                                    borderRadius: '6px',
                                    textTransform: 'none',
                                    letterSpacing: '0.02em',
                                    '&:hover': {
                                        border: '1.5px solid #00E676',
                                        bgcolor: 'rgba(0, 230, 118, 0.15)'
                                    }
                                }}
                            >
                                Login
                            </Button>
                        </>
                    )}
                </Stack>
            </Box>

            {/* ============================================================ */}
            {/* TIER 2: Sub-Navigation / Utility Bar                          */}
            {/* ============================================================ */}
            <Box
                sx={{
                    px: { xs: 1, md: 2.5 },
                    py: 0.5,
                    bgcolor: '#0E131C',
                    display: { xs: 'none', sm: 'flex' },
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    fontSize: '12px'
                }}
            >
                {/* Left: Dynamic Live Date & Time + GMT */}
                <Typography
                    sx={{
                        fontSize: '12px',
                        fontWeight: 600,
                        color: '#94A3B8',
                        fontVariantNumeric: 'tabular-nums'
                    }}
                >
                    {currentTimeStr || '27.11.2026 · GMT+3'}
                </Typography>

                {/* Center: Utility Action Links with Badges */}
                <Stack direction="row" spacing={3} alignItems="center">
                    {/* SportBetHistory */}
                    <Box
                        onClick={() => navigate('/my-bets')}
                        sx={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: 0.6,
                            cursor: 'pointer',
                            color: '#CBD5E1',
                            fontWeight: 600,
                            fontSize: '12px',
                            transition: 'color 0.15s ease',
                            '&:hover': { color: '#00E676' }
                        }}
                    >
                        <IconClipboardList size="15px" />
                        <span>SportBetHistory</span>
                    </Box>

                    {/* Result */}
                    <Box
                        onClick={() => navigate('/sports')}
                        sx={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: 0.6,
                            cursor: 'pointer',
                            color: '#CBD5E1',
                            fontWeight: 600,
                            fontSize: '12px',
                            transition: 'color 0.15s ease',
                            '&:hover': { color: '#00E676' }
                        }}
                    >
                        <IconBallFootball size="15px" />
                        <span>Result</span>
                    </Box>

                    {/* tournament with TOP badge */}
                    <Box
                        onClick={() => navigate('/sports')}
                        sx={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: 0.6,
                            cursor: 'pointer',
                            color: '#CBD5E1',
                            fontWeight: 600,
                            fontSize: '12px',
                            transition: 'color 0.15s ease',
                            '&:hover': { color: '#00E676' }
                        }}
                    >
                        <IconTrophy size="15px" />
                        <span>tournament</span>
                        <Box
                            component="span"
                            sx={{
                                fontSize: '9px',
                                fontWeight: 900,
                                bgcolor: '#0284C7',
                                color: '#FFFFFF',
                                px: 0.6,
                                py: 0.1,
                                borderRadius: '3px',
                                lineHeight: 1
                            }}
                        >
                            TOP
                        </Box>
                    </Box>

                    {/* Promotions with TOP badge */}
                    <Box
                        onClick={() => navigate('/ev-picks')}
                        sx={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: 0.6,
                            cursor: 'pointer',
                            color: '#CBD5E1',
                            fontWeight: 600,
                            fontSize: '12px',
                            transition: 'color 0.15s ease',
                            '&:hover': { color: '#00E676' }
                        }}
                    >
                        <IconSpeakerphone size="15px" />
                        <span>Promotions</span>
                        <Box
                            component="span"
                            sx={{
                                fontSize: '9px',
                                fontWeight: 900,
                                bgcolor: '#0284C7',
                                color: '#FFFFFF',
                                px: 0.6,
                                py: 0.1,
                                borderRadius: '3px',
                                lineHeight: 1
                            }}
                        >
                            TOP
                        </Box>
                    </Box>
                </Stack>

                {/* Right: Language Selector with Flag */}
                <Stack
                    direction="row"
                    spacing={0.8}
                    alignItems="center"
                    onClick={(e) => setLangAnchorEl(e.currentTarget)}
                    sx={{
                        cursor: 'pointer',
                        color: '#CBD5E1',
                        userSelect: 'none',
                        transition: 'color 0.15s ease',
                        '&:hover': { color: '#FFFFFF' }
                    }}
                >
                    <span style={{ fontSize: '14px' }}>🇬🇧</span>
                    <Typography sx={{ fontSize: '12px', fontWeight: 700, letterSpacing: '0.04em' }}>
                        {currentLang}
                    </Typography>
                    <IconChevronDown size="14px" />
                </Stack>

                {/* Language Menu Dropdown */}
                <Menu
                    anchorEl={langAnchorEl}
                    open={Boolean(langAnchorEl)}
                    onClose={() => setLangAnchorEl(null)}
                    PaperProps={{
                        sx: {
                            bgcolor: '#151A23',
                            color: '#F1F5F9',
                            border: '1px solid #262F3F',
                            borderRadius: '8px'
                        }
                    }}
                >
                    <MenuItem
                        onClick={() => {
                            setCurrentLang('ENGLISH');
                            setLangAnchorEl(null);
                        }}
                    >
                        🇬🇧 English
                    </MenuItem>
                    <MenuItem
                        onClick={() => {
                            setCurrentLang('ESPAÑOL');
                            setLangAnchorEl(null);
                        }}
                    >
                        🇪🇸 Español
                    </MenuItem>
                    <MenuItem
                        onClick={() => {
                            setCurrentLang('FRANÇAIS');
                            setLangAnchorEl(null);
                        }}
                    >
                        🇫🇷 Français
                    </MenuItem>
                    <MenuItem
                        onClick={() => {
                            setCurrentLang('SWAHILI');
                            setLangAnchorEl(null);
                        }}
                    >
                        🇰🇪 Swahili
                    </MenuItem>
                </Menu>
            </Box>
            <WalletDrawer open={walletOpen} onClose={() => setWalletOpen(false)} />
        </Box>
    );
};

export default Header;
