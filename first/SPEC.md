# One stroke, first contract

Keep static value + ordered parts (v8), one apply path (v9 supervisor.apply), v5 atomic save including reply (v4 SEAMS §1), v6 colocated reductions, v8 TestSituation1RaceForOneThing's observable loser and TestSituation2OldFrameElsewhere's independence. Keep SKAI-STATE's creation snapshot, explicit dependencies, versioned functions, external observations and runtime authority. Change its arrival barrier to group the observation with pure work and disposition. No receipt until sync. Drop its mount/process tree and SKAI-IMPLEMENTATION routing contest for one bound local client. Drop v7 mass (view_test and SEAMS), v8 relative attachment (combine undo changes geometry), prototype replay by recomputation (loop.js land/replay) and v9 lazy results. Keep absolute world doubles and style on the durable Studio gesture to reproduce layers.js. No universal clock, observer theory, prediction, automated attention, acceleration or speculation. Hypotheses to measure are constant append cost and responsive preview.

## Go 1.24 module first, root package first
Trusted host binds actor names and versioned definitions, no network. One writer per path. Export these names and signatures.

    type H string // immutable JSON tree {"value":...,"parts":[nested handles...]} parts optional
    func New(value any, parts ...H) H
    func (h H) Value(dst any) error
    func (h H) Parts() []H
    func (h H) ID() string // SHA256 hex of h
    type Cell struct { Key string; Rev int; Data H; Owner string } // absent rev 0 Data "", tombstone retains revision
    type Request struct { ID, Actor, Core string; Frame int; Keys []string; Body H }
    type Input struct { Actor string; Body H; Cells []Cell; Result H }
    type Output struct { Writes map[string]H; Reply H; Effect string; Arg H; Failure string }
    type Core func(H) H // New(Input) -> New(Output), via Value. No lookups. Result "" on first turn
    type Effect func(H) H
    type Allow func(actor, effect string) bool
    type Config struct { Cores map[string]Core; Effects map[string]Effect; Allow Allow; Hook func(string) }
    func Open(path string, c Config) (*Store,error)
    func (*Store) Close() error
    func (*Store) At() int // last published batch sequence, initially 0
    func (*Store) Snapshot(frame int) []Cell // as of batch incl tombstones, ordered by last change then key
    type Reply struct { Status string; Data H; Seq int }
    func (*Store) Do(Request) (Reply,error)
    func (*Store) Verify() []int // mismatched core occurrence numbers
    func (*Store) Observed(function,input H) []H // in occurrence order including duplicates

Frame is an issued prefix (0 empty). Actor input is New(frame), resolving through the log prefix to shared workspace. Actor output Body. Keys is the complete ordered reliance set including writes. Core receives those cells as of frame. Outside lock, run pure code. Before commit compare all revisions with current including tombstones (A/B/A loses, unrelated changes fine). Writes only declared keys, empty H deletes, only owner can change an occupied key. Revision advances on every accepted write. Undo via owner deletion, never erases history. Character creation stores mark parts, keeps originals. Conflict, forbidden, failed (Failure or panic), ok, uncertain statuses lowercase. No partial publication. Exact retries by actor + ID return identical Reply after restart, different payload same ID error. Different IDs may repeat R.
 
One optional effect turn per action. No writes on first turn if effect. Check allow (default deny), sync intent before callback outside lock, feed result into second core input, validate before atomic publication. On interruption pending effect stays uncertain forever, never run again. No exactly once claim. Replay uses recorded writes only. Sync recovered prefix before serving, truncate only torn unterminated tail, reject complete corruption, lock file, fail closed on IO error. Hook points before-write, after-write, after-sync, before-effect, after-effect (each applicable batch). 

Journal UTF8 JSON lines, lower-case field names for envelope. Each line {seq:1, crossings:[{n:1,fn:H,input:H,output:H,deps:[earlier n]}], ...} plus integrity check and request/reply etc. n globally consecutive from 1, missing output only for pending effect, completed by later crossing with of:n. H embedded raw JSON including nested H. Function handles New("actor/"+actor), New("core/"+core), New("effect/"+effect), New("publish"). Include publish disposition and explicit dependencies incl prior writes supplying cells. Log is sufficient to inspect all handles, frame prefix, attempted work and failures offline. Matching values alone never prove dependency. No cache. Verify compares separately, never repairs.

Falsifiers include double effect after lost reply, historical input drifting, accepting stale deletes, self-blocking slow actor, partial writes, replay calling a core, or an edge requiring a second trace.
