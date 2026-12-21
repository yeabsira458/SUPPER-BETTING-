import React, { createContext } from 'react';
import { Logout } from 'store/reducers/auth';
import Loader from 'ui-component/Loader';
import { APIContextType } from 'types/auth';
import { useDispatch, useSelector } from 'store';
import axios from 'utils/axios';

const APIContext = createContext<APIContextType | null>(null);

export const APIProvider = ({ children }: { children: React.ReactElement }) => {
    const dispatch = useDispatch();
    const state = useSelector((store) => store.auth);
    const { user, currencyId, balanceId, code } = state;
    const userId = user?._id;

    const resetPassword = (email: string) => console.log(email);

    const login = async (email: string, password: string, recaptcha: string | null) => {
        const data = await axios.post('/api/v1/auth/login', { identifier: email, password, recaptcha });
        return data;
    };

    const register = async (email: string, username: string, password: string, recaptcha: string) => {
        const data = await axios.post('/api/v1/auth/register', {
            rReferral: code,
            email,
            phone_number: username,
            password,
            full_name: username,
            recaptcha
        });
        return data;
    };

    const logout = () => {
        dispatch(Logout({}));
    };

    const forgotPassword = async (email: string, recaptcha: string) => {
        const res = await axios.post('api/v2/users/forgot', { email, recaptcha });
        return res;
    };

    const changePassword = async (data: any) => {
        const res = await axios.post('api/v2/users/c-password', data);
        return res;
    };

    const checkAddress = async (publicAddress: string) => {
        const res = await axios.post('api/v2/users/a-check', { publicAddress });
        return res;
    };

    const signInAddress = async (publicAddress: string, signature: string) => {
        const res = await axios.post('api/v2/users/a-signin', { publicAddress, signature });
        return res;
    };

    const signInSolana = async (publicAddress: string, signature: string) => {
        const res = await axios.post('api/v2/users/s-signin', {
            publicAddress,
            signature
        });
        return res;
    };

    const signUpAddress = async (publicAddress: string) => {
        const params = { publicAddress, rReferral: code };
        const res = await axios.post('api/v2/users/a-signup', params);
        return res;
    };

    const updateUserInfo = async (info: any) => {
        const res = await axios.post('api/v2/users/info', { ...info, userId });
        return res;
    };

    const getReferral = async () => {
        const res = await axios.post('api/v2/users/referral', { userId });
        return res;
    };

    const getTransactions = async () => {
        const res = await axios.post('api/v2/payments/get-transaction', { userId });
        return res;
    };

    const getBalances = async () => {
        try {
            const res = await axios.get('/api/v1/users/me/wallet');
            return res;
        } catch (e) {
            return axios.post('api/v2/payments/get-balance', { userId });
        }
    };

    const getCurrency = async () => {
        const res = await axios.post('api/v2/payments/get-currency', {});
        return res;
    };

    const addCurrency = async (currency: string) => {
        const res = await axios.post('api/v2/payments/add-currency', { userId, currency });
        return res;
    };

    const changeCurrency = async (currency: string) => {
        const res = await axios.post('api/v2/payments/use-currency', { userId, currency });
        return res;
    };

    const deposit = async (payload?: number | { amount: number; method?: string; sender_account?: string; reference_id?: string }) => {
        const body =
            typeof payload === 'object' && payload !== null
                ? { ...payload, userId, currencyId, balanceId }
                : { amount: payload || 100, userId, currencyId, balanceId };
        const res = await axios.post('/api/v1/payments/deposit', body);
        return res;
    };

    const depositSolana = async (transaction: any) => {
        const res = await axios.post('api/v2/payments/s-deposit', { userId, balanceId, currencyId, ...transaction });
        return res;
    };

    const depositMetamask = async (transaction: any) => {
        const res = await axios.post('api/v2/payments/m-deposit', { userId, balanceId, currencyId, ...transaction });
        return res;
    };

    const withdrawal = async (address: string, method: number | string, amount: number, accountName?: string) => {
        const res = await axios.post('/api/v1/payments/withdraw', {
            userId,
            currencyId,
            balanceId,
            address,
            account: address,
            account_name: accountName,
            method,
            amount
        });
        return res;
    };

    const cancelWithdrawal = async (_id: string) => {
        const res = await axios.post('api/v2/payments/c-withdrawal', { userId, _id });
        return res;
    };

    const betSport = async (data: any, type: string, stake: number) => {
        const idempotencyKey = 'bet_' + Date.now() + '_' + Math.random().toString(36).substring(2, 9);
        const res = await axios.post(
            '/api/v1/bets',
            {
                bet_type: (type || 'single').toUpperCase(),
                stake: Number(stake),
                selections: data,
                userId,
                currency: currencyId
            },
            {
                headers: {
                    'Idempotency-Key': idempotencyKey
                }
            }
        );
        return res;
    };

    const getMybets = async (status: string) => {
        try {
            const res = await axios.get('/api/v1/bets/history');
            return res;
        } catch (e) {
            return axios.post('api/v2/sports/history', { status, userId });
        }
    };

    const getCasinoHistory = async (type: number, perPage: number) => {
        try {
            const url = type === 0 ? '/api/v1/games/history/me' : '/api/v1/games/history';
            const res = await axios.get(url);
            return res;
        } catch (e) {
            return axios.post('api/v2/games/history', { type, perPage, userId });
        }
    };

    const uploadFile = async (data: FormData) => {
        const res = await axios.post('api/v2/files/', data);
        return res;
    };

    const deleteFile = async (uri: string) => {
        const res = await axios.post('api/v2/files/delete', { uri });
        return res;
    };

    if (state.isInitialized !== undefined && !state.isInitialized) {
        return <Loader />;
    }

    return (
        <APIContext.Provider
            value={{
                login,
                register,
                logout,
                forgotPassword,
                checkAddress,
                signInAddress,
                signInSolana,
                signUpAddress,
                changePassword,
                resetPassword,
                updateUserInfo,
                getReferral,
                getTransactions,
                getBalances,
                getCurrency,
                addCurrency,
                changeCurrency,
                deposit,
                depositSolana,
                depositMetamask,
                withdrawal,
                cancelWithdrawal,
                betSport,
                getMybets,
                getCasinoHistory,
                uploadFile,
                deleteFile
            }}
        >
            {children}
        </APIContext.Provider>
    );
};

export default APIContext;
