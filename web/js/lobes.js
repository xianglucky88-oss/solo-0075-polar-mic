import { element } from './dom.js';
import { table } from './table.js';
import { number } from './dom.js';

const endReason = { gap: '角距超限', invalid: '录音无效', circle: '整周在线以上' };

function endpointCell(endpoint) {
    if (endpoint.confirmed && endpoint.angle != null) {
        return `${number(endpoint.angle, 1)}° 交点`;
    }
    const reason = endReason[endpoint.reason] || '证据不足';
    const evidence = endpoint.evidence_angle != null ? `，证据 ${number(endpoint.evidence_angle, 1)}°` : '';
    return `${reason}·端未证实${evidence}`;
}

function badge(text, className) {
    return element('span', text, `badge ${className}`);
}

export function renderLobes(root, band) {
    root.replaceChildren();
    const title = element('h3', '统一半功率角段（按本频最强可信采样 −3 dB 线）');
    root.append(title);
    const lobes = band.lobes || [];
    if (lobes.length === 0) {
        root.append(element('p', '本频带没有可识别的线以上连通角段。', 'muted'));
        return;
    }
    const rows = lobes.map(lobe => [
        `#${lobe.id + 1}${lobe.cross_zero ? '（跨 0° 合并）' : ''}`,
        `${number(lobe.peak_angle, 0)}°`,
        `${number(lobe.peak_db, 2)} dB`,
        endpointCell(lobe.start),
        endpointCell(lobe.end),
        lobe.width == null ? '宽度未证实' : `${number(lobe.width, 1)}°`,
    ]);
    root.append(table(['瓣', '峰值方位', '峰值电平', '进入端', '离开端', '半功率宽'], rows));
}

function pairCell(pair) {
    const node = element('span');
    node.append(`${pair.band_a_lobe + 1} 号瓣 ↔ ${pair.band_b_lobe + 1} 号瓣 `);
    node.append(badge(`${number(pair.common_width, 1)}°`, pair.status === 'pending' ? 'badge-dispute' : 'badge-ok'));
    return node;
}

function schemeLine(scheme, index) {
    const line = element('div', '', 'scheme');
    line.append(element('span', `方案 ${index + 1}（总共同角宽 ${number(scheme.total, 2)}°）：`, 'scheme-total'));
    scheme.pairs.forEach((pair, i) => {
        if (i > 0) line.append(document.createTextNode('；'));
        line.append(pairCell(pair));
    });
    return line;
}

export function renderTracking(root, report) {
    root.replaceChildren();
    const tracks = report.tracking || [];
    if (tracks.length === 0) return;
    root.append(element('h3', '相邻频带瓣跟踪（共同角宽最大的一对一延续）'));
    for (const track of tracks) {
        const block = element('div', '', 'track-block');
        block.append(element('h4', `频带 ${track.band_a + 1} → ${track.band_b + 1}`));
        if (track.unique) {
            block.append(element('p', `唯一最大方案，总共同角宽 ${number(track.best_total, 2)}°`));
            block.append(table(['延续配对', '共同角宽', '状态'], track.pairs.map(pair => [
                `${pair.band_a_lobe + 1} 号瓣 ↔ ${pair.band_b_lobe + 1} 号瓣`,
                `${number(pair.common_width, 2)}°`,
                badge('已证实延续', 'badge-ok'),
            ])));
        } else {
            block.append(element('p', `最大总分 ${number(track.best_total, 2)}° 存在多个并列方案；共有延续已确认，争议配对保留待查。`, 'dispute-note'));
            if (track.pairs.length > 0) {
                block.append(table(['共有延续', '共同角宽', '状态'], track.pairs.map(pair => [
                    `${pair.band_a_lobe + 1} 号瓣 ↔ ${pair.band_b_lobe + 1} 号瓣`,
                    `${number(pair.common_width, 2)}°`,
                    badge('所有最优方案共有', 'badge-ok'),
                ])));
            }
            if (track.disputed.length > 0) {
                block.append(table(['争议配对', '共同角宽', '状态'], track.disputed.map(pair => [
                    `${pair.band_a_lobe + 1} 号瓣 ↔ ${pair.band_b_lobe + 1} 号瓣`,
                    `${number(pair.common_width, 3)}°`,
                    badge('待查', 'badge-dispute'),
                ])));
            }
            for (let i = 0; i < track.schemes.length; i++) {
                block.append(schemeLine(track.schemes[i], i));
            }
        }
        root.append(block);
    }
}
