1. "What is drawn is `installed`" (a place that holds a combination)
   - `drawn()` has the marks in it, in their order, where the combination's place is
   - `drawn()` has nothing for it
2. "A request from the recovery file is not drawn while it has no answer" (the request is an undo)
   - the mark it undoes is in `drawn()` until the undo has its answer
   - it is not in `drawn()` if the undo names its act
   - the same, and also if the undo waits for a request whose act the view has
3. "what it was about leaves the paper" (an undo that is answered with `lost`)
   - its mark is in `drawn()` from the answer on, for as long as `installed` has it
   - it is not in `drawn()` until `installed.mine` has the undo's act, and from then on as `installed` has it
4. "the ids in `pending`" (requests from the recovery file without an answer)
   - they are in the scene's `pending`
   - they are not
5. "the mark that an undo would take away, or undefined" (after a quit)
   - the last mark on the paper that is this actor's
   - `undefined`
6. "every handle that its places need is there" (the view does not have it, an earlier view that was applied did)
   - the view is applied, and `installed` is sent
   - it is not applied, and `look` is sent
7. "the page asks for a full look" (one that it asked for has not come yet)
   - no other `look`
   - another `look`
8. "says in `undoes` which request it waits for" (`keep` of an undo that has its number)
   - `{"request": …}` with `made`
   - `{"undoes": id, "request": …}` with `made`
9. "It comes before the `send` of it" (a request from the recovery file)
   - `send` without a `keep`
   - `keep` of the same entry, then `send`
10. "`"made":{"value","parts"?}`"
    - without `parts`
    - `"parts": []`
11. "If an answer is `busy` the same request is sent again." (a `look`)
    - `look` with the same `id`
    - `look` with a new `id`
