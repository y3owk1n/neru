// Build settings shared by the Astro config, the content loader and the
// components. scripts/build.sh sets them once per channel. The defaults give
// `npm run dev` a nightly build of the working tree's docs/.
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const websiteDir = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const env = process.env;

export const repo = 'https://github.com/y3owk1n/neru';
export const channel = env.NERU_DOCS_CHANNEL === 'latest' ? 'latest' : 'nightly';
export const docsDir = path.resolve(websiteDir, env.NERU_DOCS_DIR ?? '../docs');
// The git ref docs/ was read from, for links to files the site does not publish.
export const ref = env.NERU_DOCS_REF ?? 'main';
export const latestVersion = env.NERU_LATEST_VERSION ?? 'latest';
export const site = env.NERU_SITE ?? 'https://neru.kylewong.my';
// The root every channel lives under, e.g. "/neru/" on a GitHub Pages project site.
const rootBase = withSlashes(env.NERU_BASE ?? '/');
export const base = channel === 'latest' ? rootBase : `${rootBase}nightly/`;
export const channelBases = { latest: rootBase, nightly: `${rootBase}nightly/` };
// The site name in titles and previews, so a nightly tab or shared link says so.
export const siteTitle = channel === 'latest' ? 'Neru' : 'Neru nightly';
export const ogImage = new URL(`${rootBase}og.png`, site).href;
export const repoRoot = path.dirname(docsDir);
export const changelogPath = path.join(repoRoot, 'CHANGELOG.md');

// public/, from the working directory astro runs in. The build bundles this
// module elsewhere, so import.meta.url does not lead there.
const publicDir = path.resolve('public');

// A file in public/ by its URL. The hash in the query makes a new recording a
// new URL, so no cache serves the old one.
export function mediaUrl(file) {
  const hash = createHash('sha256').update(fs.readFileSync(path.join(publicDir, file))).digest('hex').slice(0, 8);
  return `${base}${file}?v=${hash}`;
}

// A mode's clip or poster, recorded by scripts/record-modes, or null if it has none.
export function modeClip(mode, ext) {
  const file = `media/modes/${mode.toLowerCase().replaceAll(' ', '-')}.${ext}`;
  return fs.existsSync(path.join(publicDir, file)) ? mediaUrl(file) : null;
}

function withSlashes(p) {
  return `/${p.replace(/^\/+|\/+$/g, '')}/`.replace('//', '/');
}

// Page slugs that changed when the docs moved into guide/ and reference/, as
// old: new. The version switcher uses them to open the same page in a release
// from before the move.
export const renamedPages = {
  installation: 'guide/installation',
  'tips-tricks': 'guide/recipes',
  troubleshooting: 'guide/troubleshooting',
  'linux-setup': 'guide/linux',
  'linux-desktops': 'guide/linux-desktops',
  configuration: 'reference/configuration',
  cli: 'reference/cli',
  'cross-platform': 'reference/platform-support',
  roadmap: 'project/roadmap',
  'config-showcases': 'project/showcases',
  'reference/scripting': 'guide/scripting',
};

// Pages split out of an older page, as new: old, so switching to a release
// from before the split opens the page that held the content. A page with no
// older counterpart, such as the glossary, is left out and goes to the
// channel's root.
export const splitPages = {
  'guide/getting-started': 'configuration',
  'guide/configuring': 'guide/getting-started',
  'guide/scripting': 'cli',
  'concepts/bindings': 'reference/configuration',
  'reference/ipc': 'reference/scripting',
};

// Sections that moved to a page of their own, as anchor: page. A link to
// one of these anchors, on whatever page held the section, goes to that page.
// Releases before the docs moved kept scripting and IPC inside CLI.md.
export const movedSections = {
  scripting: 'guide/scripting',
  'ipc-protocol': 'reference/ipc',
};

// Turns a docs path into a page slug. CROSS_PLATFORM.md becomes
// cross-platform, and adr/0001-x.md becomes adr/0001-x.
export function docId(relPath) {
  return relPath.replace(/\.md$/, '').toLowerCase().replaceAll('_', '-');
}

// The site is for people using Neru. Contributor docs stay on GitHub, and
// links to them point there. The last three entries are their names in
// releases from before the docs moved. docs/README.md is the GitHub index,
// which the sidebar replaces, and docs/agents/ holds untracked local files.
export const unpublished = [
  'README.md',
  'agents/',
  'contributing/',
  'adr/',
  'go/',
  'ARCHITECTURE.md',
  'DEVELOPMENT.md',
];

export function isPublished(relPath) {
  return relPath.endsWith('.md') && !unpublished.some((u) => relPath === u || (u.endsWith('/') && relPath.startsWith(u)));
}

// Every published doc, as paths relative to docsDir.
function publishedDocs() {
  return fs
    .readdirSync(docsDir, { recursive: true })
    .map((p) => p.split(path.sep).join('/'))
    .filter(isPublished)
    .sort();
}

