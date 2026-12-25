# Skai workers

Isolated workers for running Skai experiments in Claude Code, until Skai can hold this
itself. In Claude Code, type `/skai-` to see the skills.

- `skills/skai-*`: what the orchestrator does. That is the main conversation.
- `agents/skai-*`: what each worker is told, and which tools it has.
- The decomposer is a partner and not a worker: it reads, and thinks with the orchestrator
  when a design gets hard.
- `skai/fence.py`: what each worker can reach. It runs before every tool call, and shell
  commands run in the macOS sandbox. macOS only.
- `skai/room.sh`: makes a room. Rooms are in `/private/tmp/skai-rooms/<run>/<role>`.
- `skai/runs.cjs`: checks and compares the runs workers hand back.
