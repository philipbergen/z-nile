# decisions

## D1 | implementation | 2026-12-31 | Banner state classification and timer reuse
- Trigger: choice
- Choice: Classify null responses without error as active loading, switch terminal banners to active refreshing during retries, keep already-ok data banner-free during background polls, fail closed on unknown states and fetch errors, and reuse data-lsince with the existing 1s tick loop.
- Alternatives: Keep null responses labeled absent until a response arrives; flash a refreshing banner even over ok data; create a dedicated setInterval timer for banner elapsed time.
- Pros: Eliminates initial absent flash, gives honest progress and attempt counts during retries without hiding loaded data or adding timers, and never misclassifies terminal errors as loading.
- Cons: Background 15s refresh briefly shows refreshing on a confirmed absent source until the poll returns.
- Ref: none
