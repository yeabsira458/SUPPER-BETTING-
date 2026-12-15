import { lazy } from 'react';

import MainLayout from 'layout/MainLayout';
import Loadable from 'ui-component/Loadable';
import SportsPage from 'views/sports';
import MyBetsHistory from 'views/mybets/MyBetsHistory';
import PlayerVaultAuth from 'views/auth/PlayerVaultAuth';
import PaymentApprovals from 'views/admin/PaymentApprovals';
const InplayPage = Loadable(lazy(() => import('views/sports/inplay')));
const UpcomingPage = Loadable(lazy(() => import('views/sports/upcoming')));
const EventsPage = Loadable(lazy(() => import('views/sports/events')));
const VirtualsPage = Loadable(lazy(() => import('views/virtuals')));
const CrashPage = Loadable(lazy(() => import('views/crash')));
const EVPicksPage = Loadable(lazy(() => import('views/ev-picks')));

const MainRoutes = {
    path: '/',
    element: <MainLayout />,
    children: [
        {
            path: '/',
            element: <SportsPage />
        },
        {
            path: '/sports',
            element: <SportsPage />
        },
        {
            path: '/sports/:sportsId',
            element: <SportsPage />
        },
        {
            path: '/sports/:sportsId/:tabId',
            element: <SportsPage />
        },
        {
            path: '/inplay',
            element: <InplayPage />
        },
        {
            path: '/inplay/:sportsId',
            element: <InplayPage />
        },
        {
            path: '/upcoming',
            element: <UpcomingPage />
        },
        {
            path: '/upcoming/:sportsId',
            element: <UpcomingPage />
        },
        {
            path: '/events/:id',
            element: <EventsPage />
        },
        {
            path: '/virtuals',
            element: <VirtualsPage />
        },
        {
            path: '/crash',
            element: <CrashPage />
        },
        {
            path: '/ev-picks',
            element: <EVPicksPage />
        },
        {
            path: '/my-bets',
            element: <MyBetsHistory />
        },
        {
            path: '/admin/payments',
            element: <PaymentApprovals />
        },
        {
            path: '/login',
            element: <PlayerVaultAuth initialMode="login" />
        },
        {
            path: '/register',
            element: <PlayerVaultAuth initialMode="register" />
        },
        {
            path: '/auth',
            element: <PlayerVaultAuth />
        }
    ]
};

export default MainRoutes;
