import { bytes } from './file.js';
let url;
export function attachAudio(sources, angle) {
    const source = sources.captures.find(capture => ((capture.angle % 360)+360)%360 === angle);
    if (!source) return;
    const player = document.querySelector('#player');
    player.pause();
    if (url) URL.revokeObjectURL(url);
    url = URL.createObjectURL(new Blob([bytes(source.wav)], {type:'audio/wav'}));
    player.src = url;
    document.querySelector('#listening').textContent = `正在复核 ${angle}° 原始录音，左侧为传声器，右侧为参考。`;
}
