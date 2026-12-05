import { client } from './http.js';
import { drawCoverage } from './coverage.js';
import { save, bytes } from './file.js';

const root = document.querySelector('#joint');
const frequencySelect = document.querySelector('#joint-frequency');
const statusLine = document.querySelector('#joint-status');
const table = document.querySelector('#joint-data');
const download = document.querySelector('#joint-download');
const resample = document.querySelector('#joint-sample');
const submit = document.querySelector('#joint-compute');
const source = document.querySelector('#joint-source');
const upload = document.querySelector('#joint-upload');
const api = client('/api/polar-mic/reconcile');

let report;
let mounts = [];
let sources;
let audioURL;

function say(text, error = false) {
    statusLine.textContent = text;
    statusLine.dataset.level = error ? 'error' : 'info';
}

const labels = {
    proven: '可签字',
    undetermined: '未定',
    conflict: '矛盾',
    insufficient: '缺证',
};

function tone(value) {
    if (value == null) return '—';
    return `${value.toFixed(2)} dB`;
}

function zone(angle) {
    if (angle == null) return '—';
    if (Math.abs(angle) < 0.01) return '正轴';
    if (Math.abs(Math.abs(angle) - 180) < 0.01) return '背轴';
    return `${angle.toFixed(1)}°`;
}

function showBand() {
    if (!report) return;
    const band = report.bands[Number(frequencySelect.value)];
    drawCoverage(root, band, mounts);
    const head = document.createElement('tr');
    for (const title of ['射线', '水平面', '竖直面', '两面差']) {
        const cell = document.createElement('th');
        cell.textContent = title;
        head.append(cell);
    }
    const rows = [head];
    for (const ray of [band.front, band.back]) {
        const row = document.createElement('tr');
        const side = plane => {
            if (!plane?.covered) return plane?.missing ? '缺记录' : '缺证';
            return `${plane.level_db.toFixed(2)} dB`;
        };
        const statuses = {proven: '两面已证', partial: '单面有证', unevidenced: '缺证', unstable: '未定'};
        for (const text of [`${zone(ray.angle)}（${statuses[ray.status]}）`, side(ray.horizontal), side(ray.vertical), tone(ray.difference_db)]) {
            const cell = document.createElement('td');
            cell.textContent = text;
            row.append(cell);
        }
        rows.push(row);
    }
    const coverage = document.createElement('table');
    const coverHead = coverage.createTHead().insertRow();
    for (const title of ['装夹', '标称角', '签定角', '相对正轴电平', '回听']) {
        const cell = document.createElement('th');
        cell.textContent = title;
        coverHead.append(cell);
    }
    const coverBody = coverage.createTBody();
    for (const point of band.coverage) {
        const row = coverBody.insertRow();
        for (const text of [
            `${point.plane}（${point.mount}）`,
            `${point.nominal_deg}°`,
            `${point.angle_min_deg.toFixed(1)}…${point.angle_max_deg.toFixed(1)}°`,
            `${point.relative_db.toFixed(2)} dB`,
        ]) row.insertCell().textContent = text;
        const play = document.createElement('button');
        play.type = 'button';
        play.textContent = '装入录音';
        play.addEventListener('click', () => listen(point.mount, point.capture));
        row.insertCell().append(play);
    }
    table.replaceChildren(...rows, coverage);
    if (band.status === 'proven') {
        say(`${band.frequency} Hz：${labels[band.status]}；覆盖 ${band.coverage.length} 个实测方位`);
    } else {
        say(`${band.frequency} Hz：${labels[band.status]}${band.reason ? `，${band.reason}` : ''}`, true);
    }
}

function listen(mountId, capture) {
    const mount = sources?.horizontal?.id === mountId ? sources.horizontal
        : sources?.vertical;
    if (!mount || !mount.captures[capture]) return;
    const player = document.querySelector('#player');
    player.pause();
    if (audioURL) URL.revokeObjectURL(audioURL);
    audioURL = URL.createObjectURL(new Blob([bytes(mount.captures[capture].wav)], {type: 'audio/wav'}));
    player.src = audioURL;
    document.querySelector('#listening').textContent = `正在复核 ${mount.plane} 装夹 ${mount.captures[capture].angle}° 原始录音，左轨传声器，右轨参考。`;
}

function render(result, input) {
    report = result;
    mounts = result.mounts;
    sources = input;
    frequencySelect.replaceChildren(...result.bands.map((band, index) => new Option(`${band.frequency} Hz`, index)));
    if (result.status === 'conflict') {
        say(`存在矛盾：${result.conflicts.map(c => `${c.frequency} Hz ${c.ray}（${c.detail}）`).join('；')}`, true);
    } else if (result.status === 'undetermined') {
        say('可行修正不止一组，覆盖边界未定。');
    } else {
        say(`两面共用修正：水平 ${result.chosen_correction_horizontal?.toFixed(2)}°，竖直 ${result.chosen_correction_vertical?.toFixed(2)}°，增益差 ${result.chosen_gain_difference?.toFixed(2)} dB`);
    }
    const families = document.querySelector('#joint-families');
    const gain = document.querySelector('#joint-gain');
    families.textContent = result.status === 'conflict' ? '无' : `${result.solution_families} 组`;
    gain.textContent = result.gain_difference
        ? `${result.gain_difference.min.toFixed(2)} … ${result.gain_difference.max.toFixed(2)} dB`
        : '—';
    let mountLine = document.querySelector('#joint-mounts');
    if (!mountLine) {
        mountLine = document.createElement('p');
        mountLine.id = 'joint-mounts';
        table.parentElement.append(mountLine);
    }
    mountLine.textContent = mounts.map(m => `${m.plane}（${m.id}）：正向 ${m.forward}°，朝向 ${m.sense > 0 ? '正向' : '反向'}，角度修正 ${m.min_angle}°…${m.max_angle}°，增益误差 ${m.min_gain}…${m.max_gain} dB，录音 ${m.captures.length} 条`).join('；');
    showBand();
    download.dataset.ready = 'true';
}

async function process(work, replace) {
    submit.disabled = true;
    say('复核中…');
    try {
        const input = await work();
        const result = await api.run(input);
        if (replace) source.value = JSON.stringify(input);
        render(result, input);
    } catch (error) {
        say(error.message, true);
    } finally {
        submit.disabled = false;
    }
}

function loadSample() {
    return process(api.sample, true);
}

function recompute() {
    return process(() => {
        try { return JSON.parse(source.value); }
        catch { throw new Error('请检查项目 JSON 格式'); }
    }, false);
}

submit.addEventListener('click', recompute);
resample.addEventListener('click', loadSample);
frequencySelect.addEventListener('change', showBand);
upload.addEventListener('change', () => {
    const file = upload.files[0];
    upload.value = '';
    if (!file) return;
    process(async () => {
        try { return JSON.parse(await file.text()); }
        catch { throw new Error('所选文件不是有效的项目 JSON'); }
    }, true);
});
download.addEventListener('click', () => {
    if (report) save('双装夹复核.json', JSON.stringify(report, null, 2));
});
root.addEventListener('click', () => {
    const band = report?.bands[Number(frequencySelect.value)];
    if (!band || band.status !== 'proven') return;
});
loadSample();
