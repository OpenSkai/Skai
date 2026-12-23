# Skai priorities

## 1. Unify frontend and backend work in one effect loop

Trace a human action and an AI action through LiquidityTheory. Identify what keeps them on the same path, then work out how to bring that pattern into Skai. Follow each action through computation, state change, and the visible result.

## 2. Talk through the state model before implementing it

Use [Skai state, frames, and revisions](SKAI-STATE.md) to walk through a pencil stroke and a function rewrite. Decide where a frame is captured, when a write becomes a revision, and how the live pointer advances. Look for concepts the existing engine already covers or that we can simplify.

## 3. Give physics a clear home in Skai

Separate the rules that determine where things land from the animation that shows them moving. Start with pins, collisions, and reply placement in Pencils. Decide which results the shared loop should commit and which details belong to the renderer.
