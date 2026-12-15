import {FileBrowser, type FileResult} from './file-browser';
import {attachImageZoom} from './image-zoom';

/**
 * Browser media playback for GoTTY (gotty-play).
 *
 * Architecture (see docs/MEDIA_DESIGN.md):
 * - A shell helper emits OSC 5399 with a base64url JSON payload (path/id/token).
 * - The browser forwards an `open` control message to the server, which probes
 *   the file and replies with an `offer` (canonical path/size/mime).
 * - The user confirms in a dialog showing the real metadata; chunks then stream
 *   with a sliding-window cumulative ack, assemble into a Blob, and play in an
 *   overlay using native <video>/<audio>/<img> elements.
 *
 * Framework-free by design: this module must work identically in the gotty
 * (preact) and hub (React) frontends.
 */

export interface MediaTrigger {
    v: number;
    app: string;
    id: string;
    path: string;
    token: string;
}

export interface MediaServerEvent {
    v: number;
    op: 'offer' | 'error' | 'chunk' | 'end';
    id: string;
    path?: string;
    size?: number;
    mime?: string;
    chunk?: number;
    data?: string;
    final?: boolean;
    error?: string;
}

interface ActiveTransfer {
    id: string;
    path: string;
    size: number;
    mime: string;
    parts: Uint8Array[];
    received: number;      // bytes received
    ackedUpTo: number;     // highest contiguous chunk index received
    nextExpected: number;  // next chunk index expected
    complete: boolean;
    objectUrl?: string;
}

const OSC_MEDIA_ID = 5399;
const MAX_SEEN_IDS = 64;

