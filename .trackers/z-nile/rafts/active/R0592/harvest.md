# harvest

- questions.md Q1 (erred host): one-off: host `data.kalloc.1024` contention caused unrelated Go package timeouts during `preflight static`; resolved by retrying with `GOFLAGS=-p=4` once the host was quiet.
