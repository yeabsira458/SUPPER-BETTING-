import { memo, useEffect, useState } from 'react';
import {
    FormControl, MenuItem, Select, SelectChangeEvent,
    Stack, Table, TableBody, TableCell, TableContainer,
    TableHead, TableRow, Typography
} from '@mui/material';
import { FormattedMessage } from 'react-intl';
import moment from 'moment';
import { useSelector } from 'store';
import { WTab, WTabs } from 'ui-component';
import axios from 'utils/axios';

interface HistoryRow {
    game_id: string;
    game_name: string;
    game_icon: string;
    amount: number;
    profit: number;
    status: string;
    created_at: string;
    currency: string;
    username: string;
}

const History = () => {
    const { isLoggedIn, user } = useSelector((state) => state.auth);
    const [histories, setHistories] = useState<HistoryRow[]>([]);
    const [perPage, setPerPage] = useState('10');
    const [activeTab, setActiveTab] = useState<number>(0);

    useEffect(() => {
        if (!isLoggedIn && activeTab === 0) { setActiveTab(1); return; }
        const url = activeTab === 0
            ? '/api/v1/games/history/me'
            : '/api/v1/games/history';
        axios.get(url)
            .then(({ data }) => setHistories(Array.isArray(data) ? data.slice(0, Number(perPage)) : []))
            .catch(() => setHistories([]));
    }, [activeTab, perPage, isLoggedIn]);

    return (
        <>
            <Stack direction="row" justifyContent="space-between" alignItems="center">
                <WTabs value={activeTab} onChange={(_, i) => setActiveTab(i)} aria-label="casino history tabs" variant="scrollable" scrollButtons="auto">
                    <WTab label={<FormattedMessage id="My Bets" />} disabled={!isLoggedIn} />
                    <WTab label={<FormattedMessage id="All Bets" />} />
                </WTabs>
                <FormControl sx={{ m: 1, minWidth: 60 }} size="small">
                    <Select value={perPage} onChange={(e: SelectChangeEvent) => setPerPage(e.target.value)}>
                        {[10, 20, 30, 40, 50].map(n => <MenuItem key={n} value={n}>{n}</MenuItem>)}
                    </Select>
                </FormControl>
            </Stack>
            <TableContainer>
                <Table>
                    <TableHead>
                        <TableRow>
                            <TableCell sx={{ pl: 3 }}><FormattedMessage id="Game" /></TableCell>
                            <TableCell><FormattedMessage id="User" /></TableCell>
                            <TableCell><FormattedMessage id="Bet Amount" /></TableCell>
                            <TableCell><FormattedMessage id="Payout" /></TableCell>
                            <TableCell sx={{ pr: 3 }}><FormattedMessage id="Time" /></TableCell>
                        </TableRow>
                    </TableHead>
                    <TableBody>
                        {histories.map((item, key) => (
                            <TableRow hover key={key}>
                                <TableCell sx={{ pl: 3 }}>
                                    <Stack direction="row" alignItems="center" spacing={0.5}>
                                        <Typography fontSize="18px">{item.game_icon}</Typography>
                                        <Typography>{item.game_name}</Typography>
                                    </Stack>
                                </TableCell>
                                <TableCell>
                                    <Typography sx={{ maxWidth: 100, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                                        {activeTab === 0 ? (user?.username || 'You') : item.username}
                                    </Typography>
                                </TableCell>
                                <TableCell>
                                    <Typography>{item.amount?.toFixed(2)}</Typography>
                                </TableCell>
                                <TableCell>
                                    <Typography color={item.status === 'WIN' ? 'success.main' : 'error.main'}>
                                        {item.profit >= 0 ? `+${item.profit.toFixed(2)}` : item.profit.toFixed(2)}
                                    </Typography>
                                </TableCell>
                                <TableCell sx={{ pr: 3 }}>
                                    <Typography>{moment(item.created_at).format('hh:mm A')}</Typography>
                                </TableCell>
                            </TableRow>
                        ))}
                        {histories.length === 0 && (
                            <TableRow>
                                <TableCell colSpan={5} align="center" sx={{ color: '#64748B', py: 3 }}>
                                    No bets yet
                                </TableCell>
                            </TableRow>
                        )}
                    </TableBody>
                </Table>
            </TableContainer>
        </>
    );
};

export default memo(History);
