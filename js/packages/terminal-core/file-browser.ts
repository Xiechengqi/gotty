import { marked } from 'marked';
import DOMPurify from 'dompurify';
import { attachImageZoom } from './image-zoom';

import { css } from './file-browser-style';
import { icon, fileKind, type Icon } from './file-icons';
import { highlight, artwork } from './file-preview';
type Entry = { name: string; dir?: boolean; size: number; modified?: number };
type Row = Entry & { path: string; depth: number };
const modes = ['grid', 'list', 'columns', 'gallery'] as const;
type Mode = (typeof modes)[number];
const base = (path: string) => path.split('/').pop()!;
const collator = new Intl.Collator(undefined, { numeric: true });
const valid = (name: string) => !!name && name !== '.' && name !== '..' && !/[\x00-\x1f\x7f/]/.test(name);
function tool(kind: Icon, label: string, run: () => void, cls = '') {
    const b = button('', label, run, cls);
    b.append(icon(kind));
    return b;
}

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
    relay?: string;
    home?: string;
    write?: boolean;
    move?: boolean;
    delete?: boolean;
    scope?: string;
};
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
    private history: string[] = [];
    private index = -1;
    private root = '';
    private dir = '.';
    private folders = new Map<string, Entry[]>();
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

    private zh = /^zh/i.test(document.documentElement.lang || navigator.language);
    private t = (en: string, zh: string) => (this.zh ? zh : en);
    private sidebar = element('aside');
    private crumbs = element('div', 'crumbs');
    private title = element('strong', 'title');
    private area = element('div', 'columns-area');
    private sheet = element('div', 'sheet');
    private pane = element('div', 'pane');
    private menu = element('div', 'menu');
    private meta = element('div', 'meta');
    private headings = element('div', 'headings');
    private slider = element('input');
    private modeButtons = element('div', 'modes');
    private mode: Mode = 'columns';
    private sort: keyof Entry | 'kind' = 'name';
    private ascending = true;
    private hidden = false;
    private info = false;
    private rows: Row[] = [];
    private marked = new Set<string>();
    private cursor = '';
    private anchor = '';
    private config?: FileResult;
    private favorites: string[] = [];
    private recent: string[] = [];
    private storage = '';
    private minimized = false;
    private transferring = false;
    private thumbs = new Map<string, string>();
    private queued = new Map<HTMLElement, string>();
    private decoding = false;
    private observer = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(() => this.paint());
    private download = tool('download', this.t('Download selected file', '下载所选文件'), () => this.save());
    private quick = tool('eye', this.t('Toggle Quick Look', '快速查看'), () => this.toggleQuick());
    private back = tool('back', this.t('Back', '后退'), () => this.step(-1));
    private forward = tool('forward', this.t('Forward', '前进'), () => this.step(1));
    private up = tool('up', this.t('Parent folder', '上级目录'), () => this.navigate(parentOf(this.dir)));
    private split = element('div', 'split');
    private browser = element('div', 'browser');
    private quickName = element('strong', 'title');
    constructor(
        private send: (json: string) => void,
        private direct: boolean,
        private restoreFocus: () => void,
        private input?: (s: string) => void,
    ) {
        const d = this.dialog,
            t = this.t;
        d.setAttribute('aria-label', t('File browser', '文件浏览器'));
        const header = element('header'),
            lights = element('div', 'lights'),
            main = element('main'),
            work = element('div', 'work'),
            footer = element('footer');
        const maximize = () => d.classList.toggle('max');
        lights.append(
            button('×', t('Close file browser', '关闭文件浏览器'), () => this.close(), 'red'),
            button(
                '−',
                t('Minimize', '最小化'),
                () => {
                    this.minimized = true;
                    d.close();

                    this.preview.querySelector<HTMLMediaElement>('video,audio')?.pause();
                    this.restoreFocus();
                },
                'yellow',
            ),
            button('+', t('Zoom window', '缩放窗口'), maximize, 'green'),
        );
        this.filter.placeholder = t('Filter files', '搜索文件');
        this.filter.autocomplete = 'off';
        this.filter.type = 'search';
        this.filter.setAttribute('aria-label', this.filter.placeholder);
        this.filter.oninput = () => {
            this.clearSelection();
            this.tree.scrollTop = this.tree.scrollLeft = 0;
            this.renderTree();
        };
        modes.forEach((m, i) =>
            this.modeButtons.append(
                tool(m, [t('Icons', '图标'), t('List', '列表'), t('Columns', '分栏'), t('Gallery', '画廊')][i], () =>
                    this.setMode(m),
                ),
            ),
        );
        const actions = tool(
            'more',
            t('Actions', '操作'),
            () => {
                const b = actions.getBoundingClientRect();
                this.showMenu(b.left, b.bottom);
            },
            'actions',
        );
        header.append(
            lights,
            button('‹', t('Show files', '返回列表'), () => this.clearSelection(), 'mobile-back'),
            tool('sidebar', t('Toggle sidebar', '侧边栏'), () =>
                d.classList.toggle(d.clientWidth <= 970 ? 'reveal' : 'hide-side'),
            ),
            this.back,
            this.forward,
            this.up,
            this.title,
            this.modeButtons,
            tool('refresh', t('Refresh', '刷新'), () => this.navigate(this.dir, false), 'extra'),
            actions,
            this.filter,
        );
        header.ondblclick = (e) => {
            if (!(e.target as HTMLElement).closest('button,input')) maximize();
        };
        header.onpointerdown = (e) => {
            if (
                d.classList.contains('max') ||
                innerWidth <= 740 ||
                e.button ||
                (e.target as HTMLElement).closest('button,input')
            )
                return;
            const b = d.getBoundingClientRect();
            header.setPointerCapture(e.pointerId);
            header.onpointermove = (p) => {
                if (header.hasPointerCapture(p.pointerId)) {
                    d.style.inset =
                        Math.max(0, Math.min(innerHeight - b.height, b.top + p.clientY - e.clientY)) +
                        'px auto auto ' +
                        Math.max(0, Math.min(innerWidth - b.width, b.left + p.clientX - e.clientX)) +
                        'px';
                }
            };
        };
        this.split.onpointerdown = (e) => this.split.setPointerCapture(e.pointerId);
        this.split.onpointermove = (e) => {
            if (this.split.hasPointerCapture(e.pointerId))
                d.style.setProperty('--rail', main.getBoundingClientRect().right - e.clientX + 'px');
        };
        const bar = element('div', 'bar');
        bar.append(
            button('×', t('Close Quick Look', '关闭快速查看'), () => this.toggleQuick(false)),
            this.quickName,
            tool('back', t('Previous file', '上一文件'), () => this.arrow(-1)),
            tool('forward', t('Next file', '下一文件'), () => this.arrow(1)),
            tool('download', t('Save file', '保存文件'), () => this.save()),
        );
        this.pane.append(bar, this.preview, this.tools, this.meta);
        this.tree.setAttribute('aria-label', t('Files', '文件'));
        this.tree.tabIndex = 0;
        this.filter.onkeydown = (e) => {
            if (e.key === 'ArrowDown' || e.key === 'Enter') {
                e.preventDefault();
                e.stopPropagation();
                this.tree.focus();
                this.arrow(1);
            }
        };
        this.tree.onscroll = () => this.paint();
        this.tree.onpointerdown = (e) => this.marquee(e);
        this.tree.oncontextmenu = (e) => {
            e.preventDefault();
            const row = (e.target as HTMLElement).closest<HTMLElement>('[data-path]');
            if (row?.dataset.path && !this.marked.has(row.dataset.path)) this.choose(row.dataset.path);
            if (!row) this.clearSelection();
            this.showMenu(e.clientX, e.clientY);
        };
        this.tree.append(this.sheet);
        this.browser.append(this.headings, this.tree);
        this.area.append(this.browser);
        main.append(this.area, this.split, this.pane);
        this.slider.type = 'range';
        this.slider.min = '48';
        this.slider.max = '144';
        this.slider.value = '84';
        this.slider.setAttribute('aria-label', t('Icon size', '图标大小'));
        this.slider.oninput = () => {
            this.paint();
            this.reveal(this.rows.findIndex((r) => r.path === this.cursor));
        };
        this.caption.setAttribute('role', 'status');
        footer.append(
            this.caption,
            this.slider,
            this.download,
            this.quick,
            tool('info', t('Get Info', '显示简介'), () => this.detail()),
        );
        work.append(header, main, this.crumbs, footer);
        this.menu.hidden = true;
        d.append(element('style', '', css), this.sidebar, work, this.menu);
        d.oncancel = (e) => {
            e.preventDefault();
            if (!this.menu.hidden) this.menu.hidden = true;
            else if (this.isQuick()) this.toggleQuick(false);
            else if (this.selected && this.mobile()) this.clearSelection();
            else this.close();
        };
        d.onkeydown = (e) => this.key(e);
        d.onpointerdown = (e) => {
            if (!this.menu.contains(e.target as Node)) this.menu.hidden = true;
        };
        d.onclick = (e) => {
            if (e.target !== d) return;
            const rect = d.getBoundingClientRect();
            if (e.clientX < rect.left || e.clientX > rect.right || e.clientY < rect.top || e.clientY > rect.bottom)
                this.close();
        };
        d.ondragover = (e) => {
            e.preventDefault();
            if (this.config?.write) d.classList.add('drop');
        };
        d.ondragleave = () => d.classList.remove('drop');
        d.ondrop = (e) => {
            e.preventDefault();
            e.stopPropagation();
            d.classList.remove('drop');
            if (this.config?.write && e.dataTransfer) this.upload(Array.from(e.dataTransfer.files));
        };
    }
    private mobile() {
        return this.dialog.clientWidth <= 720;
    }
    private isQuick() {
        return this.dialog.classList.contains('quick');
    }
    open() {
        if (this.dialog.open) return;
        this.dialog.style.removeProperty('inset');
        document.body.append(this.dialog);
        this.dialog.showModal();
        window.addEventListener('resize', this.recenter);
        this.tree.focus();
        this.observer?.observe(this.tree);
        if (this.minimized) {
            this.minimized = false;
            return;
        }
        this.index = -1;
        this.history = [];
        this.openDirectory('root');
    }
    private recenter = () => this.dialog.style.removeProperty('inset');
    close() {
        if (!this.dialog.open && !this.minimized) return;
        this.minimized = false;
        this.generation++;
        this.clearSelection();
        this.folders.clear();
        this.rows = [];
        this.queued.clear();
        this.thumbs.clear();
        this.sheet.replaceChildren();
        this.observer?.disconnect();
        window.removeEventListener('resize', this.recenter);
        this.menu.hidden = true;
        this.dialog.close();
        this.dialog.remove();
        for (const [id, finish] of this.pending) finish({ id, op: 'file', size: 0, error: 'Disconnected' });
        this.restoreFocus();
    }
    receive(r: FileResult) {
        this.pending.get(r.id)?.(r);
    }
    private request(op: string, path = '.', offset = 0, extra: Record<string, string> = {}): Promise<FileResult> {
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
            this.send(JSON.stringify({ v: 1, id, op, path, offset, ...extra }));
        });
    }
    private absolute(path: string) {
        return this.root.replace(/\/$/, '') + (path === '.' ? '/' : '/' + path);
    }
    private async openDirectory(target: 'root' | 'terminal') {
        const gen = ++this.generation;
        this.clearSelection();
        try {
            const r = await this.request('cwd');
            if (gen !== this.generation) return;
            this.config = r;
            this.root = r.root || '/';
            this.storage = JSON.stringify(['gotty-files', location.pathname, r.host, r.root, r.scope]);
            this.recent = this.readStored('recent');
            this.favorites = this.readStored('stars');
            this.navigate(target === 'root' ? '.' : r.path || '.');
        } catch (e) {
            if (gen === this.generation) this.caption.textContent = String(e);
        }
    }
    private readStored(key: string): string[] {
        try {
            const data = JSON.parse(sessionStorage.getItem(this.storage + key) || '[]');
            if (Array.isArray(data)) return data.filter((x) => typeof x === 'string').slice(0, 32);
        } catch {}
        return [];
    }
    private side() {
        const t = this.t,
            s = this.sidebar;
        s.replaceChildren();
        const add = (kind: Icon, label: string, path: string, run = () => this.navigate(path)) => {
            const b = tool(kind, label, run);
            b.append(element('span', '', label));
            b.title = this.absolute(path);
            b.setAttribute('aria-pressed', String(path === this.dir));
            s.append(b);
        };
        s.append(element('small', '', t('Locations', '位置')));
        add('drive', this.config?.host || '/', '.');
        add('terminal', t('Terminal directory', '终端目录'), this.config?.path || '.', () =>
            this.openDirectory('terminal'),
        );
        const home = this.config?.home;
        if (home) {
            add('home', t('Home', '个人目录'), home);
            add('desktop', t('Desktop', '桌面'), join(home, 'Desktop'));
            add('doc', t('Documents', '文稿'), join(home, 'Documents'));
            add('download', t('Downloads', '下载'), join(home, 'Downloads'));
            add('image', t('Pictures', '图片'), join(home, 'Pictures'));
        }
        for (const [key, paths] of [
            ['stars', this.favorites],
            ['recent', this.recent],
        ] as const) {
            try {
                sessionStorage.setItem(this.storage + key, JSON.stringify(paths));
            } catch {}
            if (!paths.length) continue;
            s.append(
                element('small', '', key === 'stars' ? t('Favorites', '收藏') : t('Recent folders', '最近访问')),
            );
            for (const p of paths) add(key === 'stars' ? 'star' : 'clock', base(p), p);
        }
    }
    private step(n: number) {
        if (this.history[this.index + n]) this.navigate(this.history[(this.index += n)], false);
    }
    private navigate(path: string, push = true) {
        if (push && this.history[this.index] !== path) this.history.splice(++this.index, Infinity, path);
        this.generation++;
        this.dir = path;
        this.dialog.classList.remove('reveal');
        this.tree.focus();
        this.back.disabled = this.index < 1;
        this.forward.disabled = this.index >= this.history.length - 1;
        this.up.disabled = path === '.';
        this.title.textContent = path === '.' ? this.root : base(path);
        this.path.title = this.absolute(path);
        this.path.replaceChildren(button(this.root, this.root, () => this.navigate('.')));
        this.crumbs.replaceChildren(icon('drive'), this.path);
        let p = '.';
        if (path !== '.')
            for (const name of path.split('/')) {
                const dest = join(p, name);
                if (this.absolute(p) !== '/') this.path.append(element('span', '', '/'));
                this.path.append(button(name, this.absolute(dest), () => this.navigate(dest)));
                p = dest;
            }
        this.crumbs.scrollLeft = this.crumbs.scrollWidth;
        this.filter.value = '';
        this.expanded.clear();
        const ancestors = new Set<string>();
        for (let cur = path; cur !== '.'; ) {
            cur = parentOf(cur);
            ancestors.add(cur);
        }
        for (const key of this.folders.keys()) if (!ancestors.has(key)) this.folders.delete(key);
        this.rows = [];
        this.clearSelection();
        this.tree.scrollTop = this.tree.scrollLeft = 0;
        this.side();
        this.setMode(this.mode);
        this.loadFolder(path);
    }
    private async loadFolder(path: string) {
        const gen = this.generation;
        const entries: Entry[] = [];
        let offset = 0;
        try {
            do {
                this.caption.textContent = this.t('Loading…', '正在加载…');
                const r = await this.request('list', path, offset);
                if (gen !== this.generation) return;
                entries.push(...(r.entries || []));
                offset = r.more ? r.offset || 0 : 0;
                if (!offset || entries.length <= 256) this.folders.set(path, entries.slice());
                if (!offset || entries.length <= 256) this.renderTree();
                else this.caption.textContent = entries.length + '…';
            } while (offset);
            if (path === this.dir && path !== '.') {
                this.recent = [path, ...this.recent.filter((x) => x !== path)].slice(0, 7);
                this.side();
            }
        } catch (e) {
            if (gen === this.generation) this.caption.textContent = String(e);
        }
    }
    private setMode(mode: Mode) {
        this.mode = mode;
        this.dialog.dataset.view = mode;
        this.slider.hidden = mode !== 'grid' && mode !== 'gallery';
        Array.from(this.modeButtons.children).forEach((b, i) =>
            b.setAttribute('aria-pressed', String(modes[i] === mode)),
        );
        this.headings.hidden = mode !== 'list';
        this.headings.replaceChildren();
        const names = {
            name: this.t('Name', '名称'),
            modified: this.t('Modified', '修改日期'),
            size: this.t('Size', '大小'),
            kind: this.t('Kind', '种类'),
        };
        for (const key of Object.keys(names) as (keyof typeof names)[]) {
            this.headings.append(
                button(names[key] + (this.sort === key ? (this.ascending ? ' ↑' : ' ↓') : ''), names[key], () => {
                    this.ascending = this.sort !== key || !this.ascending;
                    this.sort = key;
                    this.setMode('list');
                }),
            );
        }
        this.area.querySelectorAll('.ancestor').forEach((el) => el.remove());
        if (mode === 'columns') {
            let p = this.dir;
            for (let i = 0; i < 2 && p !== '.'; i++) {
                const child = p,
                    parent = parentOf(p);
                p = parent;
                const items = this.folders
                    .get(parent)
                    ?.filter((e) => e.dir && (!e.name.startsWith('.') || this.hidden));
                if (!items) break;
                const col = element('div', 'ancestor');
                items.sort((a, b) => collator.compare(a.name, b.name));
                const at = items.findIndex((e) => join(parent, e.name) === child);
                const start = Math.max(0, at - 128);
                for (const e of items.slice(start, start + 256)) {
                    const dest = join(parent, e.name);
                    const b = tool(
                        'folder',
                        e.name,
                        () => this.navigate(dest),
                        'item' + (child === dest ? ' current' : ''),
                    );
                    b.append(element('span', '', e.name));
                    col.append(b);
                }
                this.area.prepend(col);
                col.scrollTop = Math.max(0, (at - start - 3) * 32);
            }
        }
        this.tree.scrollLeft = this.tree.scrollTop = 0;
        this.area.scrollLeft = this.area.scrollWidth;
        this.renderTree();
        this.reveal(this.rows.findIndex((r) => r.path === this.cursor));
        this.describe();
    }

    private kind(e: Entry) {
        return e.dir
            ? this.t('Folder', '文件夹')
            : e.name.includes('.')
              ? base(e.name).split('.').pop()!.toUpperCase()
              : this.t('File', '文件');
    }
    private renderTree() {
        const q = this.filter.value.trim().toLowerCase();
        this.rows = [];
        const visit = (dir: string, depth: number) => {
            const entries = (this.folders.get(dir) || []).filter((e) => this.hidden || !e.name.startsWith('.'));
            entries.sort((a, b) => {
                const compare =
                    this.sort === 'name'
                        ? collator.compare(a.name, b.name)
                        : this.sort === 'kind'
                          ? collator.compare(this.kind(a), this.kind(b))
                          : Number(a[this.sort] || 0) - Number(b[this.sort] || 0);
                return (
                    Number(!!b.dir) - Number(!!a.dir) ||
                    (this.ascending ? compare : -compare) ||
                    collator.compare(a.name, b.name)
                );
            });
            for (const e of entries) {
                const path = join(dir, e.name);
                if (e.name.toLowerCase().includes(q) || this.expanded.has(path))
                    this.rows.push({ ...e, path, depth });
                if (this.expanded.has(path)) visit(path, depth + 1);
            }
        };
        visit(this.dir, 0);
        this.paint();
        this.describe();
    }
    private layout() {
        const iconSize = Number(this.slider.value),
            gallery = this.mode === 'gallery' && !this.mobile(),
            grid = this.mode === 'grid' || this.mode === 'gallery';
        const width = this.tree.clientWidth - 10;
        const cols = gallery
            ? Math.max(1, this.rows.length)
            : grid
              ? Math.max(1, Math.floor(width / (iconSize + 32)))
              : 1;
        const w = gallery ? iconSize + 36 : Math.max(1, width / cols),
            h = grid ? iconSize + 47 : this.mobile() ? 44 : 32;
        return { cols, w, h, grid, gallery, iconSize };
    }
    private paint() {
        if (!this.dialog.open || !this.tree.clientWidth) return;
        const { cols, w, h, grid, gallery, iconSize } = this.layout();
        this.dialog.style.setProperty('--icon', iconSize + 'px');
        const tree = this.tree,
            sheet = this.sheet;
        const start = gallery ? Math.floor(tree.scrollLeft / w) : Math.floor(tree.scrollTop / h) * cols;
        const end = gallery
            ? Math.ceil((tree.scrollLeft + tree.clientWidth) / w)
            : Math.ceil((tree.scrollTop + tree.clientHeight) / h) * cols;
        sheet.style.width = gallery ? w * cols + 'px' : '100%';
        sheet.style.height = h * Math.ceil(this.rows.length / cols) + 'px';
        this.queued.clear();
        const nodes = document.createDocumentFragment();
        if (!this.rows.length && this.folders.has(this.dir))
            nodes.append(
                element(
                    'p',
                    '',
                    this.filter.value ? this.t('No matches', '没有匹配项') : this.t('Empty folder', '空文件夹'),
                ),
            );
        for (let i = start; i < Math.min(end, this.rows.length); i++) {
            const e = this.rows[i],
                path = e.path;
            const row = button('', e.name, () => {}, 'item' + (this.marked.has(path) ? ' current' : ''));
            row.dataset.path = path;
            row.style.cssText =
                'left:' +
                (i % cols) * w +
                'px;top:' +
                Math.floor(i / cols) * h +
                'px;width:' +
                w +
                'px;height:' +
                h +
                'px';
            const kind = fileKind(e.name, e.dir),
                sym = icon(kind);
            if (grid) {
                const thumb = element('div', 'thumb');
                thumb.append(sym);
                row.append(thumb);
                if (kind === 'image' && /\.(jpe?g|gif|png)$/i.test(path)) {
                    const key = JSON.stringify([path, e.size, e.modified]);
                    thumb.dataset.key = key;
                    const data = this.thumbs.get(key);
                    if (data) this.showThumb(thumb, data);
                    else if (data === undefined) this.queued.set(thumb, path);
                }
            } else {
                row.style.paddingLeft = 7 + e.depth * 16 + 'px';
                row.append(sym);
            }
            row.append(element('span', '', e.name));
            if (this.mode === 'list')
                row.append(
                    element('small', '', e.modified ? new Date(e.modified).toLocaleDateString() : '—'),
                    element('small', '', e.dir ? '—' : bytes(e.size)),
                    element('small', '', this.kind(e)),
                );
            if (e.dir) {
                const open = this.expanded.has(path);
                row.setAttribute('aria-expanded', String(open));
                if (!grid) {
                    const enter = element('i', '', open ? '⌄' : '›');
                    enter.setAttribute('aria-label', this.t('Open folder ', '打开文件夹 ') + e.name);
                    enter.onclick = (ev) => {
                        ev.stopPropagation();
                        this.navigate(path);
                    };
                    row.append(enter);
                }
            } else row.dataset.file = '';
            row.onclick = (ev) => {
                if (ev.shiftKey || ev.metaKey || ev.ctrlKey) return this.multi(path, ev.shiftKey);
                if (e.dir && (this.mode === 'columns' || this.mobile())) return this.navigate(path);
                this.choose(path);
                if (e.dir && !grid && ev.detail < 2) {
                    if (this.expanded.has(path)) this.expanded.delete(path);
                    else {
                        this.expanded.add(path);
                        if (!this.folders.has(path)) this.loadFolder(path);
                    }
                    row.setAttribute('aria-expanded', String(this.expanded.has(path)));
                    const a = row.querySelector('i');
                    if (a) a.textContent = this.expanded.has(path) ? '⌄' : '›';
                    if (
                        ev.detail === 1 &&
                        this.cursor === path &&
                        this.lastDir === path &&
                        Date.now() - this.lastClick < 400
                    )
                        return this.navigate(path);
                    this.lastClick = Date.now();
                    this.lastDir = path;
                    this.renderTree();
                }
            };
            row.ondblclick = () => (e.dir ? this.navigate(path) : this.toggleQuick(true));
            nodes.append(row);
        }
        if (sheet.contains(document.activeElement)) tree.focus({ preventScroll: true });
        sheet.replaceChildren(nodes);
        this.pumpThumbs();
    }
    private lastClick = 0;
    private lastDir = '';
    private showThumb(el: HTMLElement, data: string) {
        el.style.backgroundImage = 'url(data:image/jpeg;base64,' + data + ')';
        el.classList.add('loaded');
    }
    private async pumpThumbs() {
        if (this.decoding) return;
        this.decoding = true;
        while (this.queued.size) {
            const [el, path] = this.queued.entries().next().value!;
            this.queued.delete(el);
            const key = el.dataset.key!;
            try {
                const r = await this.request('thumbnail', path);
                if (!this.dialog.isConnected) break;
                if (r.data) {
                    this.thumbs.set(key, r.data);
                    this.showThumb(el, r.data);
                }
            } catch {
                if (el.isConnected) this.thumbs.set(key, '');
            }
            while (this.thumbs.size > 64) this.thumbs.delete(this.thumbs.keys().next().value!);
        }
        this.decoding = false;
    }
    private highlightRows() {
        this.sheet
            .querySelectorAll<HTMLElement>('.item')
            .forEach((b) => b.classList.toggle('current', this.marked.has(b.dataset.path!)));
        this.describe();
    }
    private choose(path: string) {
        const e = this.rows.find((r) => r.path === path);
        if (!e) return;
        if (e.dir) {
            this.clearSelection();
            this.cursor = this.anchor = path;
            this.marked.add(path);
            this.preview.replaceChildren(icon('folder'), element('p', '', e.name));
            this.highlightRows();
        } else this.select(path);
    }
    private multi(path: string, range: boolean) {
        const marked = new Set(this.marked),
            anchor = this.anchor || path;
        if (range) {
            const a = this.rows.findIndex((r) => r.path === anchor),
                b = this.rows.findIndex((r) => r.path === path);
            marked.clear();
            for (const r of this.rows.slice(Math.max(0, Math.min(a, b)), Math.max(a, b) + 1)) marked.add(r.path);
        } else if (marked.has(path)) marked.delete(path);
        else marked.add(path);
        this.clearSelection();
        this.anchor = anchor;
        this.cursor = path;
        this.marked = marked;
        this.highlightRows();
    }
    private marquee(e: PointerEvent) {
        if (e.button || e.pointerType === 'touch') return;
        const item = (e.target as HTMLElement).closest('button');
        if (item) return;
        const box = element('div', 'marquee');
        this.clearSelection();
        this.sheet.append(box);
        const rect = this.sheet.getBoundingClientRect();
        this.tree.setPointerCapture(e.pointerId);
        this.tree.onpointermove = (p) => {
            const x = Math.min(p.clientX, e.clientX),
                y = Math.min(p.clientY, e.clientY),
                w = Math.abs(p.clientX - e.clientX),
                h = Math.abs(p.clientY - e.clientY);
            box.style.cssText =
                'left:' + (x - rect.left) + 'px;top:' + (y - rect.top) + 'px;width:' + w + 'px;height:' + h + 'px';
            this.marked.clear();
            this.sheet.querySelectorAll<HTMLElement>('.item').forEach((b) => {
                const r = b.getBoundingClientRect();
                if (r.right > x && r.left < x + w && r.bottom > y && r.top < y + h) this.marked.add(b.dataset.path!);
            });
            this.highlightRows();
        };
        this.tree.onlostpointercapture = () => {
            box.remove();
            this.tree.onpointermove = null;
        };
    }
    private reveal(j: number) {
        if (j < 0) return;
        const { cols, w, h, gallery } = this.layout();
        const tree = this.tree;
        const x = (j % cols) * w,
            y = Math.floor(j / cols) * h;
        if (gallery) tree.scrollLeft = Math.max(x + w - tree.clientWidth + 10, Math.min(tree.scrollLeft, x));
        else tree.scrollTop = Math.max(y + h - tree.clientHeight + 10, Math.min(tree.scrollTop, y));
        this.paint();
    }
    private arrow(delta: number, extend = false) {
        const i = this.rows.findIndex((r) => r.path === this.cursor);
        let j = i < 0 ? 0 : i + delta;
        while (this.isQuick() && this.rows[j]?.dir) j += Math.sign(delta);
        const next = this.rows[j];
        if (!next) return;
        this.reveal(j);
        if (extend) this.multi(next.path, true);
        else this.choose(next.path);
    }
    private key(e: KeyboardEvent) {
        e.stopPropagation();
        if (e.key === 'Escape' && !this.menu.hidden) {
            e.preventDefault();
            this.menu.hidden = true;
            this.tree.focus();
            return;
        }
        if (e.target instanceof HTMLInputElement || e.target instanceof HTMLSelectElement || e.altKey) return;
        const k = e.key.toLowerCase(),
            mod = e.metaKey || e.ctrlKey;
        const run = () => {
            if (mod) {
                if (/^[1234]$/.test(k)) this.setMode(modes[+k - 1]);
                else if (k === '[' || k === ']') this.step(k === '[' ? -1 : 1);
                else if (k === 'arrowup') this.up.click();
                else if (k === 'arrowdown') this.openChosen();
                else if (e.shiftKey && k === 'g') this.go();
                else if (e.shiftKey && e.code === 'Period') this.toggleHidden();
                else if (k === 'i') this.detail();
                else if (k === 'f') {
                    this.filter.focus();
                    this.filter.select();
                } else if (k === 'a') {
                    this.clearSelection();
                    this.marked = new Set(this.rows.map((r) => r.path));
                    this.highlightRows();
                } else if (['+', '=', '-'].includes(k)) {
                    if (this.preview.querySelector('.canvas')) this.zoom?.(k === '-' ? 0.8 : 1.25);
                    else {
                        this.slider.value = String(Number(this.slider.value) + (k === '-' ? -12 : 12));
                        this.paint();
                    }
                } else return false;
            } else if (k === ' ' && this.selected) this.toggleQuick();
            else if (e.target instanceof HTMLMediaElement) return false;
            else if (k === 'enter' && this.cursor) this.openChosen();
            else if (k.startsWith('arrow')) {
                const n = this.mode === 'grid' && !this.isQuick() ? this.layout().cols : 1;
                this.arrow(k === 'arrowleft' ? -1 : k === 'arrowright' ? 1 : k === 'arrowup' ? -n : n, e.shiftKey);
            } else return false;
            return true;
        };
        if (run()) e.preventDefault();
    }
    private openChosen() {
        if (this.selected) this.toggleQuick(true);
        else if (this.rows.some((r) => r.path === this.cursor && r.dir)) this.navigate(this.cursor);
    }
    private toggleQuick(force = !this.isQuick()) {
        if (!this.selected) return;
        this.dialog.classList.toggle('quick', force);
        this.quickName.textContent = base(this.selected);
        for (const el of [
            this.sidebar,
            this.area,
            this.split,
            this.crumbs,
            this.dialog.querySelector('header')!,
            this.dialog.querySelector('footer')!,
        ])
            el.inert = force;
        if (force) {
            this.pane.tabIndex = -1;
            this.pane.focus();
        } else this.tree.focus();
    }
    private toggleHidden() {
        this.hidden = !this.hidden;
        this.clearSelection();
        this.expanded.clear();
        this.setMode(this.mode);
    }
    private detail() {
        this.info = !this.info;
        this.describe();
    }
    private go() {
        const dest = prompt(this.t('Go to folder', '前往文件夹'), this.absolute(this.dir));
        if (!dest) return;
        const root = this.root.replace(/\/$/, '');
        if (dest.startsWith('/') && dest !== root && !dest.startsWith(root + '/')) {
            this.caption.textContent = this.t('Outside browser root', '超出根目录');
            return;
        }
        const path = (dest.startsWith('/') ? dest.slice(root.length) : dest).replace(/^\/+|\/+$/g, '');
        if (!path || path.split('/').every(valid)) this.navigate(path || '.');
    }

    private async copy(text: string) {
        try {
            await navigator.clipboard.writeText(text);
        } catch {
            const a = element('textarea');
            a.value = text;
            this.dialog.append(a);
            a.select();
            if (!document.execCommand('copy')) prompt(this.t('Copy', '复制'), text);
            a.remove();
        }
    }
    private showMenu(x: number, y: number) {
        const m = this.menu,
            t = this.t,
            paths = [...this.marked],
            single = paths.length === 1 ? paths[0] : '';
        const folder = single && this.rows.some((r) => r.path === single && r.dir) ? single : this.dir;
        const add = (label: string, run: () => void) =>
            m.append(
                button(label, label, () => {
                    m.hidden = true;
                    run();
                }),
            );
        m.replaceChildren();
        if (single)
            add(t('Open', '打开'), () => {
                if (folder === single) this.navigate(folder);
                else {
                    this.choose(single);
                    this.toggleQuick(true);
                }
            });
        add(t('Go to folder…', '前往文件夹…'), () => this.go());
        add(t('Refresh', '刷新'), () => this.navigate(this.dir, false));
        add(this.hidden ? t('Hide hidden files', '隐藏点文件') : t('Show hidden files', '显示隐藏文件'), () =>
            this.toggleHidden(),
        );
        const starred = this.favorites.includes(folder);
        add(starred ? t('Remove from favorites', '取消收藏') : t('Add to favorites', '添加到收藏'), () => {
            this.favorites = starred
                ? this.favorites.filter((p) => p !== folder)
                : [folder, ...this.favorites].slice(0, 32);
            this.side();
        });
        add(t('Copy path', '复制路径'), () =>
            this.copy((paths.length ? paths : [folder]).map((p) => this.absolute(p)).join('\n')),
        );
        if (this.input && !/[\x00-\x1f\x7f]/.test(this.absolute(folder)))
            add(t('Insert cd in terminal', '在终端填入 cd'), () => {
                const cmd = "cd -- '" + this.absolute(folder).replaceAll("'", "'\\''") + "'";
                this.close();
                this.input?.(cmd);
            });
        if (this.config?.write) {
            add(t('New folder…', '新建文件夹…'), () => {
                const name = prompt(t('New folder name', '新文件夹名称'));
                if (name && valid(name)) this.change('mkdir', [join(this.dir, name)]);
            });
            add(t('Upload files…', '上传文件…'), () => {
                const input = element('input');
                input.type = 'file';
                input.multiple = true;
                input.onchange = () => this.upload(Array.from(input.files || []));
                input.click();
            });
            if (single && this.config.move)
                add(t('Rename…', '重命名…'), () => {
                    const name = prompt(t('New name', '新名称'), base(single));
                    if (name && valid(name) && name !== base(single))
                        this.change('move', paths, join(parentOf(single), name));
                });
            if (paths.length && this.config.move)
                add(t('Move to…', '移至…'), () => {
                    const dir = prompt(
                        t('Destination folder relative to browser root', '目标文件夹（相对浏览根目录）'),
                        this.dir,
                    );
                    if (dir && (dir === '.' || dir.split('/').every(valid)))
                        this.change('move', paths, undefined, dir);
                });
            if (paths.length && this.config.delete)
                add(t('Delete…', '删除…'), () => {
                    if (
                        confirm(
                            t('Permanently delete these items?', '永久删除以下项目？') +
                                '\n' +
                                paths.slice(0, 10).join('\n') +
                                '\n(' +
                                paths.length +
                                ')',
                        )
                    )
                        this.change('remove', paths);
                });
        }
        m.hidden = false;
        const b = this.dialog.getBoundingClientRect();
        m.style.left = Math.max(2, Math.min(x - b.left, b.width - m.offsetWidth - 4)) + 'px';
        m.style.top = Math.max(2, Math.min(y - b.top, b.height - m.offsetHeight - 4)) + 'px';
    }
    private async change(op: string, paths: string[], dest?: string, dir?: string) {
        const gen = this.generation;
        try {
            for (const path of paths) {
                if (gen !== this.generation) return;
                await this.request(op, path, 0, op === 'move' ? { dest: dest || join(dir!, base(path)) } : {});
            }
            if (gen === this.generation) this.navigate(this.dir, false);
        } catch (e) {
            if (gen === this.generation) this.caption.textContent = String(e);
        }
    }
    private async upload(files: File[]) {
        if (this.transferring || !files.length) return;
        const gen = this.generation,
            dir = this.dir;
        this.transferring = true;
        let token = '';
        try {
            for (const f of files) {
                if (!valid(f.name) || f.size > 512 * 1024 * 1024)
                    throw Error(this.t('Invalid name or over 512 MiB', '文件名无效或超过 512 MiB'));
                if (gen !== this.generation) return;
                token = (await this.request('begin', join(dir, f.name))).ticket!;
                for (let n = 0; n < f.size; n += 5120) {
                    const data = btoa(
                        String.fromCharCode(...new Uint8Array(await f.slice(n, n + 5120).arrayBuffer())),
                    );
                    if (gen !== this.generation) return;
                    await this.request('append', '.', n, { token, data });
                    this.caption.textContent =
                        f.name + ' · ' + Math.round((Math.min(n + 5120, f.size) * 100) / f.size) + '%';
                }
                if (gen !== this.generation) return;
                await this.request('finish', '.', f.size, { token });
                token = '';
            }
            if (gen === this.generation) this.navigate(dir, false);
        } catch (e) {
            if (gen === this.generation) this.caption.textContent = String(e);
        } finally {
            if (token) this.send(JSON.stringify({ op: 'abort', v: 1, token, id: 'abort-' + this.session }));
            this.transferring = false;
        }
    }
    private imageObserver?: ResizeObserver;
    private zoom?: (n: number) => void;
    private describe() {
        const n = this.marked.size,
            t = this.t;
        this.caption.textContent = this.caption.title = this.stat
            ? base(this.selected) +
              ' · ' +
              bytes(this.stat.size) +
              ' · ' +
              new Date(this.stat.modified!).toLocaleString()
            : n
              ? n + t(' selected', ' 项已选')
              : this.rows.length + t(' items', ' 项');
        this.meta.textContent =
            this.info || this.mode === 'gallery'
                ? this.absolute(this.cursor || this.dir) +
                  (this.stat
                      ? '\n' +
                        this.stat.mime +
                        ' · ' +
                        bytes(this.stat.size) +
                        ' · ' +
                        new Date(this.stat.modified!).toLocaleString()
                      : '')
                : '';
    }

    private clearSelection() {
        this.selection++;
        if (this.stat?.ticket)
            this.send(JSON.stringify({ op: 'release', id: this.stat.id, token: this.stat.ticket, v: 1 }));
        this.stat = undefined;
        this.directUrl = this.downloadUrl = '';
        if (this.isQuick()) this.toggleQuick(false);
        this.selected = this.cursor = this.anchor = '';
        this.marked.clear();
        this.meta.textContent = '';
        this.imageObserver?.disconnect();
        this.zoom = undefined;
        this.dialog.classList.remove('selected', 'quick');

        this.quick.disabled = this.download.disabled = true;
        this.tree.querySelectorAll('.current').forEach((b) => b.classList.remove('current'));
        this.preview.querySelectorAll<HTMLMediaElement>('video,audio').forEach((m) => {
            m.removeAttribute('src');
            m.load();
        });
        this.preview.replaceChildren(
            icon('eye'),
            element('p', '', this.t('Select a file to preview', '选择文件以预览')),
        );
        this.tools.replaceChildren();
        this.describe();
        for (const url of this.urls) URL.revokeObjectURL(url);
        this.urls = [];
    }

    private async select(path: string) {
        if (path === this.selected && !this.selectionFailed) return;
        this.selectionFailed = false;
        const quick = this.dialog.classList.contains('quick');
        this.clearSelection();
        this.selected = this.cursor = this.anchor = path;
        this.marked.add(path);
        this.highlightRows();
        this.dialog.classList.add('selected');
        if (quick) this.toggleQuick(true);

        this.preview.textContent = this.t('Loading…', '正在加载…');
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
            if (!this.direct && stat.relay && /^[a-f0-9]{64}$/.test(stat.relay))
                this.directUrl = new URL('/api/v1/file?key=' + stat.relay, location.origin).href;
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
                        this.preview.textContent = this.t(
                            'Cannot play this format. Download to open locally.',
                            '此格式无法播放，请下载到本地打开。',
                        );
                };
                player.src = this.directUrl || (await this.blob(selection, mime));
                if (selection !== this.selection) return;
                this.preview.replaceChildren(player);
                const speed = element('select');
                speed.setAttribute('aria-label', this.t('Playback speed', '播放速度'));
                for (const rate of [0.5, 0.75, 1, 1.25, 1.5, 2])
                    speed.add(new Option(rate + '×', String(rate), rate === 1, rate === 1));
                speed.onchange = () => (player.playbackRate = Number(speed.value));
                this.tools.append(speed);
                if (player instanceof HTMLVideoElement) {
                    if (document.fullscreenEnabled)
                        this.tools.append(
                            button('⛶', this.t('Fullscreen', '全屏'), () =>
                                player.requestFullscreen().catch(() => {}),
                            ),
                        );
                    if (document.pictureInPictureEnabled)
                        this.tools.append(
                            button('PiP', this.t('Picture in picture', '画中画'), () =>
                                player.requestPictureInPicture().catch(() => {}),
                            ),
                        );
                } else {
                    const note = icon('audio');
                    player.before(note, element('p', '', base(path)));
                    if (/\.mp3$/i.test(path))
                        this.request('read', path)
                            .then((r) => {
                                if (selection !== this.selection) return;
                                const art = artwork(decode(r.data));
                                if (!art) return;
                                const cover = element('img', 'cover');
                                cover.src = URL.createObjectURL(art);
                                this.urls.push(cover.src);
                                note.replaceWith(cover);
                            })
                            .catch(() => {});
                }
                if (!this.minimized)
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
            } else this.preview.textContent = this.t('No preview available · ', '无法预览 · ') + mime;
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
        let angle = 0;
        const percent = element('span');
        const zoom = (this.zoom = attachImageZoom(
            wrap,
            img,
            (n) =>
                (percent.textContent =
                    Math.round(n * 100 * (img.naturalWidth ? img.clientWidth / img.naturalWidth : 1)) + '%'),
        ));
        this.imageObserver?.disconnect();
        if (typeof ResizeObserver !== 'undefined') {
            this.imageObserver = new ResizeObserver(() => zoom(1));
            this.imageObserver.observe(img);
        }
        zoom(0);
        img.onerror = () => {
            if (wrap.isConnected) this.preview.textContent = this.t('Cannot decode image', '无法解码图片');
        };
        img.onload = () => {
            if (wrap.isConnected) zoom(0);
            if (wrap.isConnected && !thumbnail)
                this.caption.textContent += ' · ' + img.naturalWidth + ' × ' + img.naturalHeight;
        };
        img.src = url;
        wrap.append(img);
        this.preview.replaceChildren(wrap);
        const fit = () => {
            img.style.maxWidth = angle % 180 ? '100cqh' : '100%';
            img.style.maxHeight = angle % 180 ? '100cqw' : '100%';
            zoom(0);
        };
        this.tools.replaceChildren(
            button('−', this.t('Zoom out', '缩小'), () => zoom(0.8)),
            percent,
            button(this.t('Fit', '适应'), this.t('Fit image', '适应窗口'), fit),
            button('↻', this.t('Rotate', '旋转'), () => {
                img.style.rotate = (angle += 90) + 'deg';
                fit();
            }),
            button('1:1', this.t('Actual size', '原始尺寸'), () => {
                img.style.maxWidth = img.style.maxHeight = 'none';
                zoom(0);
            }),
            button('+', this.t('Zoom in', '放大'), () => zoom(1.25)),
        );
        if (thumbnail)
            this.tools.append(
                button(this.t('Load original', '加载原图'), this.t('Load original', '加载原图'), () =>
                    this.original(this.selection),
                ),
            );
    }

    private async textPreview(selection: number) {
        const doc = element('div', 'doc');
        const source = element('ol', 'source');
        const decoder = new TextDecoder();
        let offset = 0,
            text = '';
        const markdown = /\.(md|markdown)$/i.test(this.selected);
        let raw = !markdown;
        const lang = base(this.selected).split('.').pop()!.toLowerCase();
        const more = button(this.t('Read more', '继续读取'), this.t('Read more', '继续读取'), () => read());
        const query = element('input');
        query.placeholder = this.t('Find in file', '文件内查找');
        let match = -1;
        const find = () => {
            const items = Array.from(doc.querySelectorAll('li,h1,h2,h3,p,pre'));
            for (const el of items) el.classList.remove('match');
            const matches = items.filter(
                (el) => query.value && el.textContent?.toLowerCase().includes(query.value.toLowerCase()),
            );
            if (matches.length) {
                const el = matches[++match % matches.length];
                el.classList.add('match');
                el.scrollIntoView({ block: 'center' });
            }
        };
        query.oninput = () => {
            match = -1;
            find();
        };
        query.onkeydown = (e) => {
            if (e.key === 'Enter') find();
        };
        const render = (remaining: boolean) => {
            const scroll = doc.scrollTop;
            const lines = text.split('\n', 20001);
            if (lines.length > 20000) {
                doc.replaceChildren(element('pre', '', text));
            } else if (!raw) {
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
                for (const line of lines) {
                    const li = element('li', '', line || ' ');
                    const html = text.length <= 262144 && line ? highlight(line, lang) : undefined;
                    if (html) li.innerHTML = html;
                    source.append(li);
                }
                doc.replaceChildren(source);
            }
            this.preview.replaceChildren(doc);
            doc.scrollTop = scroll;
            this.tools.replaceChildren(
                query,
                button(this.t('Copy', '复制'), this.t('Copy text', '复制文本'), () => this.copy(text)),
            );
            if (markdown)
                this.tools.append(
                    button(
                        raw ? 'Markdown' : this.t('Source', '源码'),
                        this.t('Switch Markdown view', '切换源码'),
                        () => {
                            raw = !raw;
                            render(remaining);
                        },
                    ),
                );
            if (remaining)
                this.tools.append(offset < 2 * 1024 * 1024 ? more : element('span', '', 'Preview limited to 2 MiB'));
        };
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
                render(remaining);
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
        if (!this.stat || this.download.disabled) return;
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
