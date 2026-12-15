# Run

## Planned responsibility

Represent the state of one program execution. The pure transition function
`Step(program, run, event)` returns the next run and effects. It checks grants,
routes messages, schedules frames and tracks pending operations. The shell
drives the loop and feeds responses back as events.

[Run decisions](../../../ideas/kernel-image-runtime.md#how-the-run-makes-decisions)
and [effect contract](../../../ideas/kernel-image-runtime.md#effect-and-response)

[System layout](../../README.md)
