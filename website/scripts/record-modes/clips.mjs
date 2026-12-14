// The landing page's mode clips. Each records the built site in a full-screen
// Safari window at 200% zoom on a 1920x1080 display, with the toolbar hidden,
// so the page is the whole screen and the 16:9 clip shows it at the scale a
// reader sees it. Grid keys and labels follow from the screen size alone, so
// they are written out here and hold only for that display.
export const frame = { w: 1920, h: 1080 };

const feed = (key) => ['action', 'feed', '--mode', key];
const press = (at, key, keys = [key.toUpperCase()]) => ({ at, run: feed(key), keys });
const click = (at) => ({ at, run: feed('Shift+L'), keys: ['⇧', 'L'] });
const leave = (at) => ({ at, run: feed('Escape'), keys: ['Esc'] });

// Each clip: the page to open, where the pointer rests, and the steps, each a
// CLI call at a time in seconds and the keys it stands for on screen. A step
// with `label` types the hint label of the link named by `target`, one key
// every `label` seconds. A step with `repeat` runs that many times, `every`
// seconds apart, under one set of keys. Keys are capitals where Neru draws
// capital labels, and as typed where case means something, as in vim.
export const clips = {
  hints: {
    url: '/guide/getting-started/',
    park: [1500, 760],
    target: 'Recipes',
    steps: [
      { at: 1, run: ['hints'], keys: ['⌘', '⇧', 'Space'] },
      { at: 2.5, label: 0.7 },
      click(4.6),
      leave(6),
    ],
    tail: 2.2,
  },
  // Collapses the Linux group in the sidebar, its row at y 690 to 749.
  'recursive-grid': {
    url: '/guide/getting-started/',
    park: [1500, 760],
    steps: [
      { at: 1, run: ['recursive_grid'], keys: ['⌘', '⇧', 'C'] },
      press(2.4, 'f'),
      press(3.2, 'v'),
      press(4.0, 'b'),
      press(4.8, 'g'),
      click(6),
      leave(7.4),
    ],
    tail: 2.2,
  },
  // Clicks the Installation link in the first paragraph, at 576,556 163x39.
  bisect: {
    url: '/guide/getting-started/',
    park: [1500, 760],
    steps: [
      { at: 1, run: ['bisect'], keys: ['⌘', '⇧', 'B'] },
      press(2.4, 'b'),
      press(3.2, 'u'),
      press(4.0, 'y'),
      press(4.8, 'u'),
      click(6),
      leave(7.4),
    ],
    tail: 2.2,
  },
  // Opens search through cell AYB, on its button at 576,19 371x80, then the
  // middle of that cell's subgrid.
  grid: {
    url: '/guide/getting-started/',
    park: [1500, 760],
    steps: [
      { at: 1, run: ['grid'], keys: ['⌘', '⇧', 'G'] },
      press(2.4, 'a'),
      press(3.0, 'y', ['A', 'Y']),
      press(3.6, 'b', ['A', 'Y', 'B']),
      press(4.6, 'e'),
      click(5.8),
      leave(7.2),
    ],
    tail: 2.2,
  },
  scroll: {
    url: '/guide/configuring/',
    park: [1200, 700],
    steps: [
      { at: 1, run: ['scroll'], keys: ['⌘', '⇧', 'S'] },
      { ...press(2.2, 'j', ['j']), repeat: 8, every: 0.1 },
      press(3.8, 'd', ['d']),
      press(4.8, 'd', ['d']),
      { ...press(6, 'g', ['g', 'g']), repeat: 2, every: 0.15 },
      leave(7.4),
    ],
    tail: 2.2,
  },
  // Searches for "defaults" in the second paragraph, selects it and copies
  // it. Vim has no default hotkey, so the clip shows the command.
  vim: {
    url: '/guide/using-neru/',
    park: [900, 560],
    steps: [
      { at: 1, run: ['vim'], keys: ['neru vim'] },
      press(2.6, 'w', ['w']),
      press(3.2, 'w', ['w']),
      press(4.0, '/', ['/']),
      press(4.4, 'd', ['/', 'd']),
      press(4.7, 'e', ['/', 'd', 'e']),
      press(5.0, 'f', ['/', 'd', 'e', 'f']),
      press(5.6, 'Return', ['Return']),
      press(6.4, 'v', ['v']),
      press(7.0, 'e', ['v', 'e']),
      press(7.8, 'y', ['y']),
      leave(9),
    ],
    tail: 2.2,
  },
};
