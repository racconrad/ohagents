package config

import "testing"

func TestMaxConcurrentFallsBack(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Orchestrator.MaxParallel = 3
	if got := cfg.MaxConcurrent(); got != 3 {
		t.Fatalf("want orchestrator.max_parallel fallback 3, got %d", got)
	}
	cfg.Hub.MaxConcurrentTasks = 7
	if got := cfg.MaxConcurrent(); got != 7 {
		t.Fatalf("want hub.max_concurrent_tasks 7, got %d", got)
	}
	cfg.Hub.MaxConcurrentTasks, cfg.Orchestrator.MaxParallel = 0, 0
	if got := cfg.MaxConcurrent(); got != 4 {
		t.Fatalf("want default 4, got %d", got)
	}
}

func TestMaxConcurrentValidation(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Hub.MaxConcurrentTasks = 65
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for max_concurrent_tasks above 64")
	}
	cfg.Hub.MaxConcurrentTasks = -1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for negative max_concurrent_tasks")
	}
}
