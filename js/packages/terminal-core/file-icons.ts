const shapes = {
    grid: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
    list: 'M3 5h1m4 0h13M3 12h1m4 0h13M3 19h1m4 0h13',
    columns: 'M2 4h20v16H2zM9 4v16M15 4v16',
    gallery: 'M2 4h20v12H2zM3 20h3m4 0h4m4 0h3',
    star: 'M12 2l3 6 7 1-5 5 1 7-6-3-6 3 1-7-5-5 7-1z',
    clock: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M12 6v6l4 2',
    home: 'M2 11l10-9 10 9M5 9v12h5v-7h4v7h5V9',
    drive: 'M2 15l3-11h14l3 11v5H2zM2 15h20m-4 2.5h1',
    terminal: 'M2 4h20v16H2zM6 9l3 3-3 3m6 0h5',
    desktop: 'M2 4h20v13H2zM12 17v4m-5 0h10',
    image: 'M3 4h18v16H3zM3 16l5-5 6 6 3-4 4 4M15 8h1v1h-1z',
    audio: 'M9 17V6l11-3v12M9 17a3 3 0 1 1-6 0 3 3 0 1 1 6 0M20 15a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
    video: 'M2 4h20v16H2zM10 8l6 4-6 4z',
    doc: 'M5 2h9l5 5v15H5zM14 2v6h5M8 12h8m-8 4h6',
    folder: 'M2 19V5h8l2 3h10v11zM2 10h20',
    download: 'M12 2v14m-6-6 6 6 6-6M3 16v5h18v-5',
    eye: 'M1 12Q12 -4 23 12 12 28 1 12M16 12a4 4 0 1 1-8 0 4 4 0 1 1 8 0',
    info: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M12 11v6m0-10v.5',
    more: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M7 12h.6m4 0h.6m4 0h.6',
    back: 'M15 4l-8 8 8 8',
    forward: 'M9 4l8 8-8 8',
    up: 'M4 11l8-8 8 8M12 3v18',
    sidebar: 'M2 4h20v16H2zM9 4v16M5 8h1m-1 4h1',
    refresh: 'M20 9a9 9 0 1 0 0 7M20 3v6h-6',
};
export type Icon = keyof typeof shapes;
export function icon(kind: Icon) {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('aria-hidden', 'true');
    const path = document.createElementNS(svg.namespaceURI, 'path');
    path.setAttribute('d', shapes[kind]);
    svg.append(path);
    svg.setAttribute('class', 'sym ' + kind);
    return svg;
}
export function fileKind(name: string, dir?: boolean): Icon {
    return dir
        ? 'folder'
        : /\.(png|jpe?g|gif|webp|avif)$/i.test(name)
          ? 'image'
          : /\.(mov|mp4|webm|mkv)$/i.test(name)
            ? 'video'
            : /\.(wav|mp3|m4a|ogg|flac|aac|opus)$/i.test(name)
              ? 'audio'
              : 'doc';
}
