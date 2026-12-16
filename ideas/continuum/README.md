# Continuum

Design iterations of the Studio program replay. Each iteration is a directory
under `iterations/` holding `time.html` (markup and styles), `time.js`
(behavior and rendering) and `NOTES.md` (what it tries, why, and the verdict).
The sample programs come from [system/examples](../../system/examples).

Run `npm ci` once from this directory. Chrome must be installed.

```sh
node new.cjs dense-timeline   # copies the latest iteration to NN-dense-timeline
node build.cjs 02             # bundles iterations/02-*, captures shots, rebuilds compare.html
open compare.html             # every iteration side by side, one row per state
```

`build.cjs` without an argument builds the latest iteration. It writes the
bundled `Continuum.html` and `shots/` into the iteration and logs the replay
counts and any page errors. Built files are not committed, so build an
iteration before opening it.
