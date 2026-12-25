// Reads the text of a skai3-log-v2 file. Written from SPEC.md alone; shares no code with Skai.
// Pure: the same text always gives the same result. It never runs a function and never
// repairs a line: what is damaged, missing or contradictory is listed in `problems`.
(function (root) {
'use strict';

const K = new Uint32Array(64), H0 = new Uint32Array(8);
{ // SHA-256's constants are the first bits of the roots of the primes.
  const frac = x => ((x - Math.floor(x)) * 4294967296) >>> 0;
  let i = 0;
  for (let p = 2; i < 64; p++) {
    let prime = true;
    for (let d = 2; d * d <= p; d++) if (p % d === 0) { prime = false; break; }
    if (!prime) continue;
    if (i < 8) H0[i] = frac(Math.pow(p, 1 / 2));
    K[i++] = frac(Math.pow(p, 1 / 3));
  }
}

function sha256(text) {
  const src = typeof text === 'string' ? new TextEncoder().encode(text) : text;
  const len = src.length, size = ((len + 8 >> 6) + 1) << 6;
  const b = new Uint8Array(size);
  b.set(src);
  b[len] = 0x80;
  const view = new DataView(b.buffer);
  view.setUint32(size - 8, Math.floor(len / 0x20000000));
  view.setUint32(size - 4, (len << 3) >>> 0);
  const h = Uint32Array.from(H0), w = new Uint32Array(64);
  for (let at = 0; at < size; at += 64) {
    for (let i = 0; i < 16; i++) w[i] = view.getUint32(at + i * 4);
    for (let i = 16; i < 64; i++) {
      const p = w[i - 15], q = w[i - 2];
      const s0 = (p >>> 7 | p << 25) ^ (p >>> 18 | p << 14) ^ (p >>> 3);
      const s1 = (q >>> 17 | q << 15) ^ (q >>> 19 | q << 13) ^ (q >>> 10);
      w[i] = w[i - 16] + s0 + w[i - 7] + s1;
    }
    let [a, bb, c, d, e, f, g, hh] = h;
    for (let i = 0; i < 64; i++) {
      const s1 = (e >>> 6 | e << 26) ^ (e >>> 11 | e << 21) ^ (e >>> 25 | e << 7);
      const t1 = (hh + s1 + ((e & f) ^ (~e & g)) + K[i] + w[i]) | 0;
      const s0 = (a >>> 2 | a << 30) ^ (a >>> 13 | a << 19) ^ (a >>> 22 | a << 10);
      const t2 = (s0 + ((a & bb) ^ (a & c) ^ (bb & c))) | 0;
      hh = g; g = f; f = e; e = (d + t1) | 0; d = c; c = bb; bb = a; a = (t1 + t2) | 0;
    }
    h[0] += a; h[1] += bb; h[2] += c; h[3] += d; h[4] += e; h[5] += f; h[6] += g; h[7] += hh;
  }
  let out = '';
  for (const x of h) out += x.toString(16).padStart(8, '0');
  return out;
}

const lone = /\p{Surrogate}/u;

// RFC 8785. Throws on what has no canonical form.
function canonical(v) {
  if (v === null || v === true || v === false) return String(v);
  if (typeof v === 'number') {
    if (!Number.isFinite(v)) throw new Error('a number that is not a finite binary64');
    return JSON.stringify(v); // writes -0 as 0
  }
  if (typeof v === 'string') {
    if (lone.test(v)) throw new Error('text that is not valid Unicode');
    return JSON.stringify(v);
  }
  if (Array.isArray(v)) return '[' + v.map(canonical).join(',') + ']';
  if (typeof v === 'object') {
    return '{' + Object.keys(v).sort().map(k => canonical(k) + ':' + canonical(v[k])).join(',') + '}';
  }
  throw new Error('not JSON');
}

const nameOf = h => 'h/' + sha256(canonical({ value: h.value, parts: h.parts }));

const isObject = v => v !== null && typeof v === 'object' && !Array.isArray(v);
const isCount = v => Number.isSafeInteger(v) && v > 0;
const has = (o, k) => Object.prototype.hasOwnProperty.call(o, k);

// → { version, header, entries, handles, crossings, byN, positions, lastN, problems, torn, unplaced }
//   version is 1 for a log of version 1, of which nothing else is read, and else 2.
//   crossing: { n, f, x, z|null, after|null, id|null, session|null, delivery|null, base|null,
//               seq, line, form: 'whole'|'started', outN|null, outSeq|null, outLine|null, raw, rawOut|null }
//   A started crossing with outN null has no output recorded, and stays that way.
//   unplaced has what an intact line holds and the graph cannot, as it was written.
function parse(text) {
  const out = {
    version: 2, header: null, entries: [], handles: new Map(), crossings: [], byN: new Map(),
    positions: new Map(), // n → the crossing it belongs to, for n of outputs too
    lastN: 0, problems: [], torn: null, unplaced: [],
  };
  const problem = (kind, line, message, more) => out.problems.push({ kind, line, message, ...more });

  if (/^skai3-log-v1\r?(\n|$)/.test(text)) return Object.assign(out, { version: 1, header: 'skai3-log-v1' });

  const lines = text.split('\n');
  const tail = lines.pop();
  if (tail !== '') {
    out.torn = { line: lines.length + 1, text: tail };
    problem('torn', lines.length + 1,
      'The last line has no newline: it was being written. Nothing in it is shown as recorded.', { text: tail });
  }
  if (!lines.length) {
    problem('damaged', 1, text === '' ? 'The file is empty.' : 'There is no complete header line.');
    return out;
  }
  out.header = lines[0];
  if (lines[0] !== 'skai3-log-v2') {
    problem('damaged', 1, 'The first line is not skai3-log-v2. The rest is read as if it were.', { text: lines[0] });
  }

  let seq = 0, n = 0;
  for (let i = 1; i < lines.length; i++) {
    const line = i + 1, raw = lines[i];
    const m = /^([0-9a-f]{64}) ([\s\S]*)$/.exec(raw);
    if (!m) {
      problem('damaged', line, 'The line is not a checksum, a space and a body. Nothing in it is shown as recorded.', { text: raw });
      continue;
    }
    const sum = sha256(m[2]);
    if (sum !== m[1]) {
      problem('damaged', line,
        `The checksum does not match: the line says ${m[1].slice(0, 12)}…, its body gives ${sum.slice(0, 12)}…. Nothing in it is shown as recorded.`, { text: raw });
      continue;
    }
    let body, form;
    try {
      body = JSON.parse(m[2]);
      form = canonical(body);
    } catch (e) {
      problem('damaged', line, `The checksum matches, but the body cannot be read: ${e.message}.`, { text: raw });
      continue;
    }
    if (!isObject(body) || !isCount(body.seq) || !Array.isArray(body.handles) || !Array.isArray(body.crossings)) {
      problem('damaged', line, 'The checksum matches, but the body is not an entry with seq, handles and crossings.', { text: raw });
      continue;
    }
    if (form !== m[2]) problem('broken', line, 'The body is not canonical JSON.');
    for (const k of Object.keys(body)) {
      if (!['seq', 'handles', 'crossings'].includes(k)) problem('broken', line, `The entry has a field the format does not name: ${JSON.stringify(k)}.`);
    }
    if (body.seq !== seq + 1) {
      problem('broken', line, body.seq > seq + 1
        ? `Entry ${body.seq} follows entry ${seq}: ${body.seq - seq - 1} missing between them.`
        : `Entry ${body.seq} follows entry ${seq}.`);
    }
    seq = body.seq;
    const entry = { line, seq, handles: [], crossings: [], bytes: raw.length + 1 };
    out.entries.push(entry);

    for (const [at, h] of body.handles.entries()) {
      if (!isObject(h) || !has(h, 'value') || !Array.isArray(h.parts) || h.parts.some(p => typeof p !== 'string')
        || Object.keys(h).length !== 2) {
        problem('broken', line, `Handle ${at + 1} of entry ${seq} is not a value and parts. It is left out.`, { text: JSON.stringify(h) });
        continue;
      }
      const name = nameOf(h);
      for (const p of h.parts) {
        if (!out.handles.has(p)) problem('broken', line, `${short(name)} names a part not recorded before it: ${short(p)}.`, { handle: name });
      }
      if (out.handles.has(name)) {
        problem('broken', line, `${short(name)} is written in full a second time.`, { handle: name });
        continue;
      }
      out.handles.set(name, { name, value: h.value, parts: h.parts, seq, line });
      entry.handles.push(name);
    }

    for (const c of body.crossings) {
      const bad = badCrossing(c);
      if (bad) {
        problem('broken', line, `A crossing of entry ${seq} is not one of the three forms: ${bad}. It is not in the graph.`, { text: JSON.stringify(c) });
        out.unplaced.push({ line, seq, raw: c, why: bad });
        continue;
      }
      if (c.n !== n + 1) {
        problem('broken', line, c.n > n + 1
          ? `Crossing ${c.n} follows ${n}: ${c.n - n - 1} missing between them.`
          : `Crossing ${c.n} follows ${n}.`, { n: c.n });
      }
      n = c.n;
      if (out.positions.has(c.n)) {
        problem('broken', line, `The number ${c.n} is used twice. The second is not in the graph.`, { text: JSON.stringify(c), n: c.n });
        out.unplaced.push({ line, seq, raw: c, why: 'its number is taken' });
        continue;
      }
      for (const k of ['f', 'x', 'z']) {
        if (has(c, k) && !out.handles.has(c[k])) {
          problem('broken', line, `Crossing ${c.n} names ${k} = ${short(c[k])}, which this log does not hold.`, { n: c.n, handle: c[k] });
        }
      }
      out.lastN = Math.max(out.lastN, c.n);
      entry.crossings.push(c.n);
      if (has(c, 'of')) {
        const start = out.byN.get(c.of);
        const why = !start ? `crossing ${c.of} is not in this log`
          : start.form !== 'started' ? `crossing ${c.of} already came with its output`
          : start.outN !== null ? `crossing ${c.of} already has the output at ${start.outN}` : null;
        if (why) {
          problem('broken', line, `${c.n} is an output of crossing ${c.of}, but ${why}. It is not in the graph.`, { text: JSON.stringify(c), n: c.n });
          out.unplaced.push({ line, seq, raw: c, why });
          continue;
        }
        Object.assign(start, { z: c.z, outN: c.n, outSeq: seq, outLine: line, rawOut: c });
        out.positions.set(c.n, start);
        continue;
      }
      if (has(c, 'after') && !out.byN.has(c.after)) {
        problem('broken', line, `Crossing ${c.n} says it follows from ${c.after}, which is not a crossing recorded before it.`, { n: c.n });
      }
      const whole = has(c, 'z'), field = k => has(c, k) ? c[k] : null;
      const crossing = {
        n: c.n, f: c.f, x: c.x, z: field('z'), after: field('after'), id: field('id'),
        session: field('session'), delivery: field('delivery'), base: field('base'),
        seq, line, form: whole ? 'whole' : 'started',
        outN: whole ? c.n : null, outSeq: whole ? seq : null, outLine: whole ? line : null,
        raw: c, rawOut: null,
      };
      out.crossings.push(crossing);
      out.byN.set(c.n, crossing);
      out.positions.set(c.n, crossing);
    }
  }
  out.problems.sort((a, b) => a.line - b.line);
  return out;
}

const FORMS = {
  whole: ['n', 'f', 'x', 'z', 'after', 'id', 'session', 'delivery', 'base'],
  started: ['n', 'f', 'x', 'after', 'session'],
  output: ['n', 'of', 'z'],
};

function badCrossing(c) {
  if (!isObject(c)) return 'not an object';
  if (!isCount(c.n)) return 'n is not a whole number above 0';
  const form = has(c, 'of') ? 'output' : has(c, 'z') ? 'whole' : 'started';
  for (const k of Object.keys(c)) if (!FORMS[form].includes(k)) return `it has ${JSON.stringify(k)}${form === 'started' ? ' and no output' : ''}`;
  for (const k of form === 'output' ? ['z'] : ['f', 'x']) if (typeof c[k] !== 'string') return `${k} is not a name`;
  if (form === 'whole' && typeof c.z !== 'string') return 'z is not a name';
  for (const k of ['of', 'after', 'delivery', 'base']) if (has(c, k) && !isCount(c[k])) return `${k} is not the number of a crossing`;
  for (const k of ['id', 'session']) if (has(c, k) && typeof c[k] !== 'string') return `${k} is not text`;
  return null;
}

const short = name => /^h\/[0-9a-f]{64}$/.test(name) ? name.slice(2, 10) : JSON.stringify(name).slice(0, 40);

const api = { sha256, canonical, nameOf, parse, short };
if (typeof module !== 'undefined' && module.exports) module.exports = api;
else root.SkaiLog = api;
})(typeof globalThis !== 'undefined' ? globalThis : this);
