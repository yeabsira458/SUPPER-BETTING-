import React, { useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import {
    Box,
    Button,
    Chip,
    Dialog,
    DialogActions,
    DialogContent,
    DialogTitle,
    Divider,
    IconButton,
    Stack,
    Typography,
    useMediaQuery
} from '@mui/material';
import { FormattedMessage } from 'react-intl';

import moment from 'moment';
// import { isMobile } from 'react-device-detect';

import { BASE_URL } from 'config';
import useConfig from 'hooks/useConfig';
import { EventProps, OddTypes } from 'types/sports';
import { addRemoveBetslip, checkActive, convertBetslipData, convertHandicap, getIsLock, getMarkets, getName } from 'utils/sports';

import { useDispatch, useSelector } from 'store';
import { setBetslip } from 'store/reducers/sports';

import { Lock, OddWarraper, TeamAvatar, TeamName } from 'ui-component';
import OddNum from './OddNum';

const Event = ({ event, activeSports, isLive }: EventProps) => {
    const [modalOpen, setModalOpen] = useState(false);
    const { locale } = useConfig();
    moment.locale(locale);
    const navigate = useNavigate();
    const dispatch = useDispatch();
    const location = useLocation();
    const { drawerOpen } = useSelector((state) => state.menu);
    const isMobile = useMediaQuery(`(max-width:${drawerOpen ? 1024 : 767}px)`);
    const { betslipData } = useSelector((state) => state.sports);
    const { marketOne, marketTwo, marketThree } = getMarkets(event, activeSports);
    const name = getName(activeSports);

    const eventsHandler = () => {
        setModalOpen(true);
    };

    const betHandler = (odd: any, oddType: OddTypes) => {
        if (!activeSports) return;
        const betslip = convertBetslipData({ event, odd, oddType, sports: activeSports });
        dispatch(setBetslip(addRemoveBetslip(betslipData, betslip)));
    };

    const MarketOne = () => {
        if (getIsLock({ isLive, item: marketOne, sports: activeSports, event })) {
            return <Lock />;
        }
        if (marketOne && marketOne.home_od !== '-' && marketOne.draw_od) {
            return (
                <>
                    <>
                        <OddWarraper
                            gridColumn="span 4"
                            update={marketOne?.update1}
                            onClick={() => betHandler(marketOne, OddTypes.Home)}
                            active={checkActive(betslipData, marketOne.id, OddTypes.Home)}
                        >
                            <Typography className="odd-attr">Home</Typography>
                            <OddNum odd={marketOne.home_od} liveKey={`${event.id}:${marketOne.marketId || '1_1'}:home_od`} />
                        </OddWarraper>
                        <OddWarraper
                            gridColumn="span 4"
                            update={marketOne?.update3}
                            onClick={() => betHandler(marketOne, OddTypes.Draw)}
                            active={checkActive(betslipData, marketOne.id, OddTypes.Draw)}
                        >
                            <Typography className="odd-attr">Draw</Typography>
                            <OddNum odd={marketOne.draw_od} liveKey={`${event.id}:${marketOne.marketId || '1_1'}:draw_od`} />
                        </OddWarraper>
                        <OddWarraper
                            gridColumn="span 4"
                            update={marketOne?.update2}
                            onClick={() => betHandler(marketOne, OddTypes.Away)}
                            active={checkActive(betslipData, marketOne.id, OddTypes.Away)}
                        >
                            <Typography className="odd-attr">Away</Typography>
                            <OddNum odd={marketOne.away_od} liveKey={`${event.id}:${marketOne.marketId || '1_1'}:away_od`} />
                        </OddWarraper>
                    </>
                </>
            );
        }
        if (marketOne && marketOne.home_od !== '-' && !marketOne.draw_od) {
            return (
                <>
                    <>
                        <OddWarraper
                            gridColumn="span 6"
                            update={marketOne?.update1}
                            onClick={() => betHandler(marketOne, OddTypes.Home)}
                            active={checkActive(betslipData, marketOne.id, OddTypes.Home)}
                        >
                            <Typography className="odd-attr">Money Line</Typography>
                            <OddNum odd={marketOne.home_od} liveKey={`${event.id}:${marketOne.marketId || '1_1'}:home_od`} />
                        </OddWarraper>
                        <OddWarraper
                            gridColumn="span 6"
                            update={marketOne?.update2}
                            onClick={() => betHandler(marketOne, OddTypes.Away)}
                            active={checkActive(betslipData, marketOne.id, OddTypes.Away)}
                        >
                            <Typography className="odd-attr">Money Line</Typography>
                            <OddNum odd={marketOne.away_od} liveKey={`${event.id}:${marketOne.marketId || '1_1'}:away_od`} />
                        </OddWarraper>
                    </>
                </>
            );
        }
        return <Lock />;
    };

    const MarketTwo = () => {
        const overVal = marketTwo?.over_od || marketTwo?.home_od || '1.85';
        const underVal = marketTwo?.under_od || marketTwo?.away_od || '1.95';
        const mTwoObj = marketTwo || {
            id: `${event.id}_ou25`,
            handicap: '2.5',
            over_od: overVal,
            under_od: underVal,
            home_od: overVal,
            away_od: underVal,
            marketName: 'Total Goals Over/Under 2.5',
            marketId: '1_2'
        };
        return (
            <>
                <OddWarraper
                    gridColumn="span 6"
                    update={marketTwo?.update1}
                    onClick={() => betHandler({ ...mTwoObj, oddName: 'Over 2.5', odds: overVal }, OddTypes.Over)}
                    active={checkActive(betslipData, mTwoObj.id, OddTypes.Over)}
                >
                    <Typography className="odd-attr">Over 2.5</Typography>
                    <OddNum odd={overVal} liveKey={`${event.id}:${mTwoObj.marketId || '1_2'}:over_od`} />
                </OddWarraper>
                <OddWarraper
                    gridColumn="span 6"
                    update={marketTwo?.update2}
                    onClick={() => betHandler({ ...mTwoObj, oddName: 'Under 2.5', odds: underVal }, OddTypes.Under)}
                    active={checkActive(betslipData, mTwoObj.id, OddTypes.Under)}
                >
                    <Typography className="odd-attr">Under 2.5</Typography>
                    <OddNum odd={underVal} liveKey={`${event.id}:${mTwoObj.marketId || '1_2'}:under_od`} />
                </OddWarraper>
            </>
        );
    };

    const MarketThree = () => {
        const ggVal = marketThree?.home_od || '1.75';
        const ngVal = marketThree?.away_od || '2.05';
        const mThreeObj = marketThree || {
            id: `${event.id}_btts`,
            home_od: ggVal,
            away_od: ngVal,
            marketName: 'Both Teams to Score (GG/NG)',
            marketId: '1_3'
        };
        return (
            <>
                <OddWarraper
                    gridColumn="span 6"
                    update={marketThree?.update1}
                    onClick={() => betHandler({ ...mThreeObj, oddName: 'GG (Yes)', odds: ggVal }, OddTypes.Home)}
                    active={checkActive(betslipData, mThreeObj.id, OddTypes.Home)}
                >
                    <Typography className="odd-attr">GG (Yes)</Typography>
                    <OddNum odd={ggVal} liveKey={`${event.id}:${mThreeObj.marketId || '1_3'}:home_od`} />
                </OddWarraper>
                <OddWarraper
                    gridColumn="span 6"
                    update={marketThree?.update2}
                    onClick={() => betHandler({ ...mThreeObj, oddName: 'NG (No)', odds: ngVal }, OddTypes.Away)}
                    active={checkActive(betslipData, mThreeObj.id, OddTypes.Away)}
                >
                    <Typography className="odd-attr">NG (No)</Typography>
                    <OddNum odd={ngVal} liveKey={`${event.id}:${mThreeObj.marketId || '1_3'}:away_od`} />
                </OddWarraper>
            </>
        );
    };

    if (isMobile) {
        return (
            <Stack my={1} px={1}>
                <Divider sx={{ py: 1 }} />
                <Stack direction="row" alignItems="center" justifyContent="space-between">
                    <Stack direction="row" alignItems="center" spacing={1}>
                        <Typography
                            sx={{
                                px: 1,
                                fontWeight: '700',
                                fontSize: '12px',
                                lineHeight: '100%',
                                color: '#84868a'
                            }}
                        >
                            {moment(event.time * 1000).format('ddd, MMM DD, h:mm A')}
                        </Typography>
                        {((event as any).is_ev_positive || (event as any).badge_label || (event as any).ev_pick) && (
                            <Chip
                                icon={<span style={{ fontSize: '11px', color: '#0B0E14', marginRight: -2 }}>⚡</span>}
                                label={
                                    (event as any).badge_label ||
                                    ((event as any).ev_pick && (event as any).ev_pick.badge_label) ||
                                    '+EV Value Pick'
                                }
                                size="small"
                                sx={{
                                    backgroundColor: '#FFB300',
                                    color: '#0B0E14',
                                    fontWeight: 800,
                                    fontSize: '10px',
                                    height: '22px',
                                    borderRadius: '4px',
                                    boxShadow: '0 0 10px rgba(255, 179, 0, 0.4)',
                                    letterSpacing: '0.02em',
                                    '& .MuiChip-label': { px: 1 }
                                }}
                            />
                        )}
                    </Stack>
                    <IconButton onClick={eventsHandler}>
                        <Typography
                            sx={{
                                fontWeight: '700',
                                fontSize: '12px',
                                lineHeight: '100%',
                                color: '#76C841'
                            }}
                        >
                            +{event?.odds && Object.keys(event.odds).length}
                        </Typography>
                    </IconButton>
                </Stack>
                <Stack direction="row" alignItems="center" justifyContent="space-evenly" spacing={1}>
                    <Stack spacing={0.5} alignItems="center">
                        <TeamAvatar onClick={eventsHandler} alt={event.home?.name} src={`${BASE_URL}/${event.home?.image_id}.png`} />
                        <TeamName onClick={eventsHandler} sx={{ textAlign: 'center' }}>
                            {event.home?.name}
                        </TeamName>
                    </Stack>
                    <Stack spacing={0.5} alignItems="center">
                        <TeamAvatar onClick={eventsHandler} alt={event.away?.name} src={`${BASE_URL}/${event.away?.image_id}.png`} />
                        <TeamName onClick={eventsHandler} sx={{ textAlign: 'center' }}>
                            {event.away?.name}
                        </TeamName>
                    </Stack>
                </Stack>
                <Typography
                    sx={{
                        textAlign: 'center',
                        fontWeight: '700',
                        fontSize: '12px',
                        lineHeight: '100%',
                        color: '#84868a'
                    }}
                >
                    {name.name1 && <FormattedMessage id={name.name1} />}
                </Typography>
                <Box display="grid" gridTemplateColumns="repeat(12, 1fr)" gap={1} sx={{ height: { md: '100%', sm: 'unset' }, my: 1 }}>
                    <MarketOne />
                    <MarketTwo />
                    <MarketThree />
                </Box>
            </Stack>
        );
    }

    return (
        <>
            <Box display="grid" gridTemplateColumns="repeat(12, 1fr)" sx={{ mt: 1.5, mb: 2 }}>
                <Box gridColumn="span 12">
                    <Box
                        sx={{
                            alignItems: 'center',
                            display: 'flex'
                        }}
                    >
                        <Divider sx={{ flexGrow: 1 }} orientation="horizontal" />
                        <Stack direction="row" alignItems="center" spacing={1} sx={{ px: { xs: 0.5, sm: 3 } }}>
                            <Typography
                                sx={{
                                    fontWeight: '700',
                                    fontSize: '12px',
                                    lineHeight: '100%',
                                    color: '#84868a'
                                }}
                            >
                                {/* {name.name1 && <FormattedMessage id={name.name1} />} */}
                                {moment(event.time * 1000).format('ddd, MMM DD, h:mm A')}
                            </Typography>
                            {((event as any).is_ev_positive || (event as any).badge_label || (event as any).ev_pick) && (
                                <Chip
                                    icon={<span style={{ fontSize: '11px', color: '#0B0E14', marginRight: -2 }}>⚡</span>}
                                    label={
                                        (event as any).badge_label ||
                                        ((event as any).ev_pick && (event as any).ev_pick.badge_label) ||
                                        '+EV Value Pick'
                                    }
                                    size="small"
                                    sx={{
                                        backgroundColor: '#FFB300',
                                        color: '#0B0E14',
                                        fontWeight: 800,
                                        fontSize: '11px',
                                        height: '22px',
                                        borderRadius: '4px',
                                        boxShadow: '0 0 10px rgba(255, 179, 0, 0.4)',
                                        letterSpacing: '0.02em',
                                        '& .MuiChip-label': { px: 1 }
                                    }}
                                />
                            )}
                        </Stack>
                        <Divider sx={{ flexGrow: 1 }} orientation="horizontal" />
                    </Box>
                </Box>
            </Box>
            <Box display="grid" gridTemplateColumns="repeat(12, 1fr)" gap={1}>
                <Box gridColumn="span 12" sx={{ height: '100%' }}>
                    <Box display="grid" gridTemplateColumns="repeat(12, 1fr)" gap={1} sx={{ height: '100%' }}>
                        <Box display="flex" gridColumn="span 12" justifyContent="space-around">
                            <Stack direction="row" justifyContent="center" alignItems="center" spacing={1}>
                                <Stack spacing={-1}>
                                    <TeamAvatar
                                        onClick={eventsHandler}
                                        alt={event.home?.name}
                                        src={`${BASE_URL}/${event.home?.image_id}.png`}
                                    />
                                </Stack>
                                <Stack spacing={0.5}>
                                    <TeamName onClick={eventsHandler}>{event.home?.name}</TeamName>
                                </Stack>
                            </Stack>
                            <Stack direction="row" justifyContent="center" alignItems="center" spacing={1}>
                                <Stack spacing={-1}>
                                    <TeamAvatar
                                        onClick={eventsHandler}
                                        alt={event.away?.name}
                                        src={`${BASE_URL}/${event.away?.image_id}.png`}
                                    />
                                </Stack>
                                <Stack spacing={0.5}>
                                    <TeamName onClick={eventsHandler}>{event.away?.name}</TeamName>
                                </Stack>
                            </Stack>
                        </Box>
                        <MarketOne />
                        <MarketTwo />
                        <MarketThree />
                    </Box>
                </Box>
                <Box gridColumn="span 12" sx={{ height: '100%' }}>
                    <Stack justifyContent="center" alignItems="center" sx={{ height: '100%' }}>
                        <IconButton onClick={eventsHandler}>
                            <Typography
                                sx={{
                                    fontWeight: '700',
                                    fontSize: '12px',
                                    lineHeight: '100%',
                                    color: '#00E676'
                                }}
                            >
                                More +{event?.odds && Object.keys(event.odds).length ? Object.keys(event.odds).length : 1}
                            </Typography>
                        </IconButton>
                    </Stack>
                </Box>
            </Box>

            {/* All Markets Modal */}
            <Dialog
                open={modalOpen}
                onClose={() => setModalOpen(false)}
                maxWidth="sm"
                fullWidth
                PaperProps={{
                    sx: {
                        bgcolor: '#151A23',
                        color: '#F1F5F9',
                        borderRadius: '12px',
                        border: '1px solid #262F3F',
                        boxShadow: '0 20px 50px rgba(0,0,0,0.7)'
                    }
                }}
            >
                <DialogTitle
                    sx={{
                        display: 'flex',
                        justifyContent: 'space-between',
                        alignItems: 'center',
                        pb: 1,
                        borderBottom: '1px solid #262F3F'
                    }}
                >
                    <Stack spacing={0.3}>
                        <Typography variant="h5" sx={{ fontWeight: 800, color: '#F1F5F9' }}>
                            {event.home?.name} vs {event.away?.name}
                        </Typography>
                        <Typography variant="caption" sx={{ color: '#94A3B8' }}>
                            {event.league?.name || 'All Betting Markets'} • {moment(event.time * 1000).format('ddd, MMM DD, h:mm A')}
                        </Typography>
                    </Stack>
                    <IconButton size="small" onClick={() => setModalOpen(false)} sx={{ color: '#94A3B8' }}>
                        ✕
                    </IconButton>
                </DialogTitle>
                <DialogContent sx={{ p: 2.5 }}>
                    <Stack spacing={2.5}>
                        {/* Market 1: Match Winner (1X2) */}
                        <Box>
                            <Typography variant="subtitle2" sx={{ fontWeight: 700, mb: 1, color: '#94A3B8' }}>
                                Match Winner (1X2)
                            </Typography>
                            <Box display="grid" gridTemplateColumns="repeat(3, 1fr)" gap={1}>
                                <OddWarraper
                                    gridColumn="span 4"
                                    update={undefined}
                                    onClick={() => {
                                        betHandler(
                                            marketOne || { id: `${event.id}_1x2`, home_od: '2.10', marketName: '1X2' },
                                            OddTypes.Home
                                        );
                                    }}
                                    active={checkActive(betslipData, marketOne?.id || `${event.id}_1x2`, OddTypes.Home)}
                                >
                                    <Typography className="odd-attr">{event.home?.name || '1'}</Typography>
                                    <OddNum odd={Number(marketOne?.home_od || 2.10)} />
                                </OddWarraper>
                                <OddWarraper
                                    gridColumn="span 4"
                                    update={undefined}
                                    onClick={() => {
                                        betHandler(
                                            marketOne || { id: `${event.id}_1x2`, draw_od: '3.40', marketName: '1X2' },
                                            OddTypes.Draw
                                        );
                                    }}
                                    active={checkActive(betslipData, marketOne?.id || `${event.id}_1x2`, OddTypes.Draw)}
                                >
                                    <Typography className="odd-attr">Draw (X)</Typography>
                                    <OddNum odd={Number(marketOne?.draw_od || 3.40)} />
                                </OddWarraper>
                                <OddWarraper
                                    gridColumn="span 4"
                                    update={undefined}
                                    onClick={() => {
                                        betHandler(
                                            marketOne || { id: `${event.id}_1x2`, away_od: '3.25', marketName: '1X2' },
                                            OddTypes.Away
                                        );
                                    }}
                                    active={checkActive(betslipData, marketOne?.id || `${event.id}_1x2`, OddTypes.Away)}
                                >
                                    <Typography className="odd-attr">{event.away?.name || '2'}</Typography>
                                    <OddNum odd={Number(marketOne?.away_od || 3.25)} />
                                </OddWarraper>
                            </Box>
                        </Box>

                        {/* Market 2: Total Goals Over / Under */}
                        <Box>
                            <Typography variant="subtitle2" sx={{ fontWeight: 700, mb: 1, color: '#94A3B8' }}>
                                Total Goals Over / Under
                            </Typography>
                            <Stack spacing={1}>
                                {[
                                    { label: 'Over 1.5', underLabel: 'Under 1.5', overOdd: 1.28, underOdd: 3.60, id: 'ou15' },
                                    { label: 'Over 2.5', underLabel: 'Under 2.5', overOdd: 1.85, underOdd: 1.95, id: 'ou25' },
                                    { label: 'Over 3.5', underLabel: 'Under 3.5', overOdd: 3.10, underOdd: 1.35, id: 'ou35' }
                                ].map((m) => (
                                    <Box key={m.id} display="grid" gridTemplateColumns="repeat(2, 1fr)" gap={1}>
                                        <OddWarraper
                                            gridColumn="span 6"
                                            update={undefined}
                                            onClick={() =>
                                                betHandler(
                                                    { id: `${event.id}_${m.id}`, oddName: m.label, odds: String(m.overOdd), marketName: 'Total Goals' },
                                                    OddTypes.Over
                                                )
                                            }
                                            active={checkActive(betslipData, `${event.id}_${m.id}`, OddTypes.Over)}
                                        >
                                            <Typography className="odd-attr">{m.label}</Typography>
                                            <OddNum odd={m.overOdd} />
                                        </OddWarraper>
                                        <OddWarraper
                                            gridColumn="span 6"
                                            update={undefined}
                                            onClick={() =>
                                                betHandler(
                                                    { id: `${event.id}_${m.id}`, oddName: m.underLabel, odds: String(m.underOdd), marketName: 'Total Goals' },
                                                    OddTypes.Under
                                                )
                                            }
                                            active={checkActive(betslipData, `${event.id}_${m.id}`, OddTypes.Under)}
                                        >
                                            <Typography className="odd-attr">{m.underLabel}</Typography>
                                            <OddNum odd={m.underOdd} />
                                        </OddWarraper>
                                    </Box>
                                ))}
                            </Stack>
                        </Box>

                        {/* Market 3: Both Teams to Score (GG/NG) */}
                        <Box>
                            <Typography variant="subtitle2" sx={{ fontWeight: 700, mb: 1, color: '#94A3B8' }}>
                                Both Teams to Score (GG / NG)
                            </Typography>
                            <Box display="grid" gridTemplateColumns="repeat(2, 1fr)" gap={1}>
                                <OddWarraper
                                    gridColumn="span 6"
                                    update={undefined}
                                    onClick={() =>
                                        betHandler(
                                            { id: `${event.id}_btts_modal`, oddName: 'Yes (GG)', odds: '1.75', marketName: 'Both Teams to Score' },
                                            OddTypes.Home
                                        )
                                    }
                                    active={checkActive(betslipData, `${event.id}_btts_modal`, OddTypes.Home)}
                                >
                                    <Typography className="odd-attr">Yes (GG)</Typography>
                                    <OddNum odd={1.75} />
                                </OddWarraper>
                                <OddWarraper
                                    gridColumn="span 6"
                                    update={undefined}
                                    onClick={() =>
                                        betHandler(
                                            { id: `${event.id}_btts_modal`, oddName: 'No (NG)', odds: '2.05', marketName: 'Both Teams to Score' },
                                            OddTypes.Away
                                        )
                                    }
                                    active={checkActive(betslipData, `${event.id}_btts_modal`, OddTypes.Away)}
                                >
                                    <Typography className="odd-attr">No (NG)</Typography>
                                    <OddNum odd={2.05} />
                                </OddWarraper>
                            </Box>
                        </Box>

                        {/* Market 4: Double Chance */}
                        <Box>
                            <Typography variant="subtitle2" sx={{ fontWeight: 700, mb: 1, color: '#94A3B8' }}>
                                Double Chance
                            </Typography>
                            <Box display="grid" gridTemplateColumns="repeat(3, 1fr)" gap={1}>
                                <OddWarraper
                                    gridColumn="span 4"
                                    update={undefined}
                                    onClick={() =>
                                        betHandler(
                                            { id: `${event.id}_dc`, oddName: '1X (Home or Draw)', odds: '1.30', marketName: 'Double Chance' },
                                            OddTypes.Home
                                        )
                                    }
                                    active={checkActive(betslipData, `${event.id}_dc`, OddTypes.Home)}
                                >
                                    <Typography className="odd-attr">1X</Typography>
                                    <OddNum odd={1.30} />
                                </OddWarraper>
                                <OddWarraper
                                    gridColumn="span 4"
                                    update={undefined}
                                    onClick={() =>
                                        betHandler(
                                            { id: `${event.id}_dc`, oddName: '12 (Home or Away)', odds: '1.25', marketName: 'Double Chance' },
                                            OddTypes.Draw
                                        )
                                    }
                                    active={checkActive(betslipData, `${event.id}_dc`, OddTypes.Draw)}
                                >
                                    <Typography className="odd-attr">12</Typography>
                                    <OddNum odd={1.25} />
                                </OddWarraper>
                                <OddWarraper
                                    gridColumn="span 4"
                                    update={undefined}
                                    onClick={() =>
                                        betHandler(
                                            { id: `${event.id}_dc`, oddName: 'X2 (Draw or Away)', odds: '1.65', marketName: 'Double Chance' },
                                            OddTypes.Away
                                        )
                                    }
                                    active={checkActive(betslipData, `${event.id}_dc`, OddTypes.Away)}
                                >
                                    <Typography className="odd-attr">X2</Typography>
                                    <OddNum odd={1.65} />
                                </OddWarraper>
                            </Box>
                        </Box>
                    </Stack>
                </DialogContent>
                <DialogActions sx={{ borderTop: '1px solid #262F3F', px: 2.5, py: 1.5 }}>
                    <Button onClick={() => setModalOpen(false)} sx={{ color: '#00E676', fontWeight: 700 }}>
                        Done
                    </Button>
                </DialogActions>
            </Dialog>
        </>
    );
};

export default Event;
