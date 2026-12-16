# Continuum

Open `Continuum.html` directly in a browser. The page contains the bundled
JavaScript, Three.js and both sample programs.

Edit `time.html` for markup and styles, `time.js` for behavior and rendering,
and `read.json` or `list.json` for the sample programs. Rebuilding replaces
`Continuum.html`, so keep edits in the source files.

Run `npm ci` once from this directory. After each edit, run

```sh
node time.cjs
open Continuum.html
```

With Chrome installed, `node testtime.cjs` captures preview screenshots.
