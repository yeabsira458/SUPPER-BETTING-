import React from 'react';
import { useNavigate } from 'react-router-dom';
import { Dialog } from '@mui/material';
import { useDispatch } from 'store';
import { ChangePage } from 'store/reducers/menu';
import { PlayerVaultAuthContent } from './PlayerVaultAuth';

const Register = () => {
    const dispatch = useDispatch();
    const navigate = useNavigate();

    const handleClose = () => {
        dispatch(ChangePage(''));
        if (window.location.pathname === '/login' || window.location.pathname === '/register') {
            navigate('/sports');
        }
    };

    return (
        <Dialog
            fullScreen
            open={true}
            onClose={handleClose}
            sx={{
                zIndex: 2000,
                '& .MuiDialog-paper': {
                    bgcolor: '#070A0F',
                    m: 0,
                    p: 0
                }
            }}
        >
            <PlayerVaultAuthContent
                initialMode="register"
                onClose={handleClose}
            />
        </Dialog>
    );
};

export default Register;
