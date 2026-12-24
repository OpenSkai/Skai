import { writeFileSync } from 'node:fs';
import { Sup, H, name, canon, sha, canvas, mark, NOTHING } from './model.mjs';
const out = []; const emit = (c, f, input, output, spec) => { out.push(canon({ case: c, function: f, input, output, spec })); console.log(c.padEnd(26), canon(output).slice(0, 420)); };
const mk = (o = {}) => new Sup({ cores: { canvas, ...(o.cores || {}) }, ...o, cores: { canvas, ...(o.cores || {}) } });
let k = 0;
const go = (s, by, made, frame, core = 'canvas') => s.act({ id: 'r' + ++k, by, core, frame: frame || s.look({ by, core }).state, made: { value: made.value ?? made, parts: made.parts || [] } });
const pl = (s, core = 'canvas') => s.look({ by: 'viewer', core }).places.map(([p, h]) => [p, h.slice(0, 8)]);
const A = name(H(mark(1).value)), nul = name(NOTHING);

{ // undo of own act removes another's later decision
  const s = mk(); const steps = [];
  const d = (who, m) => { const r = go(s, who, m); steps.push([who, m.value ?? m, r.done, pl(s)]); };
  d('H', mark(1)); d('AI', { value: { erase: [s.look({ by: 'AI', core: 'canvas' }).places[0][0]] }, parts: [A] });
  const p = s.look({ by: 'AI', core: 'canvas' }); const e = s.x.filter(c => c.id).at(-1).n;
  d('AI', { undo: e }); d('H', { value: { erase: [steps[0][3][0][0]] }, parts: [A] }); d('AI', { undo: e });
  emit('undo-again-undoes-other', 'canvas', steps.map(x => x.slice(0, 2)), steps.map(x => x.slice(2)), 'For an undo, a place that act changed does not hold what the act left there');
}
{ // whole history handed out in look through a crafted wrong part
  const res = [];
  for (const N of [10, 100, 400]) { const s = mk(); for (let i = 0; i < N; i++) go(s, 'H', mark(i)); const L = s.look({ by: 'AI', core: 'canvas' }); const b = canon(L).length; const r = go(s, 'AI', { value: { erase: [L.places[0][0]] }, parts: [L.state] }, L.state); const M = s.look({ by: 'H', core: 'canvas' }); res.push({ strokes: N, erase: r.done, handlesBefore: Object.keys(L.handles).length, handlesAfter: Object.keys(M.handles).length, bytesBefore: b, bytesAfter: canon(M).length }); }
  emit('lost-drags-history', 'look', 'N strokes, then AI erases stroke 1 naming its own frame as the part', res, '`handles` has the contents and everything under them');
}
{ // frame the actor was only given the name of
  const s = mk(); const h0 = s.look({ by: 'H', core: 'canvas' }); go(s, 'AI', mark(7)); const r = go(s, 'H', mark(1), h0.state); const r2 = go(s, 'H', mark(2), r.state);
  const seen = [...Sup.fold(q => s.h.get(q), r.state)].map(([p]) => p);
  emit('frame-never-shown', 'act', ['H looks (empty)', 'AI draws', 'H draws from the empty state', 'H draws from the answer\'s state'], { accepted: r2.done, placesInThatFrame: seen, placesInAnyLookByH: h0.places.map(p => p[0]) }, 'act needs a frame that this actor was shown: by a look, or as the state of its own earlier act');
}
{ // after reopening, nothing tells an actor what to undo or who lost
  const s = mk(); go(s, 'H', mark(1)); const L = s.look({ by: 'H', core: 'canvas' }); go(s, 'H', { value: { erase: [L.places[0][0]] }, parts: [A] });
  const t = s.restart(); const M = t.look({ by: 'H', core: 'canvas' });
  emit('reopen-undo-erase', 'look', ['H draws', 'H erases it', 'close, open', 'H looks'], M, 'look answer: places, handles; {"undo": n}');
  const u = mk(); go(u, 'H', mark(1)); const F = u.look({ by: 'H', core: 'canvas' }).state; u.look({ by: 'AI', core: 'canvas' }); const p = Object.keys(u.h.get(F).value.put)[0];
  go(u, 'H', { value: { erase: [p] }, parts: [A] }, F); go(u, 'AI', { value: { erase: [p] }, parts: [A] }, F);
  const V = u.restart().look({ by: 'AI', core: 'canvas' }); emit('whose-loss', 'look', ['H draws', 'both erase it', 'restart', 'AI looks'], { places: V.places, handles: V.handles, containsAnyActorName: /"AI"|"H"/.test(canon(V)) }, 'so the actor sees it in every later state');
}
{ // `*` in done
  const s = mk(); const F = s.look({ by: 'H', core: 'canvas' }).state; const a = go(s, 'H', mark(1), F), b = go(s, 'H', mark(1), F);
  const cs = s.x.filter(c => s.h.get(c.f)?.value.core); emit('landed-star', 'canvas', 'same stroke twice from one frame', { answers: [a.done, b.done], sameCrossing: cs[0].x === cs[1].x && cs[0].z === cs[1].z, acts: [a.act, b.act] }, 'Nothing in it says what `n` or which request this is / {"landed": place}');
}
{ // same input, output valid at one n and not at another
  const odd = { source: 'odd', run: () => H({ done: 1, put: { '*': 0, '17': 1 } }, [{ value: 'star' }, { value: 'seventeen' }]) };
  const r = []; for (const target of [16, 17]) { const s = mk({ cores: { odd } }); const F = s.look({ by: 'a', core: 'odd' }).state; while (s.n < target - 1) s.look({ by: 'a', core: 'odd' }); const o = go(s, 'a', {}, F, 'odd'); const c = s.x.find(c => s.h.get(c.f)?.value.core); r.push({ act: o.act, x: c.x.slice(0, 10), z: c.z.slice(0, 10), keysReturned: 2, placesFilled: s.look({ by: 'a', core: 'odd' }).places.map(([p, h]) => [p, s.h.get(h).value]) }); }
  emit('star-meets-17', 'put', 'core puts "*" and "17"; acts 16 and 17', r, 'In the name of a place, `*` stands for the act\'s `n`');
  const p99 = 'k'.repeat(99) + '*'; emit('star-length', 'place name', { name: '99 k and *' }, [9, 10].map(n => ({ n, length: p99.replaceAll('*', n).length })), 'place names are any text of 1 to 100 characters');
}
{ // future act number
  const sq = { source: 'sq', run: inp => H({ done: 1, put: inp.parts[3].value.at ? { [inp.parts[3].value.at]: 0 } : { '*': 0 } }, [inp.parts[3].handle]) };
  const s = mk({ cores: { sq } }); const F = s.look({ by: 'a', core: 'sq' }).state; s.look({ by: 'b', core: 'sq' }); const a = go(s, 'a', { at: '6', from: 'a' }, F, 'sq'); const b = go(s, 'b', { from: 'b' }, F, 'sq');
  emit('future-number', 'put', ['a puts "6" at act ' + a.act, 'b puts "*"'], { b, places: s.look({ by: 'a', core: 'sq' }).places.map(([p, h]) => [p, s.h.get(h).value]) }, '`*` stands for the act\'s `n`');
}
{ // 100 asks
  const ever = { source: 'ever', run: () => H({ ask: 'read' }, [{ value: 1 }, { value: { read: ['a'] } }]) };
  const s = mk({ cores: { ever } }); const r = go(s, 'a', {}, null, 'ever'); const last = s.x.at(-1);
  emit('hundred-asks', 'reply from log', 'a core that always asks', { reply: r, lastCrossing: { f: s.h.get(last.f).value, z: s.h.get(last.z).value }, asksWithAnOutput: s.x.filter(c => s.h.get(c.f).value.supervisor === 'read').length, open: s.x.filter(c => !c.z).length }, 'After 100 asks the action ends as if the core had failed');
}
{ // wrong output replaced
  const bad = { source: 'bad', run: () => H({ done: 'I moved it', put: { '*': 3 } }, [{ value: 'the work' }]) };
  const s = mk({ cores: { bad } }); go(s, 'a', {}, null, 'bad'); emit('bad-output-gone', 'bad', 'core returns done with put index 3 of 1 part', { recorded: s.h.get(s.x.at(-1).z), logHasTheWork: s.disk.lines.join('').includes('the work') }, 'A core that ... returns anything else has made {"failed": why}');
}
{ // lost look
  const s = mk(); const L = s.look({ by: 'H', core: 'canvas' }); const t = s.restart({ lose: true }); const before = t.disk.lines.length; const r = t.act({ id: 'z', by: 'H', core: 'canvas', frame: L.state, made: mark(1) });
  emit('lost-look', 'act', ['H looks', 'kill, unsynced lost', 'H acts from what it saw'], { answer: r, linesAdded: t.disk.lines.length - before, logMentionsH: t.disk.lines.join('').includes('"H"') }, 'It is not synced by itself / act needs a frame that this actor was shown / nothing is recorded');
}
{ // look before sync leaks
  const s = mk(); const F = s.look({ by: 'H', core: 'canvas' }).state; s.act({ id: 'q', by: 'H', core: 'canvas', frame: F, made: mark(1) }, { noSync: true }); const B = s.look({ by: 'B', core: 'canvas' }); const t = s.restart({ lose: true }); const L = t.look({ by: 'C', core: 'canvas' });
  const first = B.places[0]; let r; do r = go(t, 'C', mark(9), L.state); while (r.act < +first[0] && r.act < 9);
  emit('look-before-sync', 'look', ['H acts, written not synced', 'B looks', 'kill, unsynced lost', 'C draws'], { bWasShown: first, afterwards: t.look({ by: 'B', core: 'canvas' }).places, bFrameKnown: t.h.has(B.state) }, 'An act is not answered before that sync (a look is not mentioned)');
}
const cmdcore = { source: 'cmd', run: inp => { const [m, f, x, z] = inp.parts; return m.value === null ? H({ ask: 'mail' }, [{ value: 'sent' }, { value: 'hello' }]) : H({ done: 'ok', put: { '*': 0 } }, [z.handle]); } };
const cm = () => mk({ cores: { cmd: cmdcore }, grants: [{ actor: 'a', name: 'mail', command: ['/m'] }], commands: { mail: () => H({ exit: 0, output: 'x' }) } });
{ // damage to the last line after a command ran
  const s = cm(); const F = s.look({ by: 'a', core: 'cmd' }).state; s.act({ id: 'c1', by: 'a', core: 'cmd', frame: F, made: { value: 1 } }, { crash: 'ran' }); const ran1 = s.ran.slice();
  const L = s.disk.lines; L[L.length - 1] = L.at(-1).slice(0, -2) + '~}'; const t = s.restart(); const F2 = t.look({ by: 'a', core: 'cmd' }).state; const r = t.act({ id: 'c1', by: 'a', core: 'cmd', frame: F2, made: { value: 1 } });
  emit('cut-start-runs-twice', 'open', ['act, start synced, command ran', 'kill', 'one byte of last line damaged', 'open', 'retry same id'], { ranBefore: ran1, stderr: t.stderr, retry: r, ranAgain: t.ran, logMentionsCut: t.disk.lines.join('').includes('cut') }, 'A bad tail that nothing proves was synced is cut off / 6. ... or runs again for the same crossing');
  const u = mk(); const G = u.look({ by: 'H', core: 'canvas' }).state; const o = go(u, 'H', mark(1), G); u.disk.lines[1] = u.disk.lines[1].slice(0, -2) + '~}'; const v = u.restart(); const w = go(v, 'H', mark(2), G);
  emit('cut-answered-act', 'open', ['act answered', 'last line damaged', 'open', 'another act'], { first: o, afterwards: w, sameNumber: o.act === w.act, stderr: v.stderr }, 'A bad tail that nothing proves was synced is cut off');
}
{ // stale read before command, blind put
  const w = { source: 'w', run: inp => { const [m, f, x, z] = inp.parts; if (m.value === null && z.value.set) return H({ done: 1, put: { k: 0 } }, [z.handle]); if (m.value === null) return H({ ask: 'read' }, [{ value: 'r' }, { value: { read: ['k'] } }]); if (m.value === 'r') return H({ ask: 'mail' }, [{ value: 'c' }, { value: 1 }]); return H({ done: 'k was free', put: { k: 0 } }, [{ value: 'by the slow one' }]); } };
  const s = mk({ cores: { w }, grants: [{ actor: 'a', name: 'mail', command: ['/m'] }], commands: { mail: () => H({ exit: 0 }) } }); const F = s.look({ by: 'a', core: 'w' }).state; s.look({ by: 'b', core: 'w' }); const bg = [];
  s.act({ id: 'slow', by: 'a', core: 'w', frame: F, made: { value: 'go' } }, { background: bg }); const retry = s.act({ id: 'slow', by: 'a', core: 'w', frame: F, made: { value: 'go' } }); const b = go(s, 'b', { set: 'by b' }, F, 'w'); bg[0]();
  emit('stale-read-put', 'put', ['a: read k (empty), command starts', 'retry', 'b puts k', 'command ends, a puts k'], { retry, b: b.done, end: s.look({ by: 'b', core: 'w' }).places.map(([p, h]) => [p, s.h.get(h).value]), verify: s.verify() }, 'what the core read before is only known to have been true then');
}
{ // verify passes a log whose crossings do not follow from each other
  const s = mk(); const F = s.look({ by: 'H', core: 'canvas' }).state; go(s, 'H', mark(1), F); go(s, 'AI', mark(2));
  // forge: a third act whose put starts from the FIRST state, and a step told of an output that never happened
  s.begin(); const f = s.rec(H({ actor: 'H' })), z = s.rec(H(mark(3).value)), other = s.rec(H(mark(4).value)); const n = s.cross({ f, x: F, z, id: 'forged' });
  const cf = name(H({ core: 'canvas', source: 'canvas' })); const x = s.rec(H('step', [nul, f, F, other])); const oz = s.step(s.h.get(cf), x); const st = s.cross({ f: cf, x, z: oz, after: n });
  const px = s.rec(H({ act: n, by: 'H' }, [F, oz])); s.cross({ f: s.rec(H({ supervisor: 'put' })), x: px, z: s.rec(Sup.fns(q => s.h.get(q)).put(s.h.get(px))), after: st }); s.write();
  const t = s.restart(); emit('verify-passes-forgery', 'verify', 'act made mark 3; step told of mark 4; put from the first state', { verify: t.verify(), actMade: 3, places: t.look({ by: 'H', core: 'canvas' }).places.map(([p, h]) => [p, t.h.get(h).value.points[0][0]]) }, '`skai3 verify LOG` runs every core and every read, change, put and look crossing again');
}
{ // two honest layouts of a state / read result
  const S = 'h/' + '0'.repeat(64); const v1 = H({ act: 9, by: 'H', put: { 1: [1, null], 2: [2, null] } }, [S, A, A]), v2 = H({ act: 9, by: 'H', put: { 1: [1, null], 2: [1, null] } }, [S, A]);
  emit('state-layout', 'put', 'act 9 empties places 1 and 2, both holding A', [{ parts: 'one per use', name: name(v1) }, { parts: 'one per handle', name: name(v2) }], '`was` and `now` are indexes into that handle\'s own `parts` / the state before, then the contents');
  emit('lost-words', 'canvas', 'the same lost erase of an empty place', [H({ lost: 'changed' }, [A]), H({ lost: 'changed' }, [A, nul]), H({ lost: 'place 1 is empty' }, [A])].map(name), '{"lost": why},"parts":[what the actor made, what is there now…]');
}
{ // equal looking states differ
  const s = mk(); const a = go(s, 'H', mark(1)); const b = go(s, 'H', { undo: a.act }); const c = go(s, 'H', { undo: b.act }); emit('same-paper-new-state', 'put', ['draw', 'undo', 'undo the undo'], { sameName: a.state === c.state, places: [a.state, c.state].map(q => [...Sup.fold(z => s.h.get(z), q)].filter(p => p[1])) }, 'A handle has no owner and no history');
}
{ // numbers & text
  const T = ['-0', '9007199254740993', '1e21', '1E400', '1.0', '"\\ud800"', '{"\\ue000":1,"\\ud83d\\ude00":2}'].map(t => { let v = JSON.parse(t); return [t, canon(v)]; });
  emit('js-numbers', 'canonical', T.map(x => x[0]), T.map(x => x[1]), 'RFC 8785 ... numbers and strings written as JSON.stringify does'); 
  const st = JSON.parse('{"points":[[-0,0],[1,1]],"color":"#000000","size":1}'); emit('minus-zero', 'canonical', '[-0,0]', { sentIsMinusZero: Object.is(st.points[0][0], -0), backIsMinusZero: Object.is(JSON.parse(canon(st)).points[0][0], -0) }, '1. ... the same place, handle and numbers, bit for bit');
  emit('hundred-characters', 'length', '51 emoji', { utf16: '😀'.repeat(51).length, codePoints: 51 }, 'any text of 1 to 100 characters');
}
{ // size of a stroke, and looks
  const s = mk(); const big = i => ({ value: { points: Array.from({ length: 60 }, (_, j) => [100 + i % 7 + j * 1.25, 200.5 + j]), color: '#2159b3', size: 4 } }); const at = {}; for (let i = 1; i <= 2000; i++) { const F = s.look({ by: 'H', core: 'canvas' }).state; const b = s.bytes(); s.act({ id: 'u' + i, by: 'H', core: 'canvas', frame: F, made: big(i) }); if ([10, 2000].includes(i)) { const b2 = s.bytes(); s.look({ by: 'H', core: 'canvas' }); at[i] = { act: b2 - b, look: s.bytes() - b2 }; } if (i > 10 && i < 1990) s.x.length > 60 && s.x.splice(0, s.x.length - 60); }
  emit('stroke-size', 'write', '60-point strokes', at, '7. What one stroke saves grows with the canvas or with history');
}
{ // situations on the canvas, all at once, then random acts
  const s = mk(); const ids = []; for (const i of [1, 2, 3]) ids.push(go(s, 'H', mark(i)).act); const u = go(s, 'H', { undo: ids[2] }).act, v = go(s, 'H', { undo: ids[1] }).act; go(s, 'H', { undo: v }); go(s, 'H', { undo: u }); const ai = go(s, 'AI', { undo: ids[0] });
  emit('situation-7', 'canvas', 'draw x3, undo x2, undo both undos; AI undoes one', { places: pl(s).map(p => +p[0]), ids, ai: ai.done }, 'Situation 7');
  const c1 = go(s, 'AI', { value: { combine: ids.map(String), as: { letter: 'h' } }, parts: [1, 2, 3].map(i => name(H(mark(i).value))) }); const h = go(s, 'H', { undo: ids[0] }), c2 = go(s, 'AI', { undo: c1.act }), c3 = go(s, 'AI', { undo: c2.act }), c4 = go(s, 'H', { undo: c1.act }), c5 = go(s, 'AI', { undo: c3.act });
  emit('combine-undo-undo', 'canvas', 'AI combines H\'s three; H undoes its draw; AI undoes, redoes; H undoes the combine; AI undoes the redo', { d: [c1, h, c2, c3, c4, c5].map(r => r.done), places: pl(s).map(p => p[0]) }, 'put back exactly what each place that act changed held before it');
}
{
  let seed = 7; const rnd = n => (seed = (seed * 1103515245 + 12345) & 0x7fffffff, (seed >> 8) % n); const tot = { acts: 0, landed: 0, lost: 0, refused: 0, undone: 0, undoRevertedAnother: 0, raceRuleBroken: 0, restartDiffers: 0, verifyDiffers: 0, replyDiffers: 0 };
  for (let run = 0; run < 60; run++) {
    let s = mk(); const who = ['H', 'AI', 'C'], last = {}, frames = {}, replies = []; let acts = [];
    for (let i = 0; i < 60; i++) {
      const by = who[rnd(3)]; if (!frames[by] || rnd(3)) frames[by] = s.look({ by, core: 'canvas' }); const L = frames[by]; let made = mark(rnd(4)); const t = rnd(6);
      if (t === 1 || t === 2) { const c = L.places.filter(p => !p[0].startsWith('lost')).filter(() => rnd(2)).slice(0, 3); if (c.length) made = { value: t === 1 ? { erase: c.map(p => p[0]) } : { combine: c.map(p => p[0]), as: 1 }, parts: c.map(p => p[1]) }; }
      if (t >= 3 && acts.length) made = { undo: acts[rnd(acts.length)] };
      const before = Sup.fold(q => s.h.get(q), s.now('canvas')); const id = 'g' + run + '-' + i; const rq = { id, by, core: 'canvas', frame: L.state, made: { value: made.value ?? made, parts: made.parts || [] } }; const r = s.act(rq); acts.push(r.act); replies.push([rq, canon(r)]); tot.acts++;
      const kind = Object.keys(r.done)[0]; tot[{ landed: 'landed', erased: 'landed', undone: 'undone', lost: 'lost', refused: 'refused' }[kind]]++;
      const ps = rq.made.value.erase || rq.made.value.combine; if (ps) { const holds = ps.every((p, j) => before.get(p) === rq.made.parts[j]); if (holds !== (kind !== 'lost')) tot.raceRuleBroken++; }
      if (r.state) for (const p of Object.keys(s.h.get(r.state).value.put)) { if (kind === 'undone' && last[p] && last[p] !== by) tot.undoRevertedAnother++; last[p] = by; }
      if (!rnd(15)) { const t2 = s.restart({ lose: !!rnd(2) }); if (t2.state.canvas !== s.state.canvas) tot.restartDiffers++; for (const [q, a] of replies) if (canon(t2.act(q)) !== a) tot.replyDiffers++; s = t2; frames.H = frames.AI = frames.C = null; }
    }
    if (s.verify().differ.length) tot.verifyDiffers++;
  }
  emit('random', 'canvas', '60 logs of 60 acts by three actors, old frames, restarts, all retries', tot, 'Situation 18 and "it is wrong if" 2, 5');
}
{ // command and retry at each stage
  const r = {}; for (const crash of ['started-not-run', 'ran']) { const s = cm(); const F = s.look({ by: 'a', core: 'cmd' }).state; const q = { id: 'c', by: 'a', core: 'cmd', frame: F, made: { value: 1 } }; s.act(q, { crash }); const t = s.restart({ lose: true }); r[crash] = { retry: t.act(q), ranAfter: t.ran, log: sha(t.disk.lines.join('\n').slice(0)) }; }
  emit('started-or-not', 'log', 'kill after start synced: before the command ran / after it ran', { ...r, logsIdentical: r['started-not-run'].log === r.ran.log }, 'Whether its command ran is unknown');
  const s = cm(); const F = s.look({ by: 'a', core: 'cmd' }).state; const ok = go(s, 'a', {}, F, 'cmd'); s.look({ by: 'b', core: 'cmd' }); const no = go(s, "b", {}, null, "cmd"); const f = s.x.map(c => s.h.get(c.f || 'x')?.value.supervisor).filter(z => z === 'authority');
  emit('authority-allowed', 'log', 'a is granted mail, b is not; both ask', { ok, no, authorityCrossings: f.length, logTellsWhoWasGranted: s.disk.lines.join('').includes('grant ') }, 'anything else ... R(authority, …) {"denied": why}');
}
writeFileSync(new URL('./runs.jsonl', import.meta.url), out.join('\n') + '\n');
