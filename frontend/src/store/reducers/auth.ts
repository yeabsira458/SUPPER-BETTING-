import { InitialLoginContextProps } from 'types/auth';
import { createSlice } from '@reduxjs/toolkit';

const initialCurrency = {
    _id: '',
    icon: 'https://boibook.io/SOL.png',
    symbol: 'SOL',
    minBet: 10,
    maxBet: 100000,
    price: 0.1,
    tokenMintAccount: ''
};

const initialUser = {
    _id: '',
    email: '',
    username: '',
    iReferral: '',
    pReferral: '',
    avatar: ''
};

const initialState: InitialLoginContextProps = {
    isInitialized: true,
    isLoggedIn: false,
    code: '',
    betsId: '',
    token: '',
    balance: 0,
    balanceId: '',
    currencyId: '',
    user: initialUser,
    currency: initialCurrency
};

const auth = createSlice({
    name: 'auth',
    initialState,
    reducers: {
        Login(state, action: any) {
            const payload = action.payload || {};
            const user = payload.user || payload;
            const token = payload.access_token || payload.session?.accessToken || payload.token || '';
            const balanceVal = payload.balance?.balance ?? (typeof payload.balance === 'number' ? payload.balance : 1000);

            state.user = user;
            state.token = token;
            state.balance = balanceVal;
            state.balanceId = payload.balance?._id || user.id || 'default_wallet';
            state.currency = payload.balance?.currency || payload.currency || initialCurrency;
            state.currencyId = payload.balance?.currency?._id || user.currency || 'KES';
            state.isLoggedIn = true;
            state.isInitialized = true;
        },

        UpdateInfo(state, action: any) {
            state.user = action.payload;
        },

        UpdateBalance(state, action: any) {
            state.balance = typeof action.payload === 'number' ? action.payload : Number(action.payload) || state.balance;
        },

        UpdateBalances(state, action: any) {
            const balance = action.payload || {};
            if (typeof balance === 'number') {
                state.balance = balance;
            } else if (typeof balance.balance === 'number') {
                state.balance = balance.balance;
            } else if (balance.balance !== undefined) {
                state.balance = Number(balance.balance) || 0;
            }
            if (balance.currency) {
                state.currency = balance.currency;
            }
        },

        SetCode(state, action: any) {
            state.code = action.payload;
        },

        SetBetsId(state, action: any) {
            state.betsId = action.payload;
        },

        Logout(state, action: any) {
            state.token = '';
            state.balance = 0;
            state.balanceId = '';
            state.currencyId = '';
            state.user = initialUser;
            state.currency = initialCurrency;
            state.isLoggedIn = false;
            state.isInitialized = true;
            state = { ...state };
            if (
                window.location.pathname.toString().indexOf('blackjack') !== -1 ||
                window.location.pathname.toString().indexOf('roulette') !== -1
            ) {
                window.location.reload();
            }
        }
    }
});

export default auth.reducer;

export const { Login, Logout, UpdateInfo, UpdateBalances, UpdateBalance, SetCode, SetBetsId } = auth.actions;
