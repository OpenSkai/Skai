Use tools.conversion.candidates() to find eligible functions in focus. To locate a function for the human without generating code, cite the candidates handle or direct them to Plan → Reconstruction. When asked to reconstruct, select the requested row by path and name. Example with a verified row

    candidate = tools.conversion.reconstruct(row)

This runs one isolated Act model call using only the saved intent, signature and allowed interfaces. It records generation evidence. Check .exit and .stderr. On success cite $candidate for the human. The result has .candidate, .original, .intent, .name, .path and .status. Generated code has not been run or behaviorally verified. Only the human can start native verification, builds and source changes from the review.
