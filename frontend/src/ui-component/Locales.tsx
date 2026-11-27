import React, { useState, useEffect } from 'react';

import { IntlProvider, MessageFormatElement } from 'react-intl';
import useConfig from 'hooks/useConfig';
import Axios from 'utils/axios';

interface LocalsProps {
    children: React.ReactNode;
}

const Locales = ({ children }: LocalsProps) => {
    const { locale } = useConfig();
    const [messages, setMessages] = useState<Record<string, string> | Record<string, MessageFormatElement[]> | undefined>({});

    useEffect(() => {
        Axios.post('api/v1/languages/word/', { id: locale || 'en' })
            .then(({ data }) => {
                if (data && typeof data === 'object') {
                    setMessages(data);
                }
            })
            .catch(() => {
                setMessages({});
            });
    }, [locale]);

    return (
        <IntlProvider locale={locale || 'en'} defaultLocale="en" messages={messages || {}} onError={() => {}}>
            {children}
        </IntlProvider>
    );
};

export default Locales;
