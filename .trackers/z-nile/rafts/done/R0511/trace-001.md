# Trace: R0511

Commit: a3ff5565ff6e3ff5d58a76b04eb6868ddc380fcb

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0788:P1: Add optional .wireframe, .mock-frame (data:image), and local relative mockup href support to explainer.html and explainer.go | .trackers/z-nile/issues/active/c0788/c0788.md:32 | .trackers/z-nile/issues/active/c0788/check.sh:68 | z-nile/go/internal/explainer/explainer.go:421, z-nile/templates/explainer.html:398 |
| c0788:AC1: `explainer.CheckSelfContained` and `explainer.Check` allow strictly local relative `<a href="mockup/...">` links (nested paths, fragments, queries, uppercase) and embedded `data:image/png;base64,...` / `data:image/webp;base64,...` frames while keeping existing `#fragment`, `data:`, `xmlns`, and comment allowances. | .trackers/z-nile/issues/active/c0788/c0788.md:41 | .trackers/z-nile/issues/active/c0788/check.sh:68 | z-nile/go/internal/explainer/explainer.go:347 |
| c0788:AC2: `explainer.CheckSelfContained` and `explainer.Check` refuse external schemes (`http://`, `https://`, `file://`, `javascript:`), protocol-relative (`//`), root-relative (`/mockup/...`), bare `mockup/` or empty path before `?`/`#`, traversal (`..`), backslash (`\`), percent/HTML-entity bypasses, double encoding, whitespace/control chars, bare/`srcdoc`/`src` `<iframe>`, `<script>`, `<meta http-equiv="refresh">`, event handlers, CSS `url(mockup/...)`, non-`<a>` `FetchAttrs`, and `<a xlink:href="mockup/...">`. | .trackers/z-nile/issues/active/c0788/c0788.md:49 | .trackers/z-nile/issues/active/c0788/check.sh:70 | z-nile/go/internal/explainer/explainer.go:323 |
| c0788:AC3: `z-nile/templates/explainer.html` defines zero-purple `.wireframe` and `.mock-frame` styles using existing palette tokens, includes commented optional slot markup in `#before`/`#after` with `<a href="mockup/index.html">` and PNG/WebP `data:image` examples, keeps exactly 2 unmodified `explainer.Check` problems, and passes `explainer.Check` with 0 problems when uncommented with a matching contract hash and no `zn-fill`. | .trackers/z-nile/issues/active/c0788/c0788.md:78 | .trackers/z-nile/issues/active/c0788/check.sh:72 | z-nile/templates/explainer.html:398 |
| c0788:AC4: `internal/explainer` stays pure (stdlib only, no `internal/cmd/`, `os`, or `os/exec`), `acceptance/` holds no `.luau` files, and `internal/explainer`, `internal/cmd/explain`, `internal/cmd/approve`, `internal/modtest`, and `f0339/docs_and_template_test.go` pass `gofmt -l`, `go vet`, and `go test` under `pickman_signal_jail`. | .trackers/z-nile/issues/active/c0788/c0788.md:42 | .trackers/z-nile/issues/active/c0788/check.sh:74 | z-nile/go/internal/explainer/explainer.go:5 |
| c0788:AC5: none | .trackers/z-nile/issues/active/c0788/c0788.md:161 | .trackers/z-nile/issues/active/c0788/check.sh:68 | z-nile/go/internal/explainer/explainer.go:421 |
| c0788:AC6: none | .trackers/z-nile/issues/active/c0788/c0788.md:164 | .trackers/z-nile/issues/active/c0788/check.sh:68 | z-nile/go/internal/explainer/explainer.go:421 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/explainer/explainer.go | c0788:P1, c0788:AC1, c0788:AC2, c0788:AC4 |
| z-nile/go/internal/explainer/explainer_test.go | c0788:P1, c0788:AC1, c0788:AC2, c0788:AC4 |
| z-nile/templates/explainer.html | c0788:P1, c0788:AC3 |
