import { marked } from 'marked';
import DOMPurify from 'dompurify';
import { attachImageZoom } from './image-zoom';

type Entry = { name: string; dir?: boolean };
export type FileResult = {
    id: string;
    op: 'file';
    error?: string;
    host?: string;
    root?: string;
    path?: string;
    entries?: Entry[];
    more?: boolean;
    offset?: number;
    size: number;
    modified?: number;
    mime?: string;
    data?: string;
    ticket?: string;
};
type Page = { entries: Entry[]; next?: number };

const css = `
.gfb{--line:#ffffff1a;--quiet:#abb4c3;--rail:30%;color-scheme:dark;background:#171a20;color:#eef2fa;border:1px solid #49505b;border-radius:14px;padding:0;width:min(1180px,94vw);height:min(840px,88dvh);max-width:100vw;max-height:100dvh;margin:auto;box-shadow:0 28px 100px #0009;font:14px/1.45 system-ui,sans-serif;overflow:hidden}
.gfb::backdrop{background:#080b1199;backdrop-filter:blur(3px)}
.gfb[open]{display:flex;flex-direction:column}
.gfb *{box-sizing:border-box}
.gfb button,.gfb input{font:inherit;color:inherit;border:0;border-radius:6px;padding:5px 9px;background:transparent;min-height:32px;cursor:pointer;flex:none}
.gfb button:hover,.gfb button:focus-visible{background:#ffffff15}
.gfb button:disabled{opacity:.35;cursor:default}
.gfb header,.gfb footer,.gfb .tools{display:flex;align-items:center;gap:4px;min-width:0;padding:10px 12px;background:#252932;flex:none}
.gfb header{border-bottom:1px solid var(--line)}
.gfb header button{font-size:18px}
.gfb header input{width:150px;background:#15181e;cursor:text}
.gfb .path,.gfb .caption{overflow:hidden;white-space:nowrap;text-overflow:ellipsis;flex:1;min-width:0}
.gfb .path{direction:rtl;text-align:left;unicode-bidi:plaintext}
.gfb main{display:flex;flex:1;min-height:0}
.gfb nav{width:clamp(185px,var(--rail),65%);background:#20242c;padding:8px;overflow:auto;flex:none}
.gfb .split{width:5px;cursor:col-resize;touch-action:none;border-left:1px solid var(--line)}
.gfb .split:hover{background:#71adfa}
.gfb .item{display:flex;width:100%;text-align:left;align-items:center;gap:7px;white-space:pre;min-height:34px}
.gfb .folder{display:flex;align-items:center}
.gfb .folder .item{flex:1;min-width:0}
.gfb .enter{color:var(--quiet);font-size:18px}
.gfb .item span{overflow:hidden;text-overflow:ellipsis}
.gfb .item b{font-size:15px;color:#8abbff;min-width:18px;font-weight:500}
.gfb .item.current{background:#345e9b;color:white}
.gfb .pane{display:flex;flex-direction:column;min-width:0;flex:1;position:relative}
.gfb .preview{flex:1;min-height:0;display:flex;flex-direction:column;align-items:center;justify-content:center;overflow:auto;color:var(--quiet);overflow-wrap:anywhere}
.gfb .preview p{padding:12px}
.gfb .canvas{width:100%;height:100%;display:grid;place-items:center;overflow:hidden;grid-template-columns:minmax(0,1fr);grid-template-rows:minmax(0,1fr);cursor:grab}
.gfb .canvas img,.gfb video{max-width:100%;max-height:100%;object-fit:contain}
.gfb audio{width:min(84%,500px)}
.gfb iframe{width:100%;height:100%;border:none}
.gfb .tools{justify-content:center;padding:5px;background:transparent}
.gfb .tools:empty{display:none}
.gfb .doc{height:100%;width:100%;overflow:auto;padding:18px 24px;color:#e6e9ef;user-select:text}
.gfb .doc pre,.gfb .doc code{color:#bbdbff;background:#11151a;white-space:pre-wrap;tab-size:4}
.gfb .doc pre{padding:12px}
.gfb .doc ol.source{font:13px/1.55 ui-monospace,monospace;white-space:pre-wrap;tab-size:4;padding-left:5em}
.gfb li::marker{color:#828fa3}
.gfb footer{border-top:1px solid var(--line);color:var(--quiet);font-size:13px}
.gfb footer button{background:#ffffff0d;color:#f5f7ff}
.gfb.quick{width:100vw;height:100dvh;border-radius:0}
.gfb.quick nav,.gfb.quick .split,.gfb.quick header>*:not(.path,.close-files),.gfb .mobile-back{display:none}
@media(max-width:700px){
.gfb{width:100vw;height:100dvh;border:0;border-radius:0}
.gfb nav{width:100%}
.gfb .split,.gfb:not(.selected) .pane,.gfb.selected nav,.gfb.selected header>*:not(.path,.mobile-back,.close-files),.gfb header .history{display:none}
.gfb.selected header .mobile-back{display:block}
.gfb header input{width:90px}
.gfb .item{min-height:44px}
.gfb header,.gfb footer{padding:6px}
.gfb footer{padding-bottom:max(6px,env(safe-area-inset-bottom))}
.gfb footer button{padding:5px}
}
`;

