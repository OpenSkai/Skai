# Experiment 103 · Pending approvals

In Think, open **Pending approvals** above the message box. Each receipt opens the complete intent or implementation batch beside the conversation. A receipt in a reply opens the same review. Candidate and verification references open the evidence inspector. Older decisions remain visible in chat.

Think can call `tools.conversion.pending()` for this conversation's open reviews, newest first. Each entry in `.proposals` lists its receipt reference, proposal ID, message, kind, node names and status. Blocked batches remain inspectable and are counted separately in Studio. The single-intent compatibility call publishes a one-item batch. Replay uses the original image for older turns.

Accepting one batch can change the module fingerprint of another. Enable **Native Go** in a trusted workspace and select **Reverify** on the remaining implementation review. Tests run in a staged copy. Reverification does not apply the change. Review the results and explicitly accept the batch. The accepted commit keeps its original ID and records the new verification fingerprint. Changed target nodes, intents or checkout require a fresh proposal.

Before acceptance, recheck results live in the current window. Reopening a conversation restores the original proposal. Its input fingerprint is checked again at acceptance.
