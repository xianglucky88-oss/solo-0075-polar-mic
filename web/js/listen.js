import { bytes } from './file.js';

let url;
export function attachAudio(sources, index) {
    const source = sources.captures[index];
    if (!source) return;
    const player = document.querySelector('#player');
    player.pause();
    if (url) URL.revokeObjectURL(url);
    url = URL.createObjectURL(new Blob([bytes(source.wav)], { type: 'audio/wav' }));
    player.src = url;
    const name = source.take ? `${source.angle}° ${source.take}` : `${source.angle}° 原始录音`;
    document.querySelector('#listening').textContent = `正在复核 ${name}，左侧为传声器，右侧为参考。`;
}