function base64UrlDecode(s: string): string {
    let b64 = s.replace(/-/g, '+').replace(/_/g, '/');
    // atob rejects missing padding; helpers emit unpadded base64url.
    b64 += '='.repeat((4 - (b64.length % 4)) % 4);
    const bin = atob(b64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    return new TextDecoder().decode(bytes);
}

function base64ToBytes(b64: string): Uint8Array {
    const bin = atob(b64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    return bytes;
}

function humanSize(n: number): string {
    const units = ['B', 'KiB', 'MiB', 'GiB'];
    let v = n, u = 0;
    while (v >= 1024 && u < units.length - 1) { v /= 1024; u++; }
    return `${v.toFixed(v >= 100 || u === 0 ? 0 : 1)} ${units[u]}`;
}

const STYLE = `
.gotty-media-backdrop{position:absolute;inset:0;background:rgba(0,0,0,.55);z-index:10010;display:flex;align-items:center;justify-content:center}
.gotty-media-dialog{background:#1e1e2e;color:#cdd6f4;border:1px solid #45475a;border-radius:10px;padding:16px 20px;max-width:520px;min-width:min(320px,90vw);max-height:90dvh;overflow:auto;font:13px/1.5 system-ui,sans-serif;box-shadow:0 8px 32px rgba(0,0,0,.5)}
.gotty-media-dialog h3{margin:0 0 10px;font-size:14px;color:#cba6f7}
.gotty-media-row{margin:4px 0;word-break:break-all}
.gotty-media-label{opacity:.6;display:inline-block;min-width:64px}
.gotty-media-btns{display:flex;gap:8px;justify-content:flex-end;margin-top:14px}
.gotty-media-btns button{padding:6px 16px;border-radius:6px;border:1px solid #45475a;background:#313244;color:#cdd6f4;cursor:pointer;font-size:13px}
.gotty-media-btns button.primary{background:#89b4fa;color:#11111b;border-color:#89b4fa;font-weight:600}
.gotty-media-btns button:hover{filter:brightness(1.15)}
.gotty-media-warn{color:#f38ba8;margin-top:8px}
.gotty-media-progress{height:8px;background:#313244;border-radius:4px;margin-top:10px;overflow:hidden}
.gotty-media-progress>div{height:100%;background:#89b4fa;transition:width .2s}
.gotty-media-stage{position:absolute;inset:0;background:rgba(0,0,0,.9);z-index:10010;display:flex;align-items:center;justify-content:center;flex-direction:column}
.gotty-media-stage video,.gotty-media-stage audio,.gotty-media-stage img{max-width:95%;max-height:92%;object-fit:contain}
.gotty-media-stage .gotty-media-closebtn{position:absolute;top:10px;right:14px;background:none;border:none;color:#cdd6f4;font-size:26px;cursor:pointer;z-index:61}
.gotty-media-imgwrap{overflow:hidden;max-width:95%;max-height:92%;display:flex;align-items:center;justify-content:center}
`;

export class MediaController {
    private term: any; // xterm.js Terminal (structurally typed to avoid dependency)
    private container: HTMLElement;
    private send: (json: string) => void;
    private notify: (message: string, timeout: number) => void;
    private seenIds: string[] = [];
    private replayActive = false;
    private transfer: ActiveTransfer | null = null;
    private oscDisposable: { dispose(): void } | null = null;
    private files?: FileBrowser;
    private readonly onFileBrowser?: (browser?: FileBrowser) => void;
    private fileButton?: HTMLButtonElement;
    private removeKeys?: () => void;
    private overlay: HTMLElement | null = null;
    private styleEl: HTMLStyleElement | null = null;

    constructor(opts: {
        terminal: any;
        container: HTMLElement;
        send: (json: string) => void;
        /** Integrations with their own toolbar receive the live browser on connect. */
        onFileBrowser?: (browser?: FileBrowser) => void;
        notify?: (message: string, timeout: number) => void;
    }) {
        this.term = opts.terminal;
        this.container = opts.container;
        this.send = opts.send;
        this.onFileBrowser = opts.onFileBrowser;
        this.notify = opts.notify ?? ((msg) => console.warn('[media]', msg));
    }

    attach(): void {
        if (!this.term?.parser?.registerOscHandler) return;
        this.oscDisposable = this.term.parser.registerOscHandler(OSC_MEDIA_ID, (data: string) => {
            this.handleOscPayload(data);
            return true;
        });
    }

    setReplayActive(active: boolean): void {
        this.replayActive = active;
    }

    dispose(): void {
        this.oscDisposable?.dispose();
        this.oscDisposable = null;
        this.disconnect();
        this.styleEl?.remove();
        this.styleEl = null;
    }

    private disconnect(): void {
        this.files?.close();
        if (this.files) this.onFileBrowser?.(undefined);
        this.files = undefined;
        this.fileButton?.remove();
        this.fileButton = undefined;
        this.reset();
    }

    private enableFiles(direct: boolean) {
        if (this.files) return;
        this.files = new FileBrowser(this.send, direct, () => this.term.focus?.(), command => this.term.input(command));
        if (this.onFileBrowser) {
            this.onFileBrowser(this.files);
            return;
        }
        const b = document.createElement('button');
        b.className = 'file-browser-btn';
        b.title = 'Browse files';
        b.setAttribute('aria-label', b.title);
        b.style.cssText = 'position:'+(direct?'fixed':'absolute')+';top:42px;right:46px;width:28px;height:28px;background:rgba(0,0,0,.7);color:#fff;padding:0;border-radius:4px;z-index:1000;cursor:pointer;border:none;display:grid;place-items:center';
        b.innerHTML = '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M2 6a2 2 0 0 1 2-2h6l2 3h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2Z"/><path d="M2 10h20"/></svg>';
        b.onclick = () => this.files?.open();
        this.container.append(b);
        this.fileButton = b;
    }

    private reset(): void {
        this.closeOverlay();
        if (this.transfer) this.sendControl({ v: 1, op: 'cancel', id: this.transfer.id });
        this.transfer = null;
    }

    private handleOscPayload(data: string): void {
        // Never act on triggers replayed from history after a refresh/reconnect.
        if (this.replayActive) return;
        let trigger: MediaTrigger;
        try {
            trigger = JSON.parse(base64UrlDecode(data));
        } catch {
            return;
        }
        if (!trigger || trigger.app !== 'gotty-media' || typeof trigger.id !== 'string' ||
            typeof trigger.path !== 'string' || typeof trigger.token !== 'string') {
            return;
        }
        // Dedupe by nonce: output redraws must not open a second dialog.
        if (this.seenIds.includes(trigger.id)) return;
        this.seenIds.push(trigger.id);
        if (this.seenIds.length > MAX_SEEN_IDS) this.seenIds.shift();
        this.sendControl({ v: 1, op: 'open', id: trigger.id, path: trigger.path, token: trigger.token });
    }

    private sendControl(msg: Record<string, unknown>): void {
        try {
            this.send(JSON.stringify(msg));
        } catch (err) {
            console.warn('[media] send failed', err);
        }
    }

    /** Called by the WebTTY layer for every inbound 'f' frame payload. */
    handleServerEvent(payload: string): void {
        let ev: MediaServerEvent | FileResult | {op:'file-config';transport:string} | {op:'disconnect'};
        try {
            ev = JSON.parse(payload);
        } catch {
            return;
        }
        switch (ev.op) {
            case 'file-config':
                this.enableFiles(ev.transport === 'direct');
                break;
            case 'disconnect':
                this.disconnect();
                break;
            case 'file':
                this.files?.receive(ev);
                break;
            case 'offer':
                this.handleOffer(ev);
                break;
            case 'error':
                this.handleError(ev);
                break;
            case 'chunk':
                this.handleChunk(ev);
                break;
            case 'end':
                this.handleEnd(ev);
                break;
        }
    }

    private handleOffer(ev: MediaServerEvent): void {
        if (!ev.id || !ev.path || typeof ev.size !== 'number' || !ev.mime) return;
        // A new offer supersedes anything in flight (server cancels the old one).
        this.reset();
        this.transfer = {
            id: ev.id, path: ev.path, size: ev.size, mime: ev.mime,
            parts: [], received: 0, ackedUpTo: -1, nextExpected: 0, complete: false,
        };
        this.showConfirmDialog(ev);
    }

    private handleError(ev: MediaServerEvent): void {
        if (this.transfer && ev.id === this.transfer.id) {
            this.closeOverlay();
            this.transfer = null;
        }
        if (ev.error) this.notify(ev.error, 6000);
    }

    private handleChunk(ev: MediaServerEvent): void {
        const t = this.transfer;
        if (!t || ev.id !== t.id || typeof ev.chunk !== 'number' || typeof ev.data !== 'string') return;
        // Cumulative-ack protocol guarantees ordering; anything else is a protocol error.
        if (t.complete || ev.chunk !== t.nextExpected) {
            this.sendControl({ v: 1, op: 'cancel', id: t.id });
            this.closeOverlay();
            this.transfer = null;
            this.notify('Media transfer protocol error', 6000);
            return;
        }
        const bytes = base64ToBytes(ev.data);
        if (bytes.length > t.size - t.received) {
            this.reset();
            this.notify('Media exceeds expected size', 6000);
            return;
        }
        t.parts.push(bytes);
        t.received += bytes.length;
        t.ackedUpTo = ev.chunk;
        t.nextExpected++;
        if (ev.final) t.complete = true;
        this.sendControl({ v: 1, op: 'ack', id: t.id, chunk: ev.chunk });
        this.updateProgress();
    }

    private handleEnd(ev: MediaServerEvent): void {
        const t = this.transfer;
        if (!t || ev.id !== t.id || t.objectUrl) return;
        if (!t.complete || t.received !== t.size) {
            this.reset();
            this.notify('Incomplete media transfer', 6000);
            return;
        }
        this.closeOverlay();
        const blob = new Blob(t.parts as any, { type: t.mime });
        t.parts = [];
        t.objectUrl = URL.createObjectURL(blob);
        this.showPlayer(t);
    }

    // ---------- UI ----------

    private ensureStyle(): void {
        if (this.styleEl) return;
        this.styleEl = document.createElement('style');
        this.styleEl.textContent = STYLE;
        document.head.appendChild(this.styleEl);
    }

    private closeOverlay(): void {
        this.removeKeys?.();
        this.removeKeys = undefined;
        this.overlay?.querySelectorAll('video,audio').forEach(el => {
            el.removeAttribute('src');
            (el as HTMLMediaElement).load();
        });
        if (this.transfer?.objectUrl) {
            URL.revokeObjectURL(this.transfer.objectUrl);
            if (this.transfer) this.transfer.objectUrl = undefined;
        }
        this.overlay?.remove();
        this.overlay = null;
    }

    private mountOverlay(el: HTMLElement): void {
        this.overlay?.remove();
        this.overlay = el;
        this.container.appendChild(el);
    }

    private el(tag: string, cls: string, text?: string): HTMLElement {
        const e = document.createElement(tag);
        if (cls) e.className = cls;
        if (text !== undefined) e.textContent = text; // never innerHTML: paths are attacker-influenced
        return e;
    }

    private playable(mime: string): { ok: boolean; kind: 'video' | 'audio' | 'image' | 'none' } {
        if (mime.startsWith('image/')) return { ok: true, kind: 'image' };
        if (mime.startsWith('video/')) {
            const v = document.createElement('video');
            return { ok: v.canPlayType(mime) !== '', kind: 'video' };
        }
        if (mime.startsWith('audio/')) {
            const a = document.createElement('audio');
            return { ok: a.canPlayType(mime) !== '', kind: 'audio' };
        }
        return { ok: false, kind: 'none' };
    }

    private showConfirmDialog(ev: MediaServerEvent): void {
        this.ensureStyle();
        const t = this.transfer!;
        const backdrop = this.el('div', 'gotty-media-backdrop') as HTMLElement;
        const dialog = this.el('div', 'gotty-media-dialog') as HTMLElement;
        const name = ev.path!.split('/').pop() || ev.path!;
        dialog.appendChild(this.el('h3', '', 'Play media in browser?'));

        const rows: Array<[string, string]> = [
            ['File', name],
            ['Path', ev.path!],
            ['Size', humanSize(ev.size!)],
            ['Type', ev.mime!],
        ];
        for (const [label, value] of rows) {
            const row = this.el('div', 'gotty-media-row') as HTMLElement;
            const l = this.el('span', 'gotty-media-label', label) as HTMLElement;
            row.appendChild(l);
            row.appendChild(document.createTextNode(value));
            dialog.appendChild(row);
        }

        const play = this.playable(ev.mime!);
        if (!play.ok) {
            dialog.appendChild(this.el('div', 'gotty-media-warn',
                `This browser cannot play ${ev.mime}. You can download the file instead.`));
        }

        const btns = this.el('div', 'gotty-media-btns') as HTMLElement;
        const cancelBtn = this.el('button', '', 'Cancel') as HTMLButtonElement;
        cancelBtn.onclick = () => {
            this.sendControl({ v: 1, op: 'cancel', id: t.id });
            this.closeOverlay();
            this.transfer = null;
        };
        btns.appendChild(cancelBtn);
        if (!play.ok) {
            const dlBtn = this.el('button', '', 'Download') as HTMLButtonElement;
            dlBtn.onclick = () => this.acceptTransfer(true);
            btns.appendChild(dlBtn);
        } else {
            const okBtn = this.el('button', 'primary', play.kind === 'image' ? 'View' : 'Play') as HTMLButtonElement;
            okBtn.onclick = () => this.acceptTransfer(false);
            btns.appendChild(okBtn);
        }
        dialog.appendChild(btns);
        backdrop.appendChild(dialog);
        backdrop.addEventListener('click', (e) => { if (e.target === backdrop) cancelBtn.click(); });
        this.mountOverlay(backdrop);
    }

    private downloadOnly = false;

    private acceptTransfer(download: boolean): void {
        const t = this.transfer;
        if (!t) return;
        this.downloadOnly = download;
        this.sendControl({ v: 1, op: 'accept', id: t.id });
        this.showProgress();
    }

    private progressBar: HTMLElement | null = null;
    private progressText: HTMLElement | null = null;

    private showProgress(): void {
        this.ensureStyle();
        const t = this.transfer!;
        const backdrop = this.el('div', 'gotty-media-backdrop') as HTMLElement;
        const dialog = this.el('div', 'gotty-media-dialog') as HTMLElement;
        dialog.appendChild(this.el('h3', '', `Receiving ${t.path.split('/').pop() || 'media'}`));
        this.progressText = this.el('div', 'gotty-media-row', '0%') as HTMLElement;
        dialog.appendChild(this.progressText);
        const bar = this.el('div', 'gotty-media-progress') as HTMLElement;
        this.progressBar = this.el('div', '') as HTMLElement;
        bar.appendChild(this.progressBar);
        dialog.appendChild(bar);
        const btns = this.el('div', 'gotty-media-btns') as HTMLElement;
        const cancelBtn = this.el('button', '', 'Cancel') as HTMLButtonElement;
        cancelBtn.onclick = () => {
            this.sendControl({ v: 1, op: 'cancel', id: t.id });
            this.closeOverlay();
            this.transfer = null;
        };
        btns.appendChild(cancelBtn);
        dialog.appendChild(btns);
        backdrop.appendChild(dialog);
        this.mountOverlay(backdrop);
        this.updateProgress();
    }

    private updateProgress(): void {
        const t = this.transfer;
        if (!t || !this.progressBar || !this.progressText) return;
        const pct = t.size > 0 ? Math.min(100, (t.received / t.size) * 100) : 0;
        this.progressBar.style.width = `${pct}%`;
        this.progressText.textContent = `${humanSize(t.received)} / ${humanSize(t.size)} (${pct.toFixed(0)}%)`;
    }

    private showPlayer(t: ActiveTransfer): void {
        this.ensureStyle();
        const stage = this.el('div', 'gotty-media-stage') as HTMLElement;
        const closeBtn = this.el('button', 'gotty-media-closebtn', '✕') as HTMLButtonElement;
        const dismiss = () => {
            this.closeOverlay();
            this.transfer = null;
            this.term.focus?.();
        };
        closeBtn.onclick = dismiss;
        stage.appendChild(closeBtn);

        if (this.downloadOnly) {
            const a = document.createElement('a');
            a.href = t.objectUrl!;
            a.download = t.path.split('/').pop() || 'download';
            a.click();
            dismiss();
            return;
        }

        const play = this.playable(t.mime);
        if (play.kind === 'video' || play.kind === 'audio') {
            const player = document.createElement(play.kind);
            player.controls = true;
            player.src = t.objectUrl!;
            player.onerror = () => this.notify('Cannot decode this media file', 6000);
            stage.appendChild(player);
            player.play()?.catch(() => { /* Native controls remain available. */ });
        } else {
            const wrap = this.el('div', 'gotty-media-imgwrap');
            const img = document.createElement('img');
            img.src = t.objectUrl!;
            attachImageZoom(wrap, img);
            wrap.appendChild(img);
            stage.appendChild(wrap);
        }
        const keyHandler = (e: KeyboardEvent) => {
            if (e.key === 'Escape') {
                e.preventDefault();
                e.stopPropagation();
                dismiss();
            }
        };
        document.addEventListener('keydown', keyHandler, true);
        this.removeKeys = () => document.removeEventListener('keydown', keyHandler, true);
        stage.onclick = e => { if (e.target === stage) dismiss(); };
        this.mountOverlay(stage);
        closeBtn.focus();
    }
}
