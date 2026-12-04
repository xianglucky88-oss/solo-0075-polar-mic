import { button, number } from './dom.js';
import { table } from './table.js';
const labels = {measured:'已测', reference_silent:'参考过低',output_silent:'输出过低',incoherent:'相干不足',clipped:'削顶',untracked:'未跟踪'};
const reasons = {paused:'停发',ambiguous:'多解',deviation:'偏离',interference:'干扰'};
function review(row) {
    if (!row.review || !row.review.length) return '—';
    return row.review.map(s => `${number(s.start,2)}–${number(s.end,2)} s ${reasons[s.reason] ?? s.reason}`).join('；');
}
export function readout(band, listen) {
    const value = (v,unit) => v == null ? '缺少证据' : `${number(v)} ${unit}`;
    document.querySelector('#axis').textContent = value(band.axis_db,'dB');
    document.querySelector('#width').textContent = value(band.width.total,'°');
    document.querySelector('#rear').textContent = value(band.front_back,'dB');
    document.querySelector('#data').replaceChildren(table(['方位','状态','相对电平','相位','相干','窗数','回查','回听'],band.points.map(p => [
        `${p.angle}°`,labels[p.status],value(p.relative_db,'dB'),value(p.phase,'°'),number(p.coherence,3),p.windows,review(p),button('装入',()=>listen(p.angle)),
    ])));
}