function element<K extends keyof HTMLElementTagNameMap>(tag: K, cls = '', text = '') {
    const el = document.createElement(tag);
    el.className = cls;
    el.textContent = text;
    return el;
}
function button(text: string, label: string, run: () => void, cls = '') {
    const b = element('button', cls, text);
    b.title = label;
    b.setAttribute('aria-label', label);
    b.onclick = run;
    return b;
}
const join = (parent: string, name: string) => (parent === '.' ? name : parent + '/' + name);
const parentOf = (path: string) => (path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : '.');
function bytes(n: number) {
    if (n < 1024) return n + ' B';
    const i = Math.min(3, Math.floor(Math.log2(n) / 10));
    return (n / 1024 ** i).toFixed(1) + [' B', ' KiB', ' MiB', ' GiB'][i];
}
function decode(data = '') {
    const bin = atob(data);
    const view = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; ++i) view[i] = bin.charCodeAt(i);
    return view;
}

export class FileBrowser {
    private dialog = element('dialog', 'gfb');
    private path = element('div', 'path');
    private filter = element('input');
    private tree = element('nav');
    private preview = element('section', 'preview');
    private caption = element('div', 'caption');
    private tools = element('div', 'tools');
    private download = button('Download', 'Download selected file', () => this.save());
    private quick = button('Quick Look', 'Toggle Quick Look', () => this.toggleQuick());
    private back = button('‹', 'Back', () => this.navigate(this.history[--this.index], false), 'history');
    private forward = button('›', 'Forward', () => this.navigate(this.history[++this.index], false), 'history');
    private up = button('↑', 'Parent folder', () => this.navigate(parentOf(this.dir)));
    private history: string[] = [];
    private index = -1;
    private root = '';
    private dir = '.';
    private folders = new Map<string, Page>();
    private expanded = new Set<string>();
    private selected = '';
    private selectionFailed = false;
    private stat?: FileResult;
    private serial = 0;
    private generation = 0;
    private selection = 0;
    private pending = new Map<string, (r: FileResult) => void>();
    private urls: string[] = [];
    private session = Math.random().toString(36).slice(2);
    private directUrl = '';
    private downloadUrl = '';

    constructor(
        private send: (json: string) => void,
        private direct: boolean,
        private restoreFocus: () => void,
    ) {
        const style = element('style', '', css);
        const header = element('header');
        this.dialog.setAttribute('aria-label', 'File browser');
        this.filter.placeholder = 'Filter files';
        this.filter.autocomplete = 'off';
        this.filter.type = 'search';
        this.filter.setAttribute('aria-label', 'Filter files');
        this.filter.oninput = () => this.renderTree();
        header.append(
            button('‹', 'Show files', () => this.clearSelection(), 'mobile-back'),
            this.back,
            this.forward,
            this.up,
            button('⌂', 'Terminal directory', () => this.openDirectory('terminal')),
            this.path,
            this.filter,
            button('↻', 'Refresh', () => this.navigate(this.dir, false)),
            button('×', 'Close file browser', () => this.close(), 'close-files'),
        );
        const main = element('main');
        const split = element('div', 'split');
        split.onpointerdown = (e) => split.setPointerCapture(e.pointerId);
        split.onpointermove = (e) => {
            if (split.hasPointerCapture(e.pointerId))
                this.dialog.style.setProperty('--rail', e.clientX - main.getBoundingClientRect().left + 'px');
        };
        const pane = element('div', 'pane');
        pane.append(this.preview, this.tools);
        this.tree.setAttribute('aria-label', 'Files');
        main.append(this.tree, split, pane);
        const footer = element('footer');
        footer.append(this.caption, this.download, this.quick);
        this.dialog.append(style, header, main, footer);
        this.dialog.oncancel = (e) => {
            e.preventDefault();
            if (this.dialog.classList.contains('quick')) this.toggleQuick();
            else if (this.selected && matchMedia('(max-width:700px)').matches) this.clearSelection();
            else this.close();
        };
        this.dialog.onkeydown = (e) => this.key(e);
        this.dialog.onclick = (e) => {
            if (e.target !== this.dialog) return;
            const rect = this.dialog.getBoundingClientRect();
            if (e.clientX < rect.left || e.clientX > rect.right || e.clientY < rect.top || e.clientY > rect.bottom)
                this.close();
        };
    }

