import { createTheme, PaletteMode } from '@mui/material';

import defaultColor from 'assets/scss/_themes-vars.module.scss';

import { ColorProps } from 'types';

const Palette = (navType: PaletteMode, presetColor: string) => {
    let colors: ColorProps;
    switch (presetColor) {
        case 'default':
        default:
            colors = defaultColor;
    }

    const isDark = navType === 'dark';

    return createTheme({
        palette: {
            mode: navType,
            common: {
                black: '#0B0E14'
            },
            primary: {
                light: '#69F0AE',
                main: isDark ? '#00E676' : '#00C853',
                dark: '#00C853',
                200: '#69F0AE',
                800: '#00A844'
            },
            secondary: {
                light: colors.darkSecondaryLight,
                main: isDark ? '#FFB300' : '#D97706',
                dark: '#F59E0B',
                200: '#FDE68A',
                800: '#B45309'
            },
            error: {
                light: '#FCA5A5',
                main: '#EF4444',
                dark: '#DC2626'
            },
            orange: {
                light: colors.orangeLight,
                main: colors.orangeMain,
                dark: colors.orangeDark
            },
            warning: {
                light: '#FDE68A',
                main: '#FFB300',
                dark: '#D97706'
            },
            success: {
                light: '#86EFAC',
                200: '#69F0AE',
                main: '#22C55E',
                dark: '#16A34A'
            },
            grey: {
                50: '#F8FAFC',
                100: '#F1F5F9',
                500: isDark ? '#94A3B8' : '#64748B',
                600: isDark ? '#94A3B8' : '#475569',
                700: isDark ? '#F1F5F9' : '#334155',
                900: isDark ? '#F1F5F9' : '#0F172A'
            },
            dark: {
                light: '#F1F5F9',
                main: '#151A23',
                dark: '#1E2532',
                800: '#0B0E14',
                900: '#0B0E14'
            },
            text: {
                primary: isDark ? '#F1F5F9' : '#0F172A',
                secondary: isDark ? '#94A3B8' : '#64748B',
                dark: isDark ? '#F1F5F9' : '#0F172A',
                hint: '#94A3B8'
            },
            divider: isDark ? '#262F3F' : '#E2E8F0',
            background: {
                paper: isDark ? '#151A23' : '#FFFFFF',
                default: isDark ? '#0B0E14' : '#F8FAFC'
            }
        }
    });
};

export default Palette;
