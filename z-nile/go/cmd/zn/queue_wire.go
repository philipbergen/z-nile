package main

import (
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/work"
)

func init() {
	livefacts.DefaultQueueCollector = work.CollectQueueFacts
}
