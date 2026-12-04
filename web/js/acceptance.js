import { element, number } from './dom.js';
import { table } from './table.js';
import { sheetColorFor } from './plot.js';
import {
    VERDICT_LABELS, REASON_LABELS, SHEET_STATE_LABELS,
    statusLabel, directionLabel,
} from './labels.js';

const fmt = (v, digits = 3) => (v == null || !Number.isFinite(v) ? '—' : number(v, digits));

function badge(text, kind) {
    return element('span', text, `badge badge-${kind}`);
}

function metric(label, value, unit = '') {
    const box = element('div', null, 'acc-metric');
    box.append(element('dt', label), element('dd', `${value}${unit ? ` ${unit}` : ''}`));
    return box;
}

function conflictBox(conflict) {
    const box = element('div', null, `conflict conflict-${conflict.kind}`);
    box.append(element('h4', '已证无解 · 不能同时成立的证据'));
    box.append(element('p', conflict.message));
    if (conflict.sheet_ids?.length) {
        const row = element('p', null, 'chip-row');
        row.append(element('span', '涉及扫测单：', 'chip-label'));
        for (const id of conflict.sheet_ids) row.append(element('span', id, 'chip chip-sheet'));
        box.append(row);
    }
    if (conflict.station_angles?.length) {
        const row = element('p', null, 'chip-row');
        row.append(element('span', '相关方位：', 'chip-label'));
        for (const angle of conflict.station_angles) row.append(element('span', `${angle}°`, 'chip chip-angle'));
        box.append(row);
    }
    if (conflict.pair_conflicts?.length) {
        const list = element('ul', null, 'conflict-pairs');
        for (const pair of conflict.pair_conflicts) {
            list.append(element('li', `${pair[0]} × ${pair[1]}（各自单独可行，合用冲突）`));
        }
        box.append(list);
    }
    return box;
}

function sheetCard(sheet, color, onToggle) {
    const card = element('div', null, `sheet-card sheet-state-${sheet.state}`);
    const head = element('div', null, 'sheet-head');
    const dot = element('span', null, 'sheet-dot');
    dot.style.backgroundColor = color;
    head.append(dot, element('strong', sheet.id), badge(SHEET_STATE_LABELS[sheet.state] ?? sheet.state, sheet.state));
    card.append(head);

    const lines = [
        ['实测频率', `${fmt(sheet.frequency, 2)} Hz`],
        ['角弧', `${sheet.start_angle}° → ${sheet.end_angle}° · ${directionLabel(sheet.direction)} · 弧长 ${fmt(sheet.arc_length, 1)}°`],
        ['累计功率范围', `[${fmt(sheet.cumulative_min, 3)}, ${fmt(sheet.cumulative_max, 3)}] 线性传递功率·度`],
        ['换到轴向基准', sheet.normalized_min == null
            ? '轴向不可用'
            : `[${fmt(sheet.normalized_min, 4)}, ${fmt(sheet.normalized_max, 4)}] 轴向功率·度`],
    ];
    for (const [k, v] of lines) {
        const line = element('p', null, 'sheet-line');
        line.append(element('span', k, 'sheet-k'), document.createTextNode(v));
        card.append(line);
    }
    if (sheet.crossesZero) {
        const tagLine = element('p', null, 'crosszero-tag');
        tagLine.append(badge('跨零角弧（每度变化限制同样适用）', 'cross'));
        card.append(tagLine);
    }

    const label = element('label', null, 'sheet-toggle');
    const checkbox = document.createElement('input');
    checkbox.type = 'checkbox';
    checkbox.checked = sheet.state === 'used';
    checkbox.disabled = sheet.state === 'frequency_mismatch';
    checkbox.addEventListener('change', () => onToggle(sheet.id, checkbox.checked));
    const hint = sheet.state === 'frequency_mismatch'
        ? '频率与该带实际频率不符，不能参与'
        : (checkbox.checked ? '取消勾选即停用此单并立即重算' : '勾选重新启用此单并重算');
    label.append(checkbox, document.createTextNode(hint));
    card.append(label);
    return card;
}

