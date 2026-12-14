// Records the landing page's mode clips on macOS. Each clip opens a page of
// the built site in a full-screen Safari window, set up as clips.mjs says,
// drives a scratch Neru daemon through the CLI, and records the screen with
// the pointer. It writes <out>/<clip>.mov and <out>/<clip>.json, the time of
// each step.
//
// node record.mjs <out dir> <safari window id> <clip>...
// NERU (the binary), SITE (the site's origin) and TMPDIR (the scratch
// daemon's) come from the environment.
//
// Setup, on a 1920x1080 display:
//   just website-build && just website-preview      the site on :4399
//   TMPDIR=$(mktemp -d) neru launch --config neru.toml   beside your own Neru
//   a Safari window in full screen at 200% zoom, with View > Always Show
//   Toolbar in Full Screen off, and no window manager tiling it
// Then encode.mjs <out dir> ../../public/media/modes <clip>...
// Vim needs Screen Recording for the scratch binary, and its first read of
// the screen is slow, so open vim once before recording.
import { execFileSync, spawn } from 'node:child_process';
import fs from 'node:fs';
import { clips, frame } from './clips.mjs';

const [out, windowId, ...names] = process.argv.slice(2);
const neru = process.env.NERU ?? 'neru';
const site = process.env.SITE ?? 'http://localhost:4399';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const run = (args) => execFileSync(neru, args, { stdio: 'pipe' });
const safari = (script) =>
  execFileSync('osascript', ['-e', `tell application "Safari" to ${script}`]).toString().trim();

fs.mkdirSync(out, { recursive: true });
// Vim's y copies, so the clipboard goes back as it was.
const clipboard = execFileSync('pbpaste');
for (const name of names) {
  const clip = clips[name];
  if (!clip) throw new Error(`no clip named ${name}`);
  const win = `(first window whose id is ${windowId})`;
  const { w, h } = frame;
  if (safari(`get bounds of ${win}`) !== `0, 0, ${w}, ${h}`) throw new Error(`window ${windowId} is not full screen`);
  // A fresh tab per clip, since the sidebar keeps its open groups in the
  // tab's session storage.
  safari(`tell ${win}
    set old to count tabs
    set current tab to (make new tab at end of tabs with properties {URL:"${site}${clip.url}"})
    repeat old times
      close tab 1
    end repeat
  end tell`);
  safari('activate');
  await sleep(2500);
  if (clip.prepare) for (const args of clip.prepare) run(args), await sleep(400);
  run(['action', 'move_mouse', '--x', String(clip.park[0]), '--y', String(clip.park[1])]);
  await settle();
  // A label step expands to one step per key of a two-key label.
  const steps = clip.steps.flatMap((step) =>
    step.label === undefined ? [step] : Array.from({ length: 2 }, (_, i) => ({ at: step.at + i * step.label, key: i })),
  );
  const last = steps.at(-1);
  const length = last.at + (last.repeat ?? 1) * (last.every ?? 0) + clip.tail;
  // screencapture will not replace a file.
  fs.rmSync(`${out}/${name}.mov`, { force: true });
  const capture = spawn('screencapture', ['-v', '-C', '-x', `-R0,0,${w},${h}`, `-V${Math.ceil(length + 3)}`, `${out}/${name}.mov`]);
  await sleep(1500);
  const start = performance.now();
  const log = [];
  let label;
  for (const step of steps) {
    const wait = step.at * 1000 - (performance.now() - start);
    if (wait > 0) await sleep(wait);
    // Labels are assigned afresh on every scan, so the target's label is read
    // while the mode is open, as drawn.
    if (step.key === 0) label = targetLabel(clip.target);
    const keys = step.key === undefined ? step.keys : [...label.slice(0, step.key + 1).toUpperCase()];
    log.push({ at: (performance.now() - start) / 1000, keys });
    if (step.key !== undefined) run(['action', 'feed', '--mode', label[step.key].toLowerCase()]);
    else {
      for (let i = 0; i < (step.repeat ?? 1); i++) {
        if (i > 0) await sleep(step.every * 1000);
        run(step.run);
      }
    }
  }
  await new Promise((r) => capture.on('exit', r));
  run(['idle']);
  fs.writeFileSync(`${out}/${name}.json`, JSON.stringify({ length, log }, null, 2));
  console.log(name, label ?? '', log.map((l) => `${l.at.toFixed(2)} ${l.keys.join(' ')}`).join(', '));
}
execFileSync('pbcopy', { input: clipboard });

// Waits until two scans a moment apart label the same elements, so the page
// has finished loading and laying out.
async function settle() {
  let last;
  for (let i = 0; i < 20; i++) {
    const scan = run(['query', 'hints', '--json']).toString();
    if (scan === last) return;
    last = scan;
    await sleep(700);
  }
  throw new Error('the page kept changing');
}

function targetLabel(title) {
  const { hints } = JSON.parse(run(['query', 'hints', '--json']).toString());
  const hint = hints.find((h) => [h.title, h.description, h.value].includes(title));
  if (!hint || hint.label.length !== 2) throw new Error(`no two-key hint for ${title}`);
  return hint.label;
}
