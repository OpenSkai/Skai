# Experiment 95 · Conversation continuity

A completed Think turn is the recovery point. Studio remembers the last conversation ID and replays the existing journal on launch. On the first launch after upgrading, it selects the newest saved conversation in the default workspace. Starting fresh clears the launch selection. History still lists the other conversations.

**Accept all** starts a continuation when Think is idle. The runtime checks that the accepted proposal belongs to this conversation and has never been delivered. It supplies the decision and active state without creating a user message. The model can continue within the existing request and grants. Rejecting a proposal leaves the decision for the next request.

While a turn is running, Think receives decisions between programs. Completed replies acknowledge the decision IDs recorded in the journal. Studio follows up only if a queued acceptance missed the last model request. The composer, selected tab and pending focus stay untouched.

Restoring a conversation makes no model requests. If a saved proposal was accepted but never delivered, select **Continue Think** or send a message. Interrupted programs and unsent composer text are outside the journal.
