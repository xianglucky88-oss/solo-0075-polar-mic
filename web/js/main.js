import { boot } from './editor.js';
import { drawPlot } from './plot.js';
import { readout } from './readout.js';
import { renderLobes, renderTracking } from './lobes.js';
import { attachAudio } from './listen.js';
import { save } from './file.js';
import { client } from './http.js';

const frequency = document.querySelector('#frequency');
const api = client('/api/polar-mic');
let measured;
let sources;
function selectBand() {
    if (!measured) return;
    const index = Number(frequency.value);
    const band = measured.bands[index];
    drawPlot(document.querySelector('#polar'), band, measured.max_gap);
    readout(band, angle => attachAudio(sources, angle));
    renderLobes(document.querySelector('#lobes'), band);
    renderTracking(document.querySelector('#tracking'), measured);
}
const workspace = boot('/api/polar-mic', (result, input) => {
    measured = result;
    sources = input;
    frequency.replaceChildren(...result.bands.map((band, index) => new Option(`${band.actual} Hz`, index)));
    selectBand();
});
frequency.addEventListener('change', selectBand);
document.querySelector('#dual').addEventListener('click', () => {
    workspace.load(() => api.sampleCase('dual'));
});
document.querySelector('#download').addEventListener('click', () => {
    if (workspace.output()) save('传声器测量.json', JSON.stringify(workspace.output(), null, 2));
});
