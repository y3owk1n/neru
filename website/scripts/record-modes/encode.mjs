// Turns a recording from record.mjs into the landing page's clip: trimmed to
// the action, with the keys pressed drawn as keycaps along the bottom, and
// faded back into its first frame so it loops. Writes <media>/<clip>.mp4 and
// <media>/<clip>.jpg, its poster.
//
// node encode.mjs <raw dir> <media dir> <clip>...
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

const [raw, media, ...names] = process.argv.slice(2);
const W = 1280;
const H = 720;
const lead = 0.8; // idle time before the first key
const hold = 1.4; // time on the last frame before the loop fades
const fade = 0.5;
// From the capture starting to the recorder's clock starting, measured as the
// first change on screen in clips whose hotkey draws at once.
const lag = 1.43;
const font = '/System/Library/Fonts/SFNS.ttf';
const sh = (cmd, args) => execFileSync(cmd, args, { stdio: ['ignore', 'pipe', 'pipe'] }).toString();

fs.mkdirSync(media, { recursive: true });
for (const name of names) {
  const mov = path.join(raw, `${name}.mov`);
  const { log } = JSON.parse(fs.readFileSync(path.join(raw, `${name}.json`), 'utf8'));
  const start = log[0].at + lag - lead;
  const end = log.at(-1).at + lag + hold;
  const length = end - start;

  const tmp = fs.mkdtempSync(path.join(raw, `${name}-keys-`));
  const inputs = [];
  const overlays = [];
  log.forEach((entry, i) => {
    const png = path.join(tmp, `${i}.png`);
    keycaps(entry.keys, png);
    const from = entry.at + lag - start;
    const to = i + 1 < log.length ? log[i + 1].at + lag - start : length - fade;
    inputs.push('-i', png);
    overlays.push({ index: i + 1, from, to });
  });

  // The capture writes a frame only when the screen changes, so the stream is
  // filled to a steady rate before it is cut.
  let chain = `[0:v]fps=30,trim=start=${start.toFixed(3)}:duration=${length.toFixed(3)},setpts=PTS-STARTPTS,scale=${W}:${H}:flags=lanczos,setsar=1[v0]`;
  overlays.forEach(({ index, from, to }, i) => {
    chain += `;[v${i}][${index}:v]overlay=x=(W-w)/2:y=H-h-32:enable='between(t,${from.toFixed(3)},${to.toFixed(3)})'[v${i + 1}]`;
  });
  const body = path.join(tmp, 'body.mkv');
  const head = path.join(tmp, 'head.png');
  execFileSync('ffmpeg', ['-y', '-v', 'error', '-i', mov, ...inputs, '-filter_complex', chain, '-map', `[v${overlays.length}]`, '-an', '-c:v', 'libx264', '-preset', 'ultrafast', '-qp', '0', body]);
  execFileSync('ffmpeg', ['-y', '-v', 'error', '-i', body, '-frames:v', '1', head]);

  // The clip fades into its own first frame, so the loop has no seam.
  const fit = 'fps=30,format=yuv420p,setsar=1,settb=AVTB';
  const loop = `[0:v]${fit}[a];[1:v]${fit}[b];[a][b]xfade=transition=fade:duration=${fade}:offset=${(length - fade).toFixed(3)}[out]`;
  const mp4 = path.join(media, `${name}.mp4`);
  execFileSync('ffmpeg', ['-y', '-v', 'error', '-i', body, '-loop', '1', '-t', String(fade), '-i', head, '-filter_complex', loop, '-map', '[out]', '-an', '-c:v', 'libx264', '-preset', 'slow', '-crf', '26', '-movflags', '+faststart', mp4]);
  // The poster is the mode drawn, just before the first key after its hotkey.
  const poster = (log[1].at + lag - start - 0.3).toFixed(3);
  execFileSync('ffmpeg', ['-y', '-v', 'error', '-ss', poster, '-i', mp4, '-frames:v', '1', '-q:v', '4', path.join(media, `${name}.jpg`)]);
  fs.rmSync(tmp, { recursive: true });
  console.log(name, `${length.toFixed(1)}s`, `${Math.round(fs.statSync(mp4).size / 1024)} KB`);
}

// One keycap per key, side by side, in the style of the landing page's kbd.
function keycaps(keys, out) {
  const caps = keys.map((key, i) => {
    const file = `${out}.${i}.png`;
    const text = `${out}.${i}.text.png`;
    execFileSync('magick', ['-background', 'none', '-fill', '#f3f4f6', '-font', font, '-pointsize', '28', `label:${key}`, text]);
    const tw = Number(sh('magick', [text, '-format', '%w', 'info:']));
    const w = Math.max(54, tw + 32);
    execFileSync('magick', [
      '-size', `${w + 4}x62`, 'xc:none',
      '-fill', '#08090b', '-draw', `roundrectangle 2,5 ${w + 1},59 10,10`,
      '-fill', '#1c1d23', '-stroke', '#41434c', '-strokewidth', '1.5', '-draw', `roundrectangle 2,2 ${w + 1},55 10,10`,
      text, '-gravity', 'center', '-geometry', '+0-2', '-composite', file,
    ]);
    return file;
  });
  const row = [];
  caps.forEach((cap, i) => row.push(cap, ...(i + 1 < caps.length ? ['-size', '10x62', 'xc:none'] : [])));
  const strip = `${out}.row.png`;
  execFileSync('magick', ['-background', 'none', ...row, '+append', strip]);
  // The keys sit on a dark pill of their own, so they read over any page.
  const sw = Number(sh('magick', [strip, '-format', '%w', 'info:']));
  execFileSync('magick', [
    '-size', `${sw + 36}x96`, 'xc:none',
    '-fill', 'rgba(10,11,14,0.92)', '-stroke', '#2a2c33', '-strokewidth', '1.5', '-draw', `roundrectangle 1,1 ${sw + 34},94 18,18`,
    strip, '-gravity', 'center', '-geometry', '+0+1', '-composite', out,
  ]);
}