    open() {
        if (this.dialog.open) return;
        document.body.append(this.dialog);
        this.dialog.showModal();
        this.tree.tabIndex = -1;
        this.tree.focus();
        this.index = -1;
        this.history = [];
        this.openDirectory('root');
    }

    close() {
        if (!this.dialog.open) return;
        this.generation++;
        this.clearSelection();
        this.folders.clear();
        this.tree.replaceChildren();
        this.dialog.close();
        this.dialog.remove();
        for (const [id, finish] of this.pending) finish({ id, op: 'file', size: 0, error: 'Disconnected' });
        this.restoreFocus();
    }

    receive(r: FileResult) {
        this.pending.get(r.id)?.(r);
    }

    private request(op: string, path = '.', offset = 0): Promise<FileResult> {
        const id = 'fb-' + this.session + '-' + ++this.serial;
        return new Promise((resolve, reject) => {
            const timer = setTimeout(
                () => this.receive({ id, op: 'file', size: 0, error: 'Request timed out' }),
                30000,
            );
            this.pending.set(id, (r) => {
                clearTimeout(timer);
                this.pending.delete(id);
                if (r.error) reject(new Error(r.error));
                else resolve(r);
            });
            this.send(JSON.stringify({ v: 1, id, op, path, offset }));
        });
    }

    private async openDirectory(target: 'root' | 'terminal') {
        const generation = ++this.generation;
        this.clearSelection();
        try {
            const r = await this.request('cwd');
            if (generation !== this.generation) return;
            this.root = r.host + ' · ' + r.root;
            this.navigate(target === 'root' ? '.' : r.path || '.');
        } catch (e) {
            if (generation === this.generation) this.caption.textContent = String(e);
        }
    }

    private navigate(path: string, push = true) {
        if (push && this.history[this.index] !== path) {
            this.history.splice(++this.index, Infinity, path);
        }
        this.generation++;
        this.dir = path;
        this.back.disabled = this.index < 1;
        this.forward.disabled = this.index >= this.history.length - 1;
        this.up.disabled = path === '.';
        this.path.textContent = this.path.title = path === '.' ? this.root : this.root.replace(/\/$/, '') + '/' + path;
        this.filter.value = '';
        this.folders.clear();
        this.expanded.clear();
        this.clearSelection();
        this.tree.scrollTop = 0;
        this.loadFolder(path);
    }

    private async loadFolder(path: string, offset = 0) {
        const generation = this.generation;
        const previous = this.folders.get(path)?.entries || [];
        this.caption.textContent = 'Loading…';
        try {
            const r = await this.request('list', path, offset);
            if (generation !== this.generation) return;
            const entries = previous.concat(r.entries || []);
            entries.sort(
                (a, b) =>
                    Number(!!b.dir) - Number(!!a.dir) || a.name.localeCompare(b.name, undefined, { numeric: true }),
            );
            this.folders.set(path, { entries, next: r.more ? r.offset : undefined });
            this.renderTree();
            if (!this.selected) this.caption.textContent = entries.length + (r.more ? '+' : '') + ' items';
            else this.describe();
        } catch (e) {
            if (generation === this.generation) this.caption.textContent = String(e);
        }
    }

