import { boot } from './editor.js';
import { drawPlot } from './plot.js';
import { readout } from './readout.js';
import { attachAudio } from './listen.js';
import { save } from './file.js';
import { renderAcceptance } from './acceptance.js';
import { client } from './http.js';

const frequency = document.querySelector('#frequency');
const acceptanceRoot = document.querySelector('#acceptance');
const editor = document.querySelector('#source');
const sweepClient = client('/api/polar-mic');
let measured;
let sources;
let selectedBand = 0;

function selectBand() {
    if (!measured) return;
    selectedBand = Number(frequency.value);
    const band = measured.bands[selectedBand];
    drawPlot(document.querySelector('#polar'), band, measured.max_gap, measured.acceptance, selectedBand);
    readout(band, angle => attachAudio(sources, angle));
    renderAcceptance(acceptanceRoot, measured.acceptance, selectedBand, {
        onSelectBand(i) {
            selectedBand = i;
            frequency.value = String(i);
            selectBand();
        },
        onToggleSheet: toggleSheet,
    });
}

const workspace = boot('/api/polar-mic', (result, input) => {
    measured = result;
    sources = input;
    frequency.replaceChildren(...result.bands.map((band, index) => new Option(`${band.actual} Hz`, index)));
    frequency.value = String(Math.min(selectedBand, result.bands.length - 1));
    selectBand();
});
frequency.addEventListener('change', selectBand);

async function loadSweepSample() {
    const sample = await sweepClient.sweepSample();
    selectedBand = 0;
    await workspace.load(sample);
}
document.querySelector('#sweep-sample').addEventListener('click', () => {
    loadSweepSample().catch(error => document.querySelector('#status').textContent = error.message);
});

// The reviewer toggles a sweep sheet: mirror the decision into the project JSON
// (disabled list + audit log) and recompute through the same production route,
// so the downloaded report always carries the current judgment and record.
async function toggleSheet(sheetId, enabled) {
    let data;
    try {
        data = JSON.parse(editor.value);
    } catch {
        return;
    }
    data.disabled_sweeps = (data.disabled_sweeps || []).filter(id => id !== sheetId);
    if (!enabled) data.disabled_sweeps.push(sheetId);
    data.disable_log = data.disable_log || [];
    data.disable_log.push({
        sheet_id: sheetId,
        action: enabled ? 'enable' : 'disable',
        seq: data.disable_log.length + 1,
    });
    editor.value = JSON.stringify(data, null, 2);
    await workspace.recompute();
}

document.querySelector('#download').addEventListener('click', () => {
    if (workspace.output()) save('传声器测量报告.json', JSON.stringify(workspace.output(), null, 2));
});
