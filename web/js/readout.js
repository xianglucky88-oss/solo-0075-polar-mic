import { button, number, element } from './dom.js';
import { table } from './table.js';

const labels = {
    measured: '已测',
    conflict: '读数冲突',
    reference_silent: '参考过低',
    output_silent: '输出过低',
    incoherent: '相干不足',
    clipped: '削顶',
    timing_out_of_tolerance: '对时超差',
};

const clipLabels = {
    clip_mic: '被测通道碰满幅',
    clip_ref: '参考通道碰满幅',
    clip_both: '两轨碰满幅',
};

function value(v, unit) {
    return v == null ? '缺少证据' : `${number(v)} ${unit}`;
}

function droppedList(take) {
    const list = element('ul', undefined, 'dropped');
    for (const window of take.dropped_windows || []) {
        list.append(element('li', `${number(window.start_ms)} ms 起 ${window.samples} 点：${clipLabels[window.reason] || window.reason}`));
    }
    return list;
}

function takeDetail(take) {
    const detail = element('div', undefined, 'take');
    const head = element('p');
    head.append(element('strong', take.name || `测次 ${take.index}`));
    head.append(document.createTextNode(
        `　${labels[take.status] || take.status}　电平 ${value(take.gain_db, 'dB')}` +
        `　原始相位 ${value(take.raw_phase, '°')}　共同时序相位 ${value(take.phase, '°')}` +
        `　相干 ${number(take.coherence, 3)}　可信窗 ${take.windows}　固定延迟 ${number(take.delay_ms, 3)} ms` +
        `　${take.accepted ? '参与合成' : '未参与合成'}`
    ));
    detail.append(head);
    const rejected = (take.dropped_windows || []).length;
    detail.append(element('p', rejected ? `弃用窗 ${rejected} 个：` : '无弃用窗。'));
    if (rejected) detail.append(droppedList(take));
    return detail;
}

export function readout(band, listen) {
    document.querySelector('#axis').textContent = value(band.axis_db, 'dB');
    document.querySelector('#width').textContent = value(band.width.total, '°');
    document.querySelector('#rear').textContent = value(band.front_back, 'dB');

    const inspection = document.querySelector('#inspection');
    inspection.replaceChildren();

    const rows = band.points.map(point => {
        const takes = point.takes || [];
        const controls = element('span', undefined, 'takes');
        for (const take of takes) {
            const open = button(take.name || `测次 ${take.index}`, () => {
                inspection.replaceChildren(takeDetail(take));
            }, 'take-open');
            controls.append(open);
            controls.append(button('装入', () => listen(take.index)));
        }
        return [
            `${point.angle}°`,
            labels[point.status] || point.status,
            value(point.relative_db, 'dB'),
            value(point.phase, '°'),
            number(point.coherence, 3),
            `${point.windows} / ${takes.length} 测次`,
            controls,
        ];
    });
    document.querySelector('#data').replaceChildren(
        table(['方位', '状态', '相对电平', '相位', '相干', '可信窗 / 测次', '测次与回听'], rows),
    );
}
