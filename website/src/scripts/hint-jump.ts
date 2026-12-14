// Neru's hints mode for this site. f puts a label on every link and control
// in view, typing a label follows it, and Escape leaves. A reader can turn
// the f key off, and the Jump button still works. The labels use
// Neru's default hint characters and are all one length, so no label is the
// start of another.

const chars = 'asdfghjkl';
const targetSelector = 'a[href], button, summary, select, input, textarea, [tabindex]:not([tabindex="-1"])';

type Hint = { label: string; el: HTMLElement; tag: HTMLElement };

let hints: Hint[] = [];
let typed = '';
let layer: HTMLElement | null = null;

function labels(count: number): string[] {
  let length = 1;
  while (chars.length ** length < count) length++;
  return Array.from({ length: count }, (_, i) => {
    let label = '';
    for (let n = i, k = 0; k < length; k++, n = Math.floor(n / chars.length)) {
      label = chars[n % chars.length] + label;
    }
    return label;
  });
}

function inView(el: HTMLElement): DOMRect | null {
  if (!el.checkVisibility({ visibilityProperty: true, opacityProperty: true })) return null;
  const rect = el.getBoundingClientRect();
  if (rect.width < 1 || rect.height < 1) return null;
  if (rect.bottom < 0 || rect.right < 0 || rect.top > innerHeight || rect.left > innerWidth) return null;
  // Skip an element covered by another one, such as a link under the header.
  const x = Math.min(Math.max(rect.left + 2, 0), innerWidth - 1);
  const y = Math.min(Math.max(rect.top + rect.height / 2, 0), innerHeight - 1);
  const top = document.elementFromPoint(x, y);
  return top && (el.contains(top) || top.contains(el)) ? rect : null;
}

function show() {
  const found: { el: HTMLElement; rect: DOMRect }[] = [];
  for (const el of document.querySelectorAll<HTMLElement>(targetSelector)) {
    if (el.closest('[inert], [aria-hidden="true"]') || (el as HTMLButtonElement).disabled) continue;
    const rect = inView(el);
    if (rect) found.push({ el, rect });
  }
  if (!found.length) return;
  layer = document.createElement('div');
  layer.className = 'neru-hints';
  layer.setAttribute('aria-hidden', 'true');
  const names = labels(found.length);
  hints = found.map(({ el }, i) => {
    const tag = document.createElement('span');
    tag.className = 'neru-hint';
    layer!.append(tag);
    return { label: names[i], el, tag };
  });
  typed = '';
  render();
  document.body.append(layer);
  // Where Neru puts a label by default (hints.ui.placement = "bottom"):
  // centred on the target's centre and hanging just below it, with the
  // arrow's tip on that centre. Kept on screen.
  hints.forEach(({ tag }, i) => {
    const { rect } = found[i];
    const x = rect.left + rect.width / 2 - tag.offsetWidth / 2;
    const y = rect.top + rect.height / 2 + 3;
    tag.style.left = `${Math.min(Math.max(x, 2), innerWidth - tag.offsetWidth - 2)}px`;
    tag.style.top = `${Math.min(y, innerHeight - tag.offsetHeight - 2)}px`;
  });
  document.documentElement.dataset.hints = 'open';
  addEventListener('scroll', hide, { once: true, passive: true });
  addEventListener('resize', hide, { once: true });
  addEventListener('pointerdown', hide, { once: true });
}

function hide() {
  layer?.remove();
  layer = null;
  hints = [];
  delete document.documentElement.dataset.hints;
  removeEventListener('scroll', hide);
  removeEventListener('resize', hide);
  removeEventListener('pointerdown', hide);
}

function render() {
  for (const { label, tag } of hints) {
    const match = label.startsWith(typed);
    tag.hidden = !match;
    if (!match) continue;
    const done = document.createElement('b');
    done.textContent = label.slice(0, typed.length);
    tag.replaceChildren(done, label.slice(typed.length));
  }
}

function follow(el: HTMLElement, newTab: boolean) {
  hide();
  el.focus({ preventScroll: true });
  if (el instanceof HTMLAnchorElement && newTab) {
    window.open(el.href, '_blank', 'noopener');
  } else if (el.matches('a[href], button, summary')) {
    el.click();
  }
}

function typing(target: EventTarget | null): boolean {
  const el = target as HTMLElement | null;
  return !!el?.closest?.('input, textarea, select, [contenteditable=""], [contenteditable="true"]');
}

addEventListener('keydown', (event) => {
  if (event.defaultPrevented || event.isComposing || event.metaKey || event.ctrlKey || event.altKey) return;
  if (!layer) {
    if (event.key !== 'f' || keyOff || event.repeat || typing(event.target) || document.querySelector('dialog[open]')) return;
    event.preventDefault();
    show();
    return;
  }
  event.preventDefault();
  event.stopPropagation();
  if (event.key === 'Escape') return hide();
  if (event.key === 'Backspace') {
    typed = typed.slice(0, -1);
    return render();
  }
  const key = event.key.toLowerCase();
  if (!chars.includes(key)) return;
  const next = typed + key;
  const left = hints.filter((h) => h.label.startsWith(next));
  if (!left.length) return;
  typed = next;
  if (left.length === 1 && left[0].label === typed) return follow(left[0].el, event.shiftKey);
  render();
}, { capture: true });

// The f key's switch, kept across pages and visits where the browser allows
// storage, and for this page where it does not.
const store = 'neru-hint-key';
let keyOff = false;
try {
  keyOff = localStorage.getItem(store) === 'off';
} catch {}

function applyKey() {
  if (keyOff) document.documentElement.dataset.hintKey = 'off';
  else delete document.documentElement.dataset.hintKey;
  for (const button of document.querySelectorAll('[data-hint-jump]')) {
    if (keyOff) button.removeAttribute('aria-keyshortcuts');
    else button.setAttribute('aria-keyshortcuts', 'f');
  }
  for (const button of document.querySelectorAll('[data-hint-key-toggle]')) {
    button.textContent = keyOff ? 'Turn on the F key' : 'Turn off the F key';
  }
}

for (const button of document.querySelectorAll('[data-hint-key-toggle]')) {
  button.addEventListener('click', () => {
    keyOff = !keyOff;
    try {
      if (keyOff) localStorage.setItem(store, 'off');
      else localStorage.removeItem(store);
    } catch {}
    applyKey();
  });
}
applyKey();

// The header button does what f does.
for (const button of document.querySelectorAll<HTMLButtonElement>('[data-hint-jump]')) {
  button.addEventListener('click', (event) => {
    event.stopPropagation();
    requestAnimationFrame(show);
  });
}
