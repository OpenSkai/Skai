# Durability was lost during experiments

2026-12-13

The old architecture wrote state before running an executable. The current
one records a call only after it returns, and commits only complete turns
(`studio/main.go` `observe`, `79-runtime-images/trace.go` `Record`,
`studio/history.go` `save`).

A crash mid-turn after `write`, `edit` or `mkdir` leaves the effect on disk
with no record of it.
