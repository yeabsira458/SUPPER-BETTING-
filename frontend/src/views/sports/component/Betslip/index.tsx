import { memo, useMemo } from 'react';
import { Box, Drawer, IconButton, Stack, Typography, useMediaQuery, useTheme } from '@mui/material';

import CloseIcon from '@mui/icons-material/Close';
import KeyboardArrowUpIcon from '@mui/icons-material/KeyboardArrowUp';
import { IconReceipt } from '@tabler/icons';

import { FormattedMessage } from 'react-intl';

import useConfig from 'hooks/useConfig';

import { useDispatch, useSelector } from 'store';
import { openBetslip } from 'store/reducers/sports';

import { StyledBadge } from 'ui-component';

import Tabs from './Tabs';

const Betslip = () => {
    const theme = useTheme();
    const { boxShadow } = useConfig();
    const dispatch = useDispatch();
    const isMobile = useMediaQuery('(max-width:767px)');
    const isDesktop = useMediaQuery('(min-width:1440px)');

    const { betslipData, betslipOpen } = useSelector((state) => state.sports);
    const width = isMobile ? '100vw' : '370px';
    const dWidth = betslipOpen ? width : 0;

    const totalOdds = useMemo(() => {
        if (!betslipData || betslipData.length === 0) return 1;
        return betslipData.reduce((acc: number, item: any) => acc * (Number(item?.odd) || 1), 1);
    }, [betslipData]);

    return (
        <>
            {/* Sticky Mobile Bottom Betslip Bar */}
            {isMobile && !betslipOpen && (
                <Box
                    onClick={() => dispatch(openBetslip(true))}
                    sx={{
                        position: 'fixed',
                        bottom: 12,
                        left: 12,
                        right: 12,
                        zIndex: 1300,
                        backgroundColor: 'var(--surface-card)',
                        border: '1px solid var(--brand-primary)',
                        borderRadius: '12px',
                        px: 2,
                        py: 1.25,
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        boxShadow: '0 8px 24px rgba(0, 0, 0, 0.45)',
                        cursor: 'pointer'
                    }}
                >
                    <Stack direction="row" alignItems="center" spacing={1.25}>
                        <Box
                            sx={{
                                backgroundColor: 'var(--brand-primary)',
                                color: '#0B0E14',
                                borderRadius: '6px',
                                px: 1,
                                py: 0.25,
                                fontWeight: 800,
                                fontSize: '0.8rem',
                                fontVariantNumeric: 'tabular-nums'
                            }}
                        >
                            {betslipData?.length || 0}
                        </Box>
                        <Typography sx={{ fontWeight: 700, fontSize: '0.9rem', color: 'var(--text-primary)' }}>
                            Betslip ({betslipData?.length || 0})
                        </Typography>
                    </Stack>
                    <Stack direction="row" alignItems="center" spacing={1}>
                        <Typography
                            className="tabular-nums"
                            sx={{
                                fontWeight: 700,
                                fontSize: '0.88rem',
                                color: 'var(--brand-primary)',
                                fontVariantNumeric: 'tabular-nums'
                            }}
                        >
                            Total Odds: {totalOdds.toFixed(2)}
                        </Typography>
                        <KeyboardArrowUpIcon sx={{ color: 'var(--brand-primary)' }} />
                    </Stack>
                </Box>
            )}

            <Box
                component="nav"
                sx={{
                    ...(!isDesktop && {
                        position: 'fixed',
                        zIndex: 9999
                    }),
                    width: dWidth,
                    transition: theme.transitions.create('all'),
                    order: 1
                }}
                aria-label="betslip drawer"
            >
                <Drawer
                    variant="persistent"
                    anchor={isMobile ? 'bottom' : 'right'}
                    open={betslipOpen || !isMobile}
                    onClose={() => dispatch(openBetslip(!betslipOpen))}
                    sx={{
                        '& .MuiDrawer-paper': {
                            width: isMobile ? '100vw' : dWidth,
                            height: isMobile ? (betslipOpen ? '85vh' : 0) : '100%',
                            transition: theme.transitions.create('all'),
                            background: 'var(--surface-card)',
                            borderLeft: isMobile ? 'none' : '1px solid var(--border-subtle)',
                            borderTop: isMobile ? '1px solid var(--border-subtle)' : 'none',
                            borderTopLeftRadius: isMobile ? '16px' : 0,
                            borderTopRightRadius: isMobile ? '16px' : 0,
                            boxShadow
                        }
                    }}
                >
                    <Stack
                        sx={{
                            height: '72px',
                            minHeight: '72px',
                            padding: '0 1.2rem',
                            flexDirection: 'row',
                            position: 'relative',
                            alignItems: 'center',
                            background: 'var(--surface-card)',
                            borderBottom: '1px solid var(--border-subtle)',
                            justifyContent: 'space-between'
                        }}
                    >
                        <StyledBadge badgeContent={betslipData?.length} color="primary">
                            <Stack
                                sx={{
                                    flexDirection: 'row',
                                    position: 'relative',
                                    alignItems: 'center'
                                }}
                            >
                                <IconReceipt stroke={1.5} size="1.5rem" color="var(--brand-primary)" />
                                <Typography
                                    sx={{
                                        ml: 1,
                                        fontSize: '0.95rem',
                                        fontWeight: '700',
                                        lineHeight: '100%',
                                        color: 'var(--text-primary)'
                                    }}
                                >
                                    <FormattedMessage id="Bet Slip" />
                                </Typography>
                            </Stack>
                        </StyledBadge>
                        <IconButton size="small" onClick={() => dispatch(openBetslip(!betslipOpen))}>
                            <CloseIcon />
                        </IconButton>
                    </Stack>
                    <Tabs />
                </Drawer>
            </Box>
        </>
    );
};

export default memo(Betslip);