// The sidebar follows docs/README.md. Each `## Section` is a group and each
// link under it an entry, in order. A link to a directory becomes a collapsed
// group of its files. Docs the index doesn't link go in "More", and a tree
// without an index (a release from before docs/README.md) lists every file.
export function sidebar() {
  const docs = publishedDocs();
  const indexPath = path.join(docsDir, 'README.md');
  if (!fs.existsSync(indexPath)) {
    const dirs = [...new Set(docs.filter((d) => d.includes('/')).map((d) => d.split('/')[0]))];
    return [
      ...docs.filter((d) => !d.includes('/')).map(docId),
      ...(fs.existsSync(changelogPath) ? [{ label: 'Changelog', link: '/changelog/' }] : []),
      ...dirs.map((dir) => ({
        label: dir,
        collapsed: true,
        items: docs.filter((d) => d.startsWith(`${dir}/`)).map(docId),
      })),
    ];
  }

  const listed = new Set();
  const groups = readIndex(indexPath).map(({ label, entries }) => ({
    label,
    items: entries.flatMap(({ label, target }) => {
      if (target.endsWith('/')) {
        const files = docs.filter((d) => d.startsWith(target));
        files.forEach((d) => listed.add(d));
        return files.length ? [{ label, collapsed: true, items: files.map(docId) }] : [];
      }
      if (target === '../CHANGELOG.md') {
        return fs.existsSync(changelogPath) ? [{ label, link: '/changelog/' }] : [];
      }
      if (!docs.includes(target)) return [];
      listed.add(target);
      return [docId(target)];
    }),
  }));

  const rest = docs.filter((d) => !listed.has(d));
  if (rest.length) groups.push({ label: 'More', items: rest.map(docId) });
  return groups.filter((g) => g.items.length);
}

// docs/README.md as groups of links.
function readIndex(indexPath) {
  const groups = [];
  for (const line of fs.readFileSync(indexPath, 'utf8').split('\n')) {
    const heading = line.match(/^## (.+)/);
    if (heading) {
      groups.push({ label: heading[1].trim(), entries: [] });
      continue;
    }
    const link = line.match(/^- \[([^\]]+)\]\(([^)#]+)\)/);
    if (link && groups.length) groups.at(-1).entries.push({ label: link[1], target: link[2] });
  }
  return groups;
}

// The published pages of docs/README.md, for the landing page's contents.
export function docsMap() {
  const indexPath = path.join(docsDir, 'README.md');
  if (!fs.existsSync(indexPath)) return [];
  const docs = publishedDocs();
  return readIndex(indexPath)
    .map(({ label, entries }) => ({
      label,
      links: entries
        .filter(({ target }) => docs.includes(target) || (target === '../CHANGELOG.md' && fs.existsSync(changelogPath)))
        .map(({ label, target }) => ({
          label,
          href: target === '../CHANGELOG.md' ? `${base}changelog/` : `${base}${docId(target)}/`,
        })),
    }))
    .filter((g) => g.links.length);
}

// The first of several doc paths that exists in this channel's docs/, as a
// site link. Pages moved between releases, so the latest and nightly channels
// can name the same page differently.
export function docHref(...relPaths) {
  const found = relPaths.find((p) => fs.existsSync(path.join(docsDir, p))) ?? relPaths[0];
  return `${base}${docId(found)}/`;
}

// The install commands the landing page shows, read from the installation
// guide so they have one home. A command the guide lacks is left out.
export function installCommands() {
  const file = path.join(docsDir, 'guide/installation.md');
  if (!fs.existsSync(file)) return [];
  const text = fs.readFileSync(file, 'utf8');
  const script = section(text, 'Install script');
  const firstLine = (/** @type {string | undefined} */ code) => code?.split('\n').find((l) => l.trim() && !l.startsWith('#'))?.replace(/\s+#.*$/, '');
  return [
    { label: 'macOS and Linux', command: firstLine(codeBlock(script, 'bash')) },
    { label: 'Windows', command: firstLine(codeBlock(script, 'powershell')) },
    { label: 'Homebrew', command: firstLine(codeBlock(section(text, 'Homebrew'), 'bash')) },
  ].flatMap(({ label, command }) => (command ? [{ label, command }] : []));
}

// Each mode's section in the tour, with the hotkey and command its first line
// gives, such as "`Primary+Shift+Space`, or `neru hints`.".
/** @param {string[]} names */
export function modes(names) {
  const rel = 'guide/using-neru.md';
  const file = path.join(docsDir, rel);
  if (!fs.existsSync(file)) return [];
  const text = fs.readFileSync(file, 'utf8');
  return names.map((name) => {
    const codes = [...(section(text, name).trim().split('\n')[0] ?? '').matchAll(/`([^`]+)`/g)].map((m) => m[1]);
    return {
      name,
      href: `${base}${docId(rel)}/#${name.toLowerCase().replaceAll(' ', '-')}`,
      hotkey: codes.length > 1 ? codes[0] : undefined,
      command: codes.at(-1),
    };
  });
}

/** @param {string} text @param {string} heading */
function section(text, heading) {
  const start = text.indexOf(`\n## ${heading}\n`);
  if (start < 0) return '';
  const end = text.indexOf('\n## ', start + 1);
  return text.slice(start + heading.length + 5, end < 0 ? undefined : end);
}

/** @param {string} text @param {string} lang @returns {string | undefined} */
function codeBlock(text, lang) {
  return text.match(new RegExp('```' + lang + '\\n([\\s\\S]*?)```'))?.[1];
}
