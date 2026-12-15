/** Shared image controls for both the OSC viewer and the file browser. */
export function attachImageZoom(wrap: HTMLElement, img: HTMLImageElement, changed?: (scale: number) => void) {
    img.draggable = false;
    wrap.style.touchAction = 'none';
    let scale = 1,
        tx = 0,
        ty = 0;
    const pointers = new Map<number, PointerEvent>();
    const apply = () => {
        img.style.transform = `translate(${tx}px,${ty}px) scale(${scale})`;
        changed?.(scale);
    };
    const zoom = (factor: number) => {
        if (!factor) {
            scale = 1;
            tx = ty = 0;
        } else scale = Math.min(20, Math.max(0.1, scale * factor));
        apply();
    };
    wrap.addEventListener(
        'wheel',
        (e) => {
            e.preventDefault();
            zoom(e.deltaY < 0 ? 1.15 : 1 / 1.15);
        },
        { passive: false },
    );
    wrap.addEventListener('pointerdown', (e) => {
        pointers.set(e.pointerId, e);
        wrap.setPointerCapture(e.pointerId);
    });
    wrap.addEventListener('pointermove', (e) => {
        const previous = pointers.get(e.pointerId);
        if (!previous) return;
        pointers.set(e.pointerId, e);
        const other = [...pointers.values()].find((p) => p.pointerId !== e.pointerId);
        if (other) {
            const distance = (p: PointerEvent) => Math.hypot(other.clientX - p.clientX, other.clientY - p.clientY);
            const before = distance(previous);
            if (before) zoom(distance(e) / before);
        } else {
            tx += e.clientX - previous.clientX;
            ty += e.clientY - previous.clientY;
            apply();
        }
    });
    wrap.addEventListener('lostpointercapture', (e) => pointers.delete(e.pointerId));
    wrap.addEventListener('dblclick', () => zoom(0));
    return zoom;
}
