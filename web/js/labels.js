export const STATUS_LABELS = {
    measured: '已测',
    reference_silent: '参考过低',
    output_silent: '输出过低',
    incoherent: '相干不足',
    clipped: '削顶',
    planned_missing: '计划缺站',
};

export function statusLabel(status) {
    return STATUS_LABELS[status] ?? status ?? '未知';
}

export const VERDICT_LABELS = {
    pass: '通过',
    fail: '未通过',
    pending: '待查',
    conflict: '已证无解',
};

export const REASON_LABELS = {
    axis_unavailable: '轴向实测不可用',
    threshold_crossed: '因子范围跨门槛',
    insufficient_evidence: '数值证据不足',
    inconsistent_evidence: '证据互不相容',
    whole_range_above_threshold: '整段高于门槛',
    whole_range_below_threshold: '整段低于门槛',
};

export const SHEET_STATE_LABELS = {
    used: '参与判定',
    disabled: '复核停用',
    frequency_mismatch: '频率不符',
};

export function directionLabel(direction) {
    const d = String(direction || '').toLowerCase();
    if (['inc', 'increasing', 'increase', 'up', '+', '+1', '增大', '递增', '增加', '正向'].includes(d)) return '角度增大';
    if (['dec', 'decreasing', 'decrease', 'down', '-', '-1', '减小', '递减', '减少', '反向'].includes(d)) return '角度减小';
    return direction || '—';
}
