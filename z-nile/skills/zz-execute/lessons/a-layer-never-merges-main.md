---
title: A layer never merges main: restack moves it
when: build
tags: [restack, layer, merge, main]
check: Is this layer's branch a straight line of its own commits on its base, with no merge of origin/main in it, and was main brought in with `./zn restack <R-id>` rather than `git merge`?
---
A layer takes a newer main only through `./zn restack <R-id>`. Never `git merge origin/main` into a layer branch, not even to avoid a restack.

**Why:** R0144, 2026-11-29: layer 1 (f0216) held a local merge of `origin/main`, made "to avoid restacking across a merge commit". `./zn finish f0216` refused the layer as not based on the layer below, and the restack then replayed six of main's own tracker commits as if they were the layer's. Main had moved those files since, so it stopped four times on conflicts in files the raft never touched (`portal/.tracker/rafts/R0206/R0206.md`, `z-nile/next`), two replayed commits re-added stale copies of rafts main had moved to `active/`, and it ended on "the resolution emptied a commit", which only the owner may answer. It cost the owner a question and an hour.

**How to apply:** when main moved, commit and run `./zn restack <R-id>`. If a layer already holds a merge of main, do not resolve the replayed commits one by one: check that every replayed commit is an ancestor of `origin/main` and that the layer's own commits on current main have the same patch-id as before, then ask the owner once to drop the replayed commits.
