export function element(tag, text, className) {
    const node = document.createElement(tag);
    if (text != null) node.textContent = text;
    if (className) node.className = className;
    return node;
}

export function button(label, action, className) {
    const control = element('button', label, className);
    control.type = 'button';
    control.addEventListener('click', action);
    return control;
}

export function number(value, decimals = 2) {
    return Number.isFinite(value) ? value.toLocaleString('zh-CN', { maximumFractionDigits: decimals }) : '—';
}
