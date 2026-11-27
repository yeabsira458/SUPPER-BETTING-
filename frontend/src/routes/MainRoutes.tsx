import { lazy } from 'react';

import MainLayout from 'layout/MainLayout';
import Loadable from 'ui-component/Loadable';

const SportsPage = Loadable(lazy(() => import('views/sports')));
const InplayPage = Loadable(lazy(() => import('views/sports/inplay')));
const UpcomingPage = Loadable(lazy(() => import('views/sports/upcoming')));
const EventsPage = Loadable(lazy(() => import('views/sports/events')));
const VirtualsPage = Loadable(lazy(() => import('views/virtuals')));
const CrashPage = Loadable(lazy(() => import('views/crash')));
const EVPicksPage = Loadable(lazy(() => import('views/ev-picks')));
const LoginPage = Loadable(lazy(() => import('views/auth/Login')));
const RegisterPage = Loadable(lazy(() => import('views/auth/Register')));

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
            path: '/login',
            element: <LoginPage />
        },
        {
            path: '/register',
            element: <RegisterPage />
        }
    ]
};

export default MainRoutes;