export function renderAcceptance(root, acceptance, bandIndex, callbacks = {}) {
    root.replaceChildren();
    const { onSelectBand = () => {}, onToggleSheet = () => {} } = callbacks;

    if (!acceptance) {
        const hint = element('div', null, 'acc-empty');
        hint.append(element('h3', '平面指向因子验收'));
        hint.append(element('p', '当前项目未提供工单（门槛、因子精度、每度最大变化）或匀速扫测单。载入顶部「扫测验收核对样例」，可核对两张部分重叠且都跨过 120° 缺站的扫测单：定点单独待查，合用扫测后通过，改动一张后可复现共同无解。'));
        root.append(hint);
        return;
    }

    const formula = element('p', null, 'acc-formula');
    formula.append(document.createTextNode(
        '平面指向因子 D = 实测轴向功率 P₀ ÷ 整圈角平均功率（(1/360)∮P(θ)dθ）。求解器在非负、每度变化受限的同一条功率曲线上，用全部在用扫测单的角弧累计范围求 D 的最紧可证区间；结论按工单精度报告。'));
    root.append(formula);

    const summary = table(
        ['频带（实际）', '轴向功率', '因子报告范围', '结论'],
        acceptance.bands.map((b) => {
            const range = b.factor_min == null ? '—' : `[${fmt(b.factor_min, b.factor_decimals)}, ${fmt(b.factor_max, b.factor_decimals)}]`;
            return [
                element('button', `${fmt(b.actual, 1)} Hz`, 'band-link'),
                fmt(b.axis_power, 4),
                range,
                badge(VERDICT_LABELS[b.conclusion] ?? b.conclusion, b.conclusion),
            ];
        }),
    );
    summary.classList.add('band-summary');
    summary.querySelectorAll('tbody tr').forEach((tr, i) => {
        tr.classList.toggle('band-row-active', i === bandIndex);
        tr.tabIndex = 0;
        tr.addEventListener('click', () => onSelectBand(i));
        tr.addEventListener('keydown', (e) => {
            if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onSelectBand(i); }
        });
    });
    root.append(summary);

    const b = acceptance.bands[bandIndex];
    if (!b) return;
    const detail = element('section', null, `acc-detail verdict-${b.conclusion}`);
    const banner = element('div', null, 'verdict-banner');
    banner.append(badge(VERDICT_LABELS[b.conclusion] ?? b.conclusion, `${b.conclusion} badge-lg`));
    const reason = element('div', null, 'verdict-reason');
    reason.append(element('strong', REASON_LABELS[b.reason] ?? b.reason));
    reason.append(element('span', b.message || ''));
    banner.append(reason);
    detail.append(banner);

    const metrics = element('dl', null, 'acc-metrics');
    metrics.append(
        metric('达标门槛 D ≥', fmt(b.gate, 2)),
        metric('报告精度', `${b.factor_decimals} 位小数`),
        metric('轴向功率 P₀', fmt(b.axis_power, 4)),
        metric('整圈积分 ∮q dθ', b.integral_min == null ? '—' : `[${fmt(b.integral_min, 2)}, ${fmt(b.integral_max, 2)}]`),
        metric('可证因子区间', b.proven_min == null ? '—' : `[${fmt(b.proven_min, 4)}, ${fmt(b.proven_max, 4)}]`),
        metric('工单精度报告范围', b.factor_min == null ? '—' : `[${fmt(b.factor_min, b.factor_decimals)}, ${fmt(b.factor_max, b.factor_decimals)}]`),
    );
    detail.append(metrics);

    const missing = b.stations.filter(st => !st.credible);
    if (missing.length) {
        const row = element('div', null, 'chip-row stations-missing');
        row.append(element('span', '保留的缺测/缺站状态：', 'chip-label'));
        for (const st of missing) {
            row.append(element('span', `${st.angle}° ${statusLabel(st.status)}`, st.source === 'planned' ? 'chip chip-planned' : 'chip chip-failed'));
        }
        detail.append(row);
    }

    const bandSheets = acceptance.sheets.filter(s => s.band_index === bandIndex);
    if (bandSheets.length) {
        detail.append(element('h3', '本带扫测单（复核可停用）'));
        const grid = element('div', null, 'sheet-grid');
        for (const s of bandSheets) {
            grid.append(sheetCard(s, sheetColorFor(acceptance, bandIndex, s.id), onToggleSheet));
        }
        detail.append(grid);
    }
    const unmatched = acceptance.sheets.filter(s => s.band_index == null);
    if (unmatched.length) {
        detail.append(element('h3', '未匹配频带的扫测单'));
        for (const s of unmatched) {
            const line = element('p', null, 'unmatched-sheet');
            line.append(document.createTextNode(`${s.id}（${fmt(s.frequency, 2)} Hz）：${SHEET_STATE_LABELS[s.state] ?? s.state}，未参与任何频带判定。`));
            detail.append(line);
        }
    }

    for (const c of b.conflicts ?? []) detail.append(conflictBox(c));
    for (const w of acceptance.warnings ?? []) detail.append(element('p', null, 'acc-warning', w));

    const disableLog = acceptance.disable_log || [];
    if (disableLog.length || acceptance.disabled_sweeps?.length) {
        const log = element('details', null, 'disable-log');
        log.open = true;
        log.append(element('summary', `停用/启用记录（${disableLog.length} 条）`));
        const list = element('ul');
        for (const ev of disableLog) {
            list.append(element('li', `#${ev.seq || '—'} ${ev.action === 'disable' ? '停用' : '启用'} 扫测单 ${ev.sheet_id}`));
        }
        if (!disableLog.length && acceptance.disabled_sweeps.length) {
            list.append(element('li', `当前停用：${acceptance.disabled_sweeps.join('、')}`));
        }
        log.append(list);
        detail.append(log);
    }
    root.append(detail);
}
