import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { MediaController } from '../../packages/terminal-core/media';

function makeTrigger(id: string, path: string, token = 'tok'): string {
    const json = JSON.stringify({ v: 1, app: 'gotty-media', id, path, token });
    const b64 = btoa(json).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
    return b64;
}

function setup() {
    const handlers: Array<{ id: number; cb: (data: string) => boolean }> = [];
    const term = {
        parser: {
            registerOscHandler: (id: number, cb: (data: string) => boolean) => {
                handlers.push({ id, cb });
                return { dispose: vi.fn() };
            },
        },
    };
    const container = document.createElement('div');
    document.body.appendChild(container);
    const sent: any[] = [];
    const controller = new MediaController({
        terminal: term as any,
        container,
        send: (json) => sent.push(JSON.parse(json)),
        notify: vi.fn(),
    });
    controller.attach();
    return { controller, handlers, sent, container, term };
}

describe('MediaController', () => {
    afterEach(() => { vi.restoreAllMocks(); });
    beforeEach(() => {
        document.body.innerHTML = '';
        // jsdom's canPlayType always returns ''; simulate a capable browser.
        vi.spyOn(HTMLMediaElement.prototype, 'canPlayType').mockImplementation(function (this: HTMLMediaElement, type: string) {
            return type && type.length > 0 ? 'maybe' : '';
        });
    });

    it('registers OSC 5399 and forwards valid triggers as open requests', () => {
        const { handlers, sent } = setup();
        expect(handlers[0].id).toBe(5399);
        handlers[0].cb(makeTrigger('id-1', '/tmp/a.mp4', 'tok'));
        expect(sent).toHaveLength(1);
        expect(sent[0]).toMatchObject({ op: 'open', id: 'id-1', path: '/tmp/a.mp4', token: 'tok' });
    });

    it('ignores malformed payloads and wrong app namespace', () => {
        const { handlers, sent } = setup();
        handlers[0].cb('!!!not-base64!!!');
        handlers[0].cb(makeTrigger('id-2', '/tmp/a.mp4'));
        // corrupt the app field
        const bad = btoa(JSON.stringify({ v: 1, app: 'other', id: 'x', path: '/p', token: 't' }));
        handlers[0].cb(bad);
        expect(sent.filter(m => m.op === 'open')).toHaveLength(1);
    });

    it('dedupes repeat triggers by nonce', () => {
        const { handlers, sent } = setup();
        handlers[0].cb(makeTrigger('dup', '/tmp/a.mp4'));
        handlers[0].cb(makeTrigger('dup', '/tmp/a.mp4'));
        expect(sent.filter(m => m.op === 'open')).toHaveLength(1);
    });

    it('suppresses triggers during replay', () => {
        const { controller, handlers, sent } = setup();
        controller.setReplayActive(true);
        handlers[0].cb(makeTrigger('replay-id', '/tmp/a.mp4'));
        expect(sent).toHaveLength(0);
        controller.setReplayActive(false);
        handlers[0].cb(makeTrigger('live-id', '/tmp/a.mp4'));
        expect(sent).toHaveLength(1);
    });

    it('shows confirm dialog with path/size/mime on offer', () => {
        const { controller, container } = setup();
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'offer', id: 'o1', path: '/tmp/video.mp4', size: 1024, mime: 'video/mp4' }));
        const dialog = container.querySelector('.gotty-media-dialog');
        expect(dialog).toBeTruthy();
        expect(dialog!.textContent).toContain('/tmp/video.mp4');
        expect(dialog!.textContent).toContain('1.0 KiB');
        expect(dialog!.textContent).toContain('video/mp4');
    });

    it('accept triggers accept control; cancel aborts and clears state', () => {
        const { controller, container, sent } = setup();
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'offer', id: 'o2', path: '/tmp/v.mp4', size: 10, mime: 'video/mp4' }));
        const playBtn = container.querySelector('button.primary') as HTMLButtonElement;
        playBtn.click();
        expect(sent.some(m => m.op === 'accept' && m.id === 'o2')).toBe(true);
        // progress dialog visible now
        expect(container.querySelector('.gotty-media-progress')).toBeTruthy();
        const cancelBtn = container.querySelector('.gotty-media-btns button') as HTMLButtonElement;
        cancelBtn.click();
        expect(sent.some(m => m.op === 'cancel' && m.id === 'o2')).toBe(true);
    });

    it('assembles chunks in order, acks each, opens player on end', () => {
        const { controller, container, sent } = setup();
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'offer', id: 'o3', path: '/tmp/a.bin', size: 3, mime: 'video/mp4' }));
        (container.querySelector('button.primary') as HTMLButtonElement).click();
        const bytes = new Uint8Array([1, 2, 3]);
        const b64 = btoa(String.fromCharCode(...bytes));
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'chunk', id: 'o3', chunk: 0, data: b64, final: true }));
        expect(sent.some(m => m.op === 'ack' && m.chunk === 0)).toBe(true);
        // jsdom lacks createObjectURL; stub it
        (URL as any).createObjectURL = vi.fn(() => 'blob:fake');
        (URL as any).revokeObjectURL = vi.fn();
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'end', id: 'o3' }));
        expect(container.querySelector('.gotty-media-stage')).toBeTruthy();
        expect(container.querySelector('video')).toBeTruthy();
        expect(URL.revokeObjectURL).not.toHaveBeenCalled();
        controller.dispose();
        expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:fake');
    });

    it('rejects truncated media before creating an object URL', () => {
        const { controller, container, sent } = setup();
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'offer', id: 'short', path: '/tmp/a.png', size: 4, mime: 'image/png' }));
        (container.querySelector('button.primary') as HTMLButtonElement).click();
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'chunk', id: 'short', chunk: 0, data: btoa('ab'), final: true }));
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'end', id: 'short' }));
        expect(container.querySelector('.gotty-media-stage')).toBeNull();
        expect(sent.at(-1).op).toBe('cancel');
    });

    it('removes file controls on disconnect and reinstalls them once', () => {
        const { controller, container } = setup();
        const enable = JSON.stringify({op:'file-config',transport:'socket'});
        expect(container.querySelector('.file-browser-btn')).toBeNull();
        controller.handleServerEvent(enable);
        controller.handleServerEvent(JSON.stringify({op:'disconnect'}));
        expect(container.querySelector('.file-browser-btn')).toBeNull();
        controller.handleServerEvent(enable);
        controller.handleServerEvent(enable);
        expect(container.querySelectorAll('.file-browser-btn')).toHaveLength(1);
        controller.dispose();
        expect(container.querySelector('.file-browser-btn')).toBeNull();
    });

    it('out-of-order chunks cancel the transfer as protocol error', () => {
        const { controller, container, sent } = setup();
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'offer', id: 'o4', path: '/tmp/a.bin', size: 6, mime: 'video/mp4' }));
        (container.querySelector('button.primary') as HTMLButtonElement).click();
        const b64 = btoa('ab');
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'chunk', id: 'o4', chunk: 1, data: b64 }));
        expect(sent.some(m => m.op === 'cancel' && m.id === 'o4')).toBe(true);
    });

    it('error events close overlay and clear transfer', () => {
        const { controller, container } = setup();
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'offer', id: 'o5', path: '/tmp/a.bin', size: 6, mime: 'video/mp4' }));
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'error', id: 'o5', error: 'boom' }));
        expect(container.querySelector('.gotty-media-dialog')).toBeFalsy();
    });

    it('unsupported formats offer download instead of play', () => {
        const { controller, container } = setup();
        controller.handleServerEvent(JSON.stringify({ v: 1, op: 'offer', id: 'o6', path: '/tmp/a.xyz', size: 6, mime: 'application/x-weird' }));
        const dialog = container.querySelector('.gotty-media-dialog')!;
        expect(dialog.textContent).toContain('cannot play');
        const buttons = Array.from(dialog.querySelectorAll('button')).map(b => b.textContent);
        expect(buttons).toContain('Download');
        expect(buttons).not.toContain('Play');
    });
});