    private renderTree() {
        const focused = (document.activeElement as HTMLElement)?.dataset?.path;
        this.tree.replaceChildren();
        const query = this.filter.value.trim().toLowerCase();
        const render = (dir: string, depth: number) => {
            const folder = this.folders.get(dir);
            if (!folder) return;
            for (const entry of folder.entries) {
                const path = join(dir, entry.name);
                const open = this.expanded.has(path);
                if (!entry.name.toLowerCase().includes(query) && !open) continue;
                const row = button(
                    '',
                    entry.name,
                    () => {
                        if (!entry.dir) return this.select(path);
                        if (open) this.expanded.delete(path);
                        else {
                            this.expanded.add(path);
                            if (!this.folders.has(path)) this.loadFolder(path);
                        }
                        this.renderTree();
                    },
                    'item' + (this.selected === path ? ' current' : ''),
                );
                row.style.paddingLeft = 9 + depth * 16 + 'px';
                row.dataset.path = path;
                if (entry.dir) {
                    row.setAttribute('aria-expanded', String(open));
                    // Keep folder navigation available on touch screens as well.
                    const enter = button('›', 'Open folder ' + entry.name, () => this.navigate(path), 'enter');
                    const line = element('div', 'folder');
                    line.append(row, enter);
                    this.tree.append(line);
                } else {
                    row.dataset.file = '';
                    row.ondblclick = () => this.toggleQuick(true);
                }
                const icon = entry.dir
                    ? open
                        ? '▾ ▰'
                        : '▸ ▰'
                    : /\.(jpe?g|png|webp|gif|avif)$/i.test(path)
                      ? '▧'
                      : /\.(mp4|webm|mov)$/i.test(path)
                        ? '▷'
                        : /\.(wav|mp3|flac|m4a|ogg)$/i.test(path)
                          ? '♫'
                          : '☰';
                row.append(element('b', '', icon), element('span', '', entry.name));
                if (!entry.dir) this.tree.append(row);
                if (focused === path) row.focus({ preventScroll: true });
                if (open) render(path, depth + 1);
            }
            if (folder.next) {
                const more = button('Load more…', 'Load more files', async () => {
                    more.disabled = true;
                    await this.loadFolder(dir, folder.next);
                    more.disabled = false;
                });
                this.tree.append(more);
            }
        };
        render(this.dir, 0);
        if (!this.tree.childElementCount) this.tree.append(element('p', '', query ? 'No matches' : 'Empty folder'));
    }

