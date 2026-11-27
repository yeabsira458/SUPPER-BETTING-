import { createContext, ReactNode, useEffect } from 'react';
import { PaletteMode } from '@mui/material';

import defaultConfig from 'config';
import useLocalStorage from 'hooks/useLocalStorage';

import { CustomizationProps } from 'types/config';

const initialState: CustomizationProps = {
    ...defaultConfig,
    onChangeLocale: () => {},
    onChangeNavType: () => {}
};

const ConfigContext = createContext(initialState);

type ConfigProviderProps = {
    children: ReactNode;
};

function ConfigProvider({ children }: ConfigProviderProps) {
    const [config, setConfig] = useLocalStorage('berry-config', {
        fontFamily: initialState.fontFamily,
        borderRadius: initialState.borderRadius,
        outlinedFilled: initialState.outlinedFilled,
        navType: initialState.navType,
        boxShadow: initialState.boxShadow,
        presetColor: initialState.presetColor,
        locale: initialState.locale,
        rtlLayout: initialState.rtlLayout
    });

    useEffect(() => {
        if (typeof document !== 'undefined') {
            document.documentElement.setAttribute('data-theme', config.navType || 'dark');
        }
    }, [config.navType]);

    const onChangeLocale = (locale: string) => {
        setConfig({
            ...config,
            locale
        });
    };

    const onChangeNavType = (navType: PaletteMode) => {
        setConfig({
            ...config,
            navType
        });
    };

    return (
        <ConfigContext.Provider
            value={{
                ...config,
                onChangeLocale,
                onChangeNavType
            }}
        >
            {children}
        </ConfigContext.Provider>
    );
}

export { ConfigProvider, ConfigContext };
