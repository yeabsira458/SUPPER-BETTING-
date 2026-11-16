import React, { useEffect, useRef } from 'react';
import { Box } from '@mui/material';

export interface VirtualMatchState {
    id: string;
    home_team: {
        id: string;
        name: string;
        short_name: string;
        attack: number;
        defense: number;
    };
    away_team: {
        id: string;
        name: string;
        short_name: string;
        attack: number;
        defense: number;
    };
    phase: 'BETTING' | 'SIMULATING' | 'SETTLED';
    phase_time_remaining: number;
    minute: number;
    home_score: number;
    away_score: number;
    ball_x: number; // 0 - 100
    ball_y: number; // 0 - 60
    possession: string;
    last_action: string;
    commentary: string;
    odds: {
        home_win: string;
        draw: string;
        away_win: string;
        over_25: string;
        under_25: string;
        both_score: string;
        no_goal: string;
    };
    recent_events?: Array<{
        minute: number;
        team: string;
        action: string;
        commentary: string;
    }>;
}

interface MatchTrackerCanvasProps {
    match: VirtualMatchState | null;
}

const MatchTrackerCanvas: React.FC<MatchTrackerCanvasProps> = ({ match }) => {
    const canvasRef = useRef<HTMLCanvasElement | null>(null);
    const ballPosRef = useRef({ x: 50, y: 30 });
    const targetBallRef = useRef({ x: 50, y: 30 });
    const trailRef = useRef<Array<{ x: number; y: number; alpha: number }>>([]);
    const goalAnimRef = useRef(0);

    // Sync target ball position when match updates
    useEffect(() => {
        if (match) {
            targetBallRef.current = {
                x: match.ball_x || 50,
                y: match.ball_y || 30,
            };
            if (match.last_action === 'GOAL') {
                goalAnimRef.current = 60; // 60 frames of goal celebration
            }
        }
    }, [match]);

    // 60 FPS Pitch & Ball rendering loop
    useEffect(() => {
        const canvas = canvasRef.current;
        if (!canvas) return;
        const ctx = canvas.getContext('2d');
        if (!ctx) return;

        let animationFrameId: number;

        const render = () => {
            const width = canvas.width;
            const height = canvas.height;

            // 1. Draw Pitch Grass with Alternating Mowed Stripes
            const stripeCount = 10;
            const stripeWidth = width / stripeCount;
            for (let i = 0; i < stripeCount; i++) {
                ctx.fillStyle = i % 2 === 0 ? '#1b4d24' : '#1e5629';
                ctx.fillRect(i * stripeWidth, 0, stripeWidth, height);
            }

            // 2. Draw Pitch Boundary and White Markings
            ctx.strokeStyle = 'rgba(255, 255, 255, 0.75)';
            ctx.lineWidth = 2;

            const padX = 20;
            const padY = 15;
            const pitchW = width - padX * 2;
            const pitchH = height - padY * 2;

            // Outer Boundary
            ctx.strokeRect(padX, padY, pitchW, pitchH);

            // Halfway Line
            ctx.beginPath();
            ctx.moveTo(width / 2, padY);
            ctx.lineTo(width / 2, height - padY);
            ctx.stroke();

            // Center Circle
            ctx.beginPath();
            ctx.arc(width / 2, height / 2, height * 0.18, 0, Math.PI * 2);
            ctx.stroke();

            // Center Spot
            ctx.fillStyle = '#ffffff';
            ctx.beginPath();
            ctx.arc(width / 2, height / 2, 3, 0, Math.PI * 2);
            ctx.fill();

            // Left Penalty Box (Home goal area)
            const boxW = pitchW * 0.16;
            const boxH = pitchH * 0.52;
            const boxY = height / 2 - boxH / 2;
            ctx.strokeRect(padX, boxY, boxW, boxH);

            // Left 6-yard Goal Area
            const smallW = boxW * 0.35;
            const smallH = boxH * 0.5;
            ctx.strokeRect(padX, height / 2 - smallH / 2, smallW, smallH);

            // Right Penalty Box (Away goal area)
            ctx.strokeRect(width - padX - boxW, boxY, boxW, boxH);

            // Right 6-yard Goal Area
            ctx.strokeRect(width - padX - smallW, height / 2 - smallH / 2, smallW, smallH);

            // Radar Zone Overlay Labels
            ctx.fillStyle = 'rgba(255, 255, 255, 0.2)';
            ctx.font = '10px Inter, sans-serif';
            ctx.textAlign = 'center';
            ctx.fillText('DEFENSIVE THIRD', padX + pitchW * 0.16, padY + 12);
            ctx.fillText('MIDDLE THIRD', width / 2, padY + 12);
            ctx.fillText('ATTACKING THIRD', width - padX - pitchW * 0.16, padY + 12);

            // 3. Smooth Ball Physics (Linear Interpolation)
            const current = ballPosRef.current;
            const target = targetBallRef.current;
            current.x += (target.x - current.x) * 0.12;
            current.y += (target.y - current.y) * 0.12;

            // Map ball coordinates (0-100, 0-60) to pitch canvas pixels
            const ballPixelX = padX + (current.x / 100) * pitchW;
            const ballPixelY = padY + (current.y / 60) * pitchH;

            // Store Trail
            trailRef.current.push({ x: ballPixelX, y: ballPixelY, alpha: 0.8 });
            if (trailRef.current.length > 8) {
                trailRef.current.shift();
            }

            // Draw Glowing Trail
            for (let i = 0; i < trailRef.current.length; i++) {
                const t = trailRef.current[i];
                t.alpha *= 0.88;
                ctx.fillStyle = `rgba(255, 215, 0, ${t.alpha * 0.4})`;
                ctx.beginPath();
                ctx.arc(t.x, t.y, 4 * (i / trailRef.current.length), 0, Math.PI * 2);
                ctx.fill();
            }

            // Draw Possession Aura Pulse
            const isHomePossession = match?.possession === 'home';
            const pulseRadius = 14 + Math.sin(Date.now() * 0.008) * 3;
            ctx.fillStyle = isHomePossession ? 'rgba(33, 150, 243, 0.35)' : 'rgba(244, 67, 54, 0.35)';
            ctx.beginPath();
            ctx.arc(ballPixelX, ballPixelY, pulseRadius, 0, Math.PI * 2);
            ctx.fill();

            // Draw Ball
            ctx.fillStyle = '#ffffff';
            ctx.beginPath();
            ctx.arc(ballPixelX, ballPixelY, 6, 0, Math.PI * 2);
            ctx.fill();

            // Ball outline & shadow
            ctx.strokeStyle = '#000000';
            ctx.lineWidth = 1.5;
            ctx.stroke();

            // 4. Action Banner / Goal Celebration Overlay
            if (goalAnimRef.current > 0) {
                goalAnimRef.current--;
                ctx.fillStyle = 'rgba(0, 0, 0, 0.65)';
                ctx.fillRect(0, height / 2 - 35, width, 70);

                ctx.fillStyle = '#ffd700';
                ctx.font = 'bold 36px Inter, sans-serif';
                ctx.textAlign = 'center';
                ctx.shadowColor = '#ff9800';
                ctx.shadowBlur = 15;
                ctx.fillText('⚽ GOAL! ⚽', width / 2, height / 2 + 12);
                ctx.shadowBlur = 0;
            }

            animationFrameId = requestAnimationFrame(render);
        };

        render();

        return () => {
            cancelAnimationFrame(animationFrameId);
        };
    }, [match]);

    return (
        <Box
            sx={{
                width: '100%',
                position: 'relative',
                borderRadius: '12px',
                overflow: 'hidden',
                boxShadow: '0 8px 32px rgba(0, 0, 0, 0.4)',
                border: '1px solid rgba(255, 255, 255, 0.1)',
                backgroundColor: '#1b4d24',
            }}
        >
            <canvas
                ref={canvasRef}
                width={800}
                height={400}
                style={{
                    width: '100%',
                    height: 'auto',
                    display: 'block',
                }}
            />
        </Box>
    );
};

export default MatchTrackerCanvas;
