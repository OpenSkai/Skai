// TEST ONLY. A small stand-in for a browser: enough of a document to run the page's own scripts in Node and to read
// what they made. It lays nothing out, draws nothing and knows no CSS. Markup from text is refused: a page that asked for it would throw.
'use strict';
const fs = require('node:fs'), path = require('node:path'), vm = require('node:vm');

const BLOCKS = new Set(['div', 'p', 'li', 'h1', 'h2', 'dt', 'pre', 'ul', 'dl', 'main', 'nav', 'section', 'aside', 'details', 'summary']);
const NEVER = ['innerHTML', 'outerHTML', 'insertAdjacentHTML'];

class Text { constructor(text) { this.textContent = text; } }

class Element {
  constructor(tag, doc) {
    Object.assign(this, { tagName: tag.toUpperCase(), doc, attributes: new Map(), children: [], listeners: new Map(), scrollTop: 0, clientHeight: 700, clientWidth: 900, offsetLeft: 600, value: '' });
    this.style = { setProperty: (k, v) => { this.style[k] = v; } };
    const names = () => (this.className || '').split(' ').filter(Boolean);
    this.classList = {
      contains: c => names().includes(c), add: c => this.classList.toggle(c, true), remove: c => this.classList.toggle(c, false),
      toggle: (c, on) => { this.className = [...names().filter(n => n !== c), ...(on ? [c] : [])].join(' '); },
    };
  }
  setAttribute(k, v) { this.attributes.set(k, String(v)); }
  getAttribute(k) { return this.attributes.has(k) ? this.attributes.get(k) : null; }
  removeAttribute(k) { this.attributes.delete(k); }
  get className() { return this.getAttribute('class') || ''; }
  set className(v) { this.setAttribute('class', v); }
  get hidden() { return this.attributes.has('hidden'); }
  set hidden(v) { if (v) this.setAttribute('hidden', ''); else this.removeAttribute('hidden'); }
  get disabled() { return this.attributes.has('disabled'); }
  set disabled(v) { if (v) this.setAttribute('disabled', ''); else this.removeAttribute('disabled'); }
  append(...nodes) { for (const n of nodes) this.children.push(typeof n === 'object' ? n : new Text(String(n))); }
  replaceChildren() { this.children = []; }
  get textContent() { return this.children.map(c => c.textContent).join(''); }
  set textContent(text) { this.children = [new Text(String(text))]; }
  addEventListener(type, f) { if (!this.listeners.has(type)) this.listeners.set(type, []); this.listeners.get(type).push(f); }
  focus() {}
  *all() { for (const c of this.children) if (c instanceof Element) { yield c; yield* c.all(); } }
  find(test) { return [...this.all()].filter(test); }
  querySelector(css) { return this.find(e => e.classList.contains(css.slice(1)))[0] || null; }
}
for (const k of NEVER) Object.defineProperty(Element.prototype, k, { get() { throw new Error(k); }, set() { throw new Error(k); } });

// The text a person would read, one block a line. Elements that are hidden, and what a closed place would show, are left out.
function read(node) {
  if (node instanceof Text) return node.textContent;
  if (node.hidden) return '';
  const inner = node.children.map(read).join('');
  return BLOCKS.has(node.tagName.toLowerCase()) ? `\n${inner}\n` : node.tagName === 'DD' ? `: ${inner}\n` : node.tagName === 'BUTTON' ? `[${inner}]` : inner;
}
const words = node => read(node).split('\n').map(l => l.replace(/\s+/g, ' ').trim()).filter(Boolean).join('\n');

// The elements that a file of markup says, for as much markup as index.html has.
function elements(html, doc) {
  const body = new Element('body', doc), open = [body];
  for (const [, close, tag, attrs, text] of html.slice(html.indexOf('<body>') + 6, html.indexOf('</body>')).matchAll(/<(\/?)([a-z0-9]+)((?:\s+[a-z-]+(?:="[^"]*")?)*)\s*>|([^<]+)/g)) {
    const at = open[open.length - 1];
    if (text !== undefined) { at.append(new Text(text)); continue; }
    if (close) { open.pop(); continue; }
    const node = new Element(tag, doc);
    for (const [, k, v] of attrs.matchAll(/([a-z-]+)(?:="([^"]*)")?/g)) node.setAttribute(k, v || '');
    at.append(node);
    if (tag !== 'input') open.push(node);
  }
  if (open.length !== 1) throw new Error('the markup of the page is not closed');
  return body;
}

// Opens the page as a browser would, on the given logs. Returns what is needed to read it and to press things.
function open(logs, hash = '') {
  const file = f => fs.readFileSync(path.join(__dirname, f), 'utf8'), html = file('index.html'), listeners = new Element('window');
  const document = { createElement: t => new Element(t, document), createElementNS: (ns, t) => new Element(t, document), createTextNode: t => new Text(t) };
  document.body = elements(html, document);
  const byId = new Map(document.body.find(e => e.getAttribute('id')).map(e => [e.getAttribute('id'), e]));
  document.getElementById = id => byId.get(id) || null;
  const context = vm.createContext({ document, location: { hash }, URLSearchParams, TextEncoder, TextDecoder, SkaiLogs: logs, addEventListener: (t, f) => listeners.addEventListener(t, f), console });
  for (const [, src] of html.matchAll(/<script src="([^"]+)">/g)) if (src !== 'logs.js') vm.runInContext(file(src), context, { filename: src });

  const fire = (node, type, more = {}) => { for (const f of node.listeners.get(type) || []) f({ target: node, preventDefault() {}, stopPropagation() {}, ...more }); };
  const page = {
    document, $: id => byId.get(id), words: id => words(byId.get(id)), wordsOf: words,
    click: node => fire(node, 'click'), fire,
    key: key => fire(listeners, 'keydown', { key, target: document.body }),
    button: (id, label) => byId.get(id).find(e => e.tagName === 'BUTTON' && e.textContent === label)[0],
    press: (id, label) => { const b = page.button(id, label); if (!b) throw new Error(`no button "${label}" in ${id}`); fire(b, 'click'); },
    tab: name => fire(byId.get('tab-' + name), 'click'),
    openFile: async (name, bytes) => { fire(byId.get('file'), 'change', { target: { files: [{ name, arrayBuffer: async () => bytes }] } }); await new Promise(r => setImmediate(r)); },
    // Every row that the list has, by moving through all of it.
    rows: () => {
      const seen = new Map(), box = byId.get('scroll'), height = parseFloat(byId.get('canvas').style.height);
      for (let at = 0; at <= height; at += 600) {
        box.scrollTop = at; fire(box, 'scroll');
        for (const r of byId.get('canvas').find(e => e.classList.contains('row'))) seen.set(r.getAttribute('id'), words(r).replace(/\n/g, ' '));
      }
      box.scrollTop = 0; fire(box, 'scroll');
      return seen;
    },
    // Presses every "Show more" and "Show all" in the panel, until there is none.
    all: () => {
      for (let left = 5000; left > 0; left--) {
        const b = byId.get('tab').find(e => e.tagName === 'BUTTON' && /^Show (more|all)/.test(e.textContent))[0];
        if (!b) return words(byId.get('tab'));
        fire(b, 'click');
      }
      throw new Error('there is always more');
    },
  };
  return page;
}

module.exports = { open, words };
