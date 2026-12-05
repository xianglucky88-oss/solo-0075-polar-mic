import { element } from './dom.js';
import { table } from './table.js';

const nullLabels = {
    measured: '已测',
    pickup_unresolved: '拾音仅上界',
    not_excited: '未激发',
    review: '待查',
    incoherent: '相干不足',
};

function interval(v, digits = 4) {
    if (v == null) return '—';
    const fmt = x => Number.isFinite(x) ? x.toLocaleString('zh-CN', { maximumFractionDigits: digits }) : '—';
    return `[${fmt(v.lower)}, ${fmt(v.upper)}]`;
}

function dbInterval(v) {
    if (v == null) return '—';
    const fmt = x => Number.isFinite(x) ? x.toLocaleString('zh-CN', { maximumFractionDigits: 2 }) : '−∞';
    return `[${fmt(v.lower)}, ${fmt(v.upper)}] dB`;
}

function angleInterval(v) {
    if (v == null) return '缺少证据';
    return `${v.lower.toFixed(2)}° ~ ${v.upper.toFixed(2)}°`;
}

export function nullReadout(root, band) {
    root.replaceChildren();
    const nb = band.null;
    if (!nb) {
        root.append(element('p', '该频点无窄陷验收工单。'));
        return;
    }
    const banner = element('p', nb.axis_pass
        ? `同频零轴参考通过，置信度 ${(nb.confidence * 100).toFixed(1)}%，要求衰减 ${nb.required_decay_db} dB。`
        : '同频零轴未取得可信下界：不签发相对衰减与半功率交角。');
    banner.dataset.level = nb.axis_pass ? 'ok' : 'warn';
    root.append(banner);

    const rows = nb.points.map(p => [
        `${p.angle}°`,
        nullLabels[p.status] ?? p.status,
        interval(p.reference),
        interval(p.pickup, 5),
        dbInterval(p.relative_db),
        p.phase == null ? '—' : `${p.phase.toFixed(1)}°`,
        p.coherence ? p.coherence.toFixed(3) : '—',
        `${p.noise_mic.toExponential(1)} / ${p.noise_ref.toExponential(1)}`,
    ]);
    root.append(table(
        ['方位', '状态', '参考幅度', '拾音幅度', '相对电平', '相位', '相干', '底噪 拾音/参考'],
        rows,
    ));

    if (nb.axis_pass && nb.decay?.length) {
        const decayRows = nb.decay.map(d => [
            `${d.angle}°`,
            d.confirmed ? '达到' : '未达到',
            `最差 ${Number.isFinite(d.worst_case_db) ? d.worst_case_db.toFixed(2) : '−∞'} dB`,
        ]);
        root.append(element('h3', '相对衰减签发'));
        root.append(table(['方位', `要求 ${nb.required_decay_db} dB`, '置信上界'], decayRows));
    }

    const beam = element('dl', '');
    beam.className = 'metrics';
    const item = (term, value) => {
        const wrap = element('div');
        wrap.append(element('dt', term), element('dd', value));
        beam.append(wrap);
    };
    item('半功率左交角', angleInterval(nb.half_power_left));
    item('半功率右交角', angleInterval(nb.half_power_right));
    root.append(element('h3', '区间约束的半功率交角'), beam);
}
