import { boot } from './editor.js';
import { drawPlot } from './plot.js';
import { readout } from './readout.js';
import { attachAudio } from './listen.js';
import { save } from './file.js';

const frequency = document.querySelector('#frequency');
let measured;
let sources;
function selectBand() {
    if (!measured) return;
    const band = measured.bands[Number(frequency.value)];
    drawPlot(document.querySelector('#polar'), band, measured.max_gap);
    readout(band, angle => attachAudio(sources, angle));
}
const workspace = boot('/api/polar-mic', (result, input) => {
    measured = result;
    sources = input;
    frequency.replaceChildren(...result.bands.map((band, index) => new Option(band.name ? `${band.name}（${band.actual} Hz）` : `${band.actual} Hz`, index)));
    selectBand();
});
frequency.addEventListener('change', selectBand);
document.querySelector('#download').addEventListener('click', () => {
    if (workspace.output()) save('传声器测量.json',JSON.stringify(workspace.output(),null,2));
});
