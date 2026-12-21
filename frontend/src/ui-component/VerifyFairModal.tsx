/**
 * VerifyFairModal — Provably-Fair Seed Verification Modal
 *
 * Shown by all casino games via a "Verify Fair Seed" button after a round ends.
 * Fetches GET /api/v1/games/{roundId}/verify and displays:
 *   - Server seed (revealed post-round)
 *   - sha256(serverSeed) hash committed before the round
 *   - Client seed
 *   - Verification tick / cross
 *   - Copy-to-clipboard buttons
 */
import { useState } from 'react';
import {
    Box,
    Button,
    Chip,
    CircularProgress,
    Dialog,
    DialogContent,
    DialogTitle,
    IconButton,
    Stack,
    TextField,
    Tooltip,
    Typography
} from '@mui/material';
import CheckCircleIcon from '@mui/icons-material/CheckCircle';
import CancelIcon from '@mui/icons-material/Cancel';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import CloseIcon from '@mui/icons-material/Close';
import VerifiedIcon from '@mui/icons-material/Verified';
import useCasinoPlay from 'hooks/useCasinoPlay';

interface Props {
    open: boolean;
    onClose: () => void;
    roundId: string | null;
    serverSeedHash?: string; // committed hash shown before play
}

const VerifyFairModal = ({ open, onClose, roundId, serverSeedHash }: Props) => {
    const { verifyRound } = useCasinoPlay();
    const [loading, setLoading] = useState(false);
    const [result, setResult] = useState<{
        server_seed: string;
        server_seed_hash: string;
        client_seed: string;
        hash_verified: boolean;
    } | null>(null);
    const [copied, setCopied] = useState<string | null>(null);

    const handleVerify = async () => {
        if (!roundId) return;
        setLoading(true);
        const data = await verifyRound(roundId);
        setResult(data);
        setLoading(false);
    };

    const copy = (text: string, label: string) => {
        navigator.clipboard.writeText(text).then(() => {
            setCopied(label);
            setTimeout(() => setCopied(null), 1800);
        });
    };

    const handleClose = () => {
        setResult(null);
        onClose();
    };

    return (
        <Dialog
            open={open}
            onClose={handleClose}
            maxWidth="sm"
            fullWidth
            PaperProps={{
                sx: {
                    bgcolor: '#0F1520',
                    color: '#F1F5F9',
                    border: '1px solid #1E2A3A',
                    borderRadius: '12px'
                }
            }}
        >
            <DialogTitle sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', pb: 1 }}>
                <Stack direction="row" alignItems="center" spacing={1}>
                    <VerifiedIcon sx={{ color: '#00E676' }} />
                    <Typography fontWeight={700} fontSize="17px">
                        Verify Fair Seed
                    </Typography>
                </Stack>
                <IconButton size="small" onClick={handleClose} sx={{ color: '#94A3B8' }}>
                    <CloseIcon fontSize="small" />
                </IconButton>
            </DialogTitle>

            <DialogContent>
                <Typography variant="body2" sx={{ color: '#94A3B8', mb: 2, lineHeight: 1.6 }}>
                    Every round is seeded before you bet. After the round the server seed is revealed
                    so you can verify the result was not manipulated.
                    <br />
                    <strong style={{ color: '#CBD5E1' }}>sha256(serverSeed) = serverSeedHash</strong> — check
                    it with any sha256 tool.
                </Typography>

                {/* Show committed hash before fetching the full reveal */}
                {serverSeedHash && !result && (
                    <SeedField
                        label="Server Seed Hash (committed before play)"
                        value={serverSeedHash}
                        onCopy={() => copy(serverSeedHash, 'hash')}
                        copied={copied === 'hash'}
                    />
                )}

                {!result && (
                    <Button
                        fullWidth
                        variant="contained"
                        disabled={loading || !roundId}
                        onClick={handleVerify}
                        sx={{ mt: 2, bgcolor: '#00E676', color: '#0B0E14', fontWeight: 700, '&:hover': { bgcolor: '#00C853' } }}
                    >
                        {loading ? <CircularProgress size={20} sx={{ color: '#0B0E14' }} /> : 'Reveal & Verify Seeds'}
                    </Button>
                )}

                {result && (
                    <Stack spacing={2} mt={1}>
                        <SeedField
                            label="Server Seed (revealed after round)"
                            value={result.server_seed || '(not revealed yet)'}
                            onCopy={() => copy(result.server_seed, 'seed')}
                            copied={copied === 'seed'}
                        />
                        <SeedField
                            label="Server Seed Hash (sha256 commitment)"
                            value={result.server_seed_hash}
                            onCopy={() => copy(result.server_seed_hash, 'hash')}
                            copied={copied === 'hash'}
                        />
                        <SeedField
                            label="Client Seed"
                            value={result.client_seed}
                            onCopy={() => copy(result.client_seed, 'client')}
                            copied={copied === 'client'}
                        />

                        <Box
                            sx={{
                                display: 'flex',
                                alignItems: 'center',
                                gap: 1.5,
                                p: 1.5,
                                borderRadius: '8px',
                                bgcolor: result.hash_verified
                                    ? 'rgba(0, 230, 118, 0.08)'
                                    : 'rgba(239, 68, 68, 0.08)',
                                border: `1px solid ${result.hash_verified ? '#00E676' : '#EF4444'}`
                            }}
                        >
                            {result.hash_verified ? (
                                <CheckCircleIcon sx={{ color: '#00E676', flexShrink: 0 }} />
                            ) : (
                                <CancelIcon sx={{ color: '#EF4444', flexShrink: 0 }} />
                            )}
                            <Typography variant="body2" fontWeight={600} color={result.hash_verified ? '#00E676' : '#EF4444'}>
                                {result.hash_verified
                                    ? 'Verified ✓ — sha256(serverSeed) matches the committed hash'
                                    : 'Verification failed — hash mismatch or seed not yet revealed'}
                            </Typography>
                        </Box>

                        <Chip
                            label={`Round ID: ${roundId}`}
                            size="small"
                            sx={{ bgcolor: '#1E2A3A', color: '#94A3B8', fontSize: '11px', alignSelf: 'flex-start' }}
                        />
                    </Stack>
                )}
            </DialogContent>
        </Dialog>
    );
};

// ── Reusable seed field row ───────────────────────────────────────────────────

interface SeedFieldProps {
    label: string;
    value: string;
    onCopy: () => void;
    copied: boolean;
}

const SeedField = ({ label, value, onCopy, copied }: SeedFieldProps) => (
    <Box>
        <Typography variant="caption" sx={{ color: '#64748B', fontWeight: 600, textTransform: 'uppercase', letterSpacing: '0.05em' }}>
            {label}
        </Typography>
        <Stack direction="row" spacing={1} mt={0.5}>
            <TextField
                value={value}
                fullWidth
                size="small"
                InputProps={{
                    readOnly: true,
                    sx: {
                        fontFamily: 'monospace',
                        fontSize: '12px',
                        bgcolor: '#0B0E14',
                        color: '#CBD5E1',
                        '& fieldset': { borderColor: '#1E2A3A' }
                    }
                }}
            />
            <Tooltip title={copied ? 'Copied!' : 'Copy'}>
                <IconButton
                    size="small"
                    onClick={onCopy}
                    sx={{ color: copied ? '#00E676' : '#64748B', flexShrink: 0 }}
                >
                    <ContentCopyIcon fontSize="small" />
                </IconButton>
            </Tooltip>
        </Stack>
    </Box>
);

export default VerifyFairModal;