    private key(e: KeyboardEvent) {
        if (e.target === this.filter || e.target instanceof HTMLMediaElement || e.altKey || e.ctrlKey || e.metaKey)
            return;
        if (e.key === ' ' && this.selected) {
            e.preventDefault();
            this.toggleQuick();
        } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
            e.preventDefault();
            const files = Array.from(this.tree.querySelectorAll<HTMLButtonElement>('[data-file]'));
            const i = files.findIndex((b) => b.dataset.path === this.selected);
            const next = files[i < 0 ? 0 : i + (e.key === 'ArrowDown' ? 1 : -1)];
            if (next) {
                next.click();
                next.scrollIntoView({ block: 'nearest' });
            }
        } else if (
            e.key === 'Enter' &&
            e.target instanceof HTMLButtonElement &&
            e.target.hasAttribute('aria-expanded')
        ) {
            e.preventDefault();
            this.navigate(e.target.dataset.path!);
        }
    }

    private toggleQuick(force?: boolean) {
        if (!this.selected) return;
        const active = this.dialog.classList.toggle('quick', force ?? !this.dialog.classList.contains('quick'));
        this.quick.textContent = active ? 'Exit preview' : 'Quick Look';
    }

    private clearSelection() {
        this.selection++;
        if (this.stat?.ticket)
            this.send(JSON.stringify({ op: 'release', id: this.stat.id, token: this.stat.ticket, v: 1 }));
        this.stat = undefined;
        this.directUrl = this.downloadUrl = '';
        this.selected = '';
        this.dialog.classList.remove('selected', 'quick');
        this.quick.textContent = 'Quick Look';
        this.quick.disabled = this.download.disabled = true;
        this.tree.querySelector('.current')?.classList.remove('current');
        this.preview.querySelectorAll<HTMLMediaElement>('video,audio').forEach((m) => {
            m.removeAttribute('src');
            m.load();
        });
        this.preview.replaceChildren(element('p', '', 'Select a file to preview'));
        this.tools.replaceChildren();
        this.caption.textContent = '';
        for (const url of this.urls) URL.revokeObjectURL(url);
        this.urls = [];
    }

    private describe() {
        if (!this.stat) return;
        const name = this.selected.split('/').pop();
        this.caption.textContent = this.caption.title =
            name + ' · ' + bytes(this.stat.size) + ' · ' + new Date(this.stat.modified!).toLocaleString();
    }

    private async select(path: string) {
        if (path === this.selected && !this.selectionFailed) return;
        this.selectionFailed = false;
        const quick = this.dialog.classList.contains('quick');
        this.clearSelection();
        this.selected = path;
        this.dialog.classList.add('selected');
        if (quick) this.toggleQuick(true);
        this.tree
            .querySelectorAll<HTMLButtonElement>('[data-file]')
            .forEach((b) => b.classList.toggle('current', b.dataset.path === path));
        this.preview.textContent = 'Loading…';
        this.quick.disabled = false;
        const selection = this.selection;
        try {
            const stat = await this.request('stat', path);
            if (selection !== this.selection) {
                if (stat.ticket) this.send(JSON.stringify({ op: 'release', id: stat.id, token: stat.ticket, v: 1 }));
                return;
            }
            this.stat = stat;
            if (stat.ticket && this.direct)
                this.directUrl = new URL('-/file?key=' + encodeURIComponent(stat.ticket), document.baseURI).href;
            this.quick.disabled = this.download.disabled = false;
            this.describe();
            const mime = stat.mime || '';
            if (/^image\//.test(mime)) {
                if (stat.size > 4 * 1024 * 1024 && /image\/(jpeg|png|gif)/.test(mime)) {
                    try {
                        const thumb = await this.request('thumbnail', path);
                        if (selection !== this.selection) return;
                        this.picture('data:image/jpeg;base64,' + thumb.data, true);
                        return;
                    } catch {
                        if (selection !== this.selection) return;
                    }
                }
                await this.original(selection);
            } else if (/^(video|audio)\//.test(mime)) {
                const player = element(mime.startsWith('audio/') ? 'audio' : 'video');
                player.controls = true;
                player.preload = 'metadata';
                player.onerror = () => {
                    if (selection === this.selection && player.getAttribute('src'))
                        this.preview.textContent = 'Cannot play this format. Download to open locally.';
                };
                player.src = this.directUrl || (await this.blob(selection, mime));
                if (selection !== this.selection) return;
                this.preview.replaceChildren(player);
                player.play().catch(() => {
                    /* Browser requires a second user gesture. */
                });
            } else if (mime === 'application/pdf') {
                const frame = element('iframe');
                frame.title = 'PDF preview';
                frame.src = await this.blob(selection, mime);
                if (selection === this.selection) this.preview.replaceChildren(frame);
            } else if (/\.(zip|tar)$/i.test(path)) {
                const r = await this.request('archive', path);
                if (selection !== this.selection) return;
                const list = element('div', 'doc');
                for (const item of r.entries || [])
                    list.append(element('div', '', (item.dir ? '▰ ' : '') + item.name));
                if (r.more) list.append(element('p', '', 'Listing truncated'));
                this.preview.replaceChildren(list);
            } else if (
                mime.startsWith('text/') ||
                /\.(md|markdown|json|svg|xml|log|txt|csv|go|py|js|ts|tsx|yaml|yml|toml|sh|rs|c|h|cpp|css|html)$/i.test(
                    path,
                )
            ) {
                await this.textPreview(selection);
            } else this.preview.textContent = 'No preview available · ' + mime;
        } catch (e) {
            if (selection === this.selection) {
                this.selectionFailed = true;
                this.preview.textContent = String(e);
            }
        }
    }

    private async original(selection: number) {
        try {
            const url = this.directUrl || (await this.blob(selection, this.stat!.mime!));
            if (selection === this.selection) this.picture(url, false);
        } catch (e) {
            if (selection === this.selection) this.preview.textContent = String(e);
        }
    }

    private picture(url: string, thumbnail: boolean) {
        const wrap = element('div', 'canvas');
        const img = element('img');
        img.alt = this.selected;
        const zoom = attachImageZoom(wrap, img);
        img.onerror = () => {
            if (wrap.isConnected) this.preview.textContent = 'Cannot decode image';
        };
        img.onload = () => {
            if (wrap.isConnected && !thumbnail)
                this.caption.textContent += ' · ' + img.naturalWidth + ' × ' + img.naturalHeight;
        };
        img.src = url;
        wrap.append(img);
        this.preview.replaceChildren(wrap);
        const fit = () => {
            img.style.maxWidth = img.style.maxHeight = '100%';
            zoom(0);
        };
        this.tools.replaceChildren(
            button('−', 'Zoom out', () => zoom(0.8)),
            button('Fit', 'Fit image', fit),
            button('1:1', 'Actual size', () => {
                img.style.maxWidth = img.style.maxHeight = 'none';
                zoom(0);
            }),
            button('+', 'Zoom in', () => zoom(1.25)),
        );
        if (thumbnail)
            this.tools.append(button('Load original', 'Load original', () => this.original(this.selection)));
    }

    private async textPreview(selection: number) {
        const doc = element('div', 'doc');
        const source = element('ol', 'source');
        const decoder = new TextDecoder();
        let offset = 0,
            text = '';
        const markdown = /\.(md|markdown)$/i.test(this.selected);
        const more = button('Read more', 'Read more', () => read());
        const read = async () => {
            more.disabled = true;
            try {
                const r = await this.request('read', this.selected, offset);
                if (selection !== this.selection) return;
                const data = decode(r.data);
                offset += data.length;
                const remaining = offset < this.stat!.size;
                if (r.size !== this.stat!.size || (!data.length && remaining))
                    throw Error('File changed. Refresh the folder.');
                text += decoder.decode(data, { stream: remaining });
                const scroll = doc.scrollTop;
                const lines = text.split('\n', 20001);
                if (lines.length > 20000) {
                    doc.replaceChildren(element('pre', '', text));
                } else if (markdown) {
                    // Never load remote resources or run embedded HTML from the file.
                    const html = marked.parse(text, { async: false });
                    doc.innerHTML = DOMPurify.sanitize(html, {
                        ALLOWED_TAGS: [
                            'p',
                            'h1',
                            'h2',
                            'h3',
                            'h4',
                            'h5',
                            'h6',
                            'strong',
                            'em',
                            'del',
                            'ul',
                            'ol',
                            'li',
                            'blockquote',
                            'pre',
                            'code',
                            'br',
                            'hr',
                            'table',
                            'thead',
                            'tbody',
                            'tr',
                            'th',
                            'td',
                        ],
                        ALLOWED_ATTR: [],
                    });
                } else {
                    source.replaceChildren();
                    for (const line of lines) source.append(element('li', '', line || ' '));
                    doc.replaceChildren(source);
                }
                this.preview.replaceChildren(doc);
                doc.scrollTop = scroll;
                this.tools.replaceChildren();
                if (remaining)
                    this.tools.append(
                        offset < 2 * 1024 * 1024 ? more : element('span', '', 'Preview limited to 2 MiB'),
                    );
            } catch (e) {
                if (selection === this.selection) this.preview.textContent = String(e);
            } finally {
                more.disabled = false;
            }
        };
        await read();
    }

    // Socket-only hosts use bounded, demand-driven reads. Only one block is
    // outstanding. Changing the selection stops the loop before its next read.
    private async blob(selection: number, type: string) {
        const size = this.stat!.size;
        if (size > 512 * 1024 * 1024) throw Error('File exceeds the 512 MiB in-memory limit');
        const parts: Uint8Array<ArrayBuffer>[] = [];
        for (let offset = 0; offset < size; ) {
            const r = await this.request('read', this.selected, offset);
            if (selection !== this.selection) throw Error('Cancelled');
            const data = decode(r.data);
            if (!data.length || r.size !== size || offset + data.length > size)
                throw Error('File changed. Refresh the folder.');
            parts.push(data);
            offset += data.length;
            this.caption.textContent = bytes(offset) + ' / ' + bytes(size);
        }
        this.describe();
        const url = URL.createObjectURL(new Blob(parts, { type }));
        this.urls.push(url);
        return url;
    }

    private async save() {
        const selection = this.selection;
        this.download.disabled = true;
        try {
            const a = element('a');
            a.download = this.selected.split('/').pop()!;
            a.href = this.directUrl
                ? this.directUrl + '&download=1'
                : (this.downloadUrl ||= await this.blob(selection, 'application/octet-stream'));
            if (selection === this.selection) a.click();
        } catch (e) {
            if (selection === this.selection) this.caption.textContent = String(e);
        } finally {
            if (selection === this.selection) this.download.disabled = false;
        }
    }
}
