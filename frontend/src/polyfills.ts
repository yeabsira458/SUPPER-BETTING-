import { Buffer } from 'buffer';
import process from 'process';

if (typeof window !== 'undefined') {
    (window as any).global = window;
    (window as any).Buffer = Buffer;
    (window as any).process = process;
}
if (typeof globalThis !== 'undefined') {
    (globalThis as any).Buffer = Buffer;
    (globalThis as any).process = process;
}
