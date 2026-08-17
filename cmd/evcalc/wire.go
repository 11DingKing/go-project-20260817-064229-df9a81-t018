package main

import "github.com/euroev/evcalc/internal/checkpoint"

// pipelineNewManager keeps the checkpoint construction out of main.go's flag
// handling so the wiring can be unit-tested in isolation if needed.
func pipelineNewManager(dir string) (*checkpoint.Manager, error) {
	return checkpoint.New(dir)
}
