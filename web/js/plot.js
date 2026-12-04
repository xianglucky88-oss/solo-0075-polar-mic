import { statusLabel, directionLabel } from './labels.js';

const ns = 'http://www.w3.org/2000/svg';
function svg(tag, attrs, text) {
    const shape = document.createElementNS(ns, tag);
    for (const [key,value] of Object.entries(attrs || {})) shape.setAttribute(key, value);
    if (text) shape.textContent = text;
    return shape;
}
function xy(angle, radius) {
    const theta = angle*Math.PI/180;
    return [220+radius*Math.sin(theta),220-radius*Math.cos(theta)];
}
function location(row) { return xy(row.angle,175*(Math.max(-40,Math.min(0,row.relative_db))+40)/40); }

export const SHEET_COLORS = ['#7dd3fc', '#f0abfc', '#fcd34d', '#86efac', '#fca5a5', '#c4b5fd', '#fdba74', '#5eead4'];

export function sheetColorFor(acceptance, bandIndex, sheetId) {
    if (!acceptance) return SHEET_COLORS[0];
    const matching = acceptance.sheets.filter(s => s.band_index === bandIndex && s.state === 'used');
    const pos = matching.findIndex(s => s.id === sheetId);
    return SHEET_COLORS[Math.max(0, pos) % SHEET_COLORS.length];
}

function arcPath(a, b, radius) {
    const [x1,y1] = xy(a, radius);
    const [x2,y2] = xy(b, radius);
    const large = (b-a) > 180 ? 1 : 0;
    // In this coordinate angle grows clockwise on screen, matching sweep-flag 1.
    return `M ${x1.toFixed(2)} ${y1.toFixed(2)} A ${radius} ${radius} 0 ${large} 1 ${x2.toFixed(2)} ${y2.toFixed(2)}`;
}

function diamond(angle, radius, size, stroke, cls, title) {
    const [cx,cy] = xy(angle, radius);
    const node = svg('polygon', {
        points: `${cx},${cy-size} ${cx+size},${cy} ${cx},${cy+size} ${cx-size},${cy}`,
        class: cls, fill: '#222034', stroke, 'stroke-width': 2,
    });
    if (title) node.append(svg('title', null, title));
    return node;
}

export function drawPlot(root, band, maxGap, acceptance, bandIndex = 0) {
    root.replaceChildren();
    for (const radius of [43.75,87.5,131.25,175]) root.append(svg('circle',{cx:220,cy:220,r:radius,class:'grid'}));
    for (let angle=0;angle<360;angle+=45) {
        const [x,y]=xy(angle,175);
        const [tx,ty]=xy(angle,198);
        root.append(svg('line',{x1:220,y1:220,x2:x,y2:y,class:'grid'}), svg('text',{x:tx,y:ty,'text-anchor':'middle','dominant-baseline':'middle'},`${angle}°`));
    }

    // Active sweep arcs sit just outside the 0 dB ring; cross-zero sheets are
    // already split into [0,360] pieces by the backend.
    if (acceptance) {
        for (const sheet of acceptance.sheets) {
            if (sheet.band_index !== bandIndex || sheet.state !== 'used') continue;
            const color = sheetColorFor(acceptance, bandIndex, sheet.id);
            const pieces = sheet.pieces && sheet.pieces.length ? sheet.pieces : [[sheet.start_angle, sheet.end_angle]];
            for (const [a,b] of pieces) {
                if (b-a <= 1e-9) continue;
                const path = svg('path', { d: arcPath(a,b,186), class:'sweep-arc', stroke:color });
                path.append(svg('title', null, `${sheet.id} 扫测弧 ${a}°–${b}°（${directionLabel(sheet.direction)}），累计范围 ${sheet.cumulative_min}–${sheet.cumulative_max} 线性功率·度`));
                root.append(path);
                for (const ang of [a,b]) {
                    const [ex,ey] = xy(ang,186);
                    const dot = svg('circle',{cx:ex,cy:ey,r:3.2,class:'sweep-end',fill:color});
                    dot.append(svg('title', null, `${sheet.id} 弧端 ${ang}°`));
                    root.append(dot);
                }
            }
        }
    }

    // Captured stations that failed the existing criteria stay visible as
    // missing markers instead of vanishing from the polar chart.
    band.points.forEach((row) => {
        if (row.relative_db != null) return;
        const marker = diamond(row.angle, 175, 6, '#ff938b', 'station-missing');
        marker.append(svg('title', null, `${row.angle}° 定点缺测：${statusLabel(row.status)}`));
        root.append(marker);
    });
    // Planned stations with no recording at all (计划缺站).
    if (acceptance && acceptance.bands[bandIndex]) {
        for (const st of acceptance.bands[bandIndex].stations) {
            if (st.source !== 'planned' || st.status !== 'planned_missing') continue;
            const marker = diamond(st.angle, 175, 7, '#fcd34d', 'station-planned');
            marker.append(svg('title', null, `${st.angle}° 计划缺站（无定点录音）`));
            root.append(marker);
        }
    }

    band.points.forEach((row,i) => {
        if (row.relative_db == null) return;
        const [cx,cy]=location(row);
        const next=band.points[(i+1)%band.points.length];
        const gap=(next.angle-row.angle+360)%360;
        if (next.relative_db != null && gap <= maxGap) {
            const [x2,y2]=location(next);
            root.append(svg('line',{x1:cx,y1:cy,x2,y2,class:'curve'}));
        }
        root.append(svg('circle',{cx,cy,r:3.8,class:'value'}));
    });
}
