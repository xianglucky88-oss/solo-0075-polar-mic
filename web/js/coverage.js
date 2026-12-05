const ns = 'http://www.w3.org/2000/svg';

function svg(tag, attrs, text) {
    const shape = document.createElementNS(ns, tag);
    for (const [key, value] of Object.entries(attrs)) shape.setAttribute(key, value);
    if (text) shape.textContent = text;
    return shape;
}

function place(angle, radius) {
    const theta = angle * Math.PI / 180;
    return [220 + radius * Math.sin(theta), 220 - radius * Math.cos(theta)];
}

// Both sections are plotted against the shared positive axis.  A line is drawn
// only between captures of the same mount: nothing is drawn across the gap
// between the horizontal and vertical sections, where no direction was
// actually measured.
export function drawCoverage(root, band, mounts) {
    root.replaceChildren();
    for (const radius of [43.75, 87.5, 131.25, 175]) {
        root.append(svg('circle', {cx: 220, cy: 220, r: radius, class: 'grid'}));
    }
    for (let angle = -180; angle < 180; angle += 45) {
        const [x, y] = place(angle, 175);
        const [tx, ty] = place(angle, 198);
        root.append(svg('line', {x1: 220, y1: 220, x2: x, y2: y, class: 'grid'}));
        root.append(svg('text', {x: tx, y: ty, 'text-anchor': 'middle', 'dominant-baseline': 'middle'}, `${angle}°`));
    }
    const radius = value => 175 * (Math.max(-40, Math.min(0, value)) + 40) / 40;
    const groups = new Map();
    for (const point of band.coverage) {
        if (!groups.has(point.mount)) groups.set(point.mount, []);
        groups.get(point.mount).push(point);
    }
    for (const [mount, points] of groups) {
        const sorted = [...points].sort((a, b) => a.angle_deg - b.angle_deg);
        const color = mounts.find(m => m.id === mount)?.plane === 'vertical'
            ? 'var(--accent-alt)' : 'var(--accent)';
        for (let i = 0; i < sorted.length; i++) {
            const current = sorted[i];
            const [cx, cy] = place(current.angle_deg, radius(current.relative_db));
            root.append(svg('circle', {cx, cy, r: 4, fill: color, class: 'value'}));
            const next = sorted[(i + 1) % sorted.length];
            if (next && next !== current) {
                const gap = ((next.angle_deg - current.angle_deg) % 360 + 360) % 360;
                const wrap = gap > 180 ? 360 - gap : gap;
                if (wrap <= band.max_gap) {
                    const [x2, y2] = place(next.angle_deg, radius(next.relative_db));
                    root.append(svg('line', {x1: cx, y1: cy, x2, y2, class: 'curve', stroke: color}));
                }
            }
        }
    }
    for (const ray of [band.front, band.back]) {
        if (ray?.horizontal?.covered) {
            const [x, y] = place(ray.angle === 180 ? 180 : 0, radius(ray.horizontal.level_db - (band.axis_db ?? 0)));
            root.append(svg('circle', {cx: x, cy: y, r: 6, fill: 'none', stroke: 'var(--accent)', 'stroke-width': 2}));
        }
        if (ray?.vertical?.covered) {
            const [x, y] = place(ray.angle === 180 ? 180 : 0, radius(ray.vertical.level_db - (band.axis_db ?? 0)));
            root.append(svg('circle', {cx: x, cy: y, r: 10, fill: 'none', stroke: 'var(--accent-alt)', 'stroke-dasharray': '2 2'}));
        }
    }
}
