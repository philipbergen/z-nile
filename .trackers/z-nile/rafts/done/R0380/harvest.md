# harvest

- final-review-001 F1 (erred zz-execute): one-off: t=0 post-fetch Check() ran before initializing prevSnap; reordered prevSnap before Check() and added deterministic fake-clock unit test
- final-review-001 F2 (erred none): one-off: duplicated post-sleep remote-fallback block inside RunWaitLoop; delegated to the top-of-loop handler with continue
