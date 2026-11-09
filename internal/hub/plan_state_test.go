package hub

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func TestPlanStateLifecycleAndAuthorization(t *testing.T) {
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		if strings.Contains(req.Prompt, "lead planning orchestrator") {
			return provider.Result{
				Output: `{"steps":[{"id":"step-1","agent":"agy","task":"implement feature"},{"id":"step-2","agent":"codex","task":"write unit tests","depends_on":["step-1"]}]}`,
			}, nil
		}
		return provider.Result{Output: "done: " + req.Prompt}, nil
	})

	// 1. Propose plan via chat with intent "plan"
	err := s.startChat("plan create feature X with tests")
	if err != nil {
		t.Fatalf("startChat failed: %v", err)
	}

	// Give a moment for async planning to finish
	deadline := time.After(2 * time.Second)
	for {
		s.mu.RLock()
		plan := s.pendingPlan
		planning := s.planning
		s.mu.RUnlock()
		if plan != nil && !planning {
			break
		}
		select {
		case <-deadline:
			t.Fatal("planning did not propose a pending plan in time")
		case <-time.After(10 * time.Millisecond):
		}
	}

	s.mu.RLock()
	plan := s.pendingPlan
	if plan == nil {
		s.mu.RUnlock()
		t.Fatal("expected pending plan to be stored")
	}
	if plan.Status != PlanProposed {
		t.Fatalf("expected plan status %q, got %q", PlanProposed, plan.Status)
	}
	if plan.ID == "" || plan.Hash == "" {
		t.Fatalf("expected plan ID and Hash to be set: id=%q, hash=%q", plan.ID, plan.Hash)
	}
	planID := plan.ID
	s.mu.RUnlock()

	// Verify plan_proposed event was emitted
	s.mu.RLock()
	var proposedFound bool
	for _, msg := range s.chatHistory {
		if strings.Contains(msg.Text, "[plan_proposed]") && strings.Contains(msg.Text, planID) {
			proposedFound = true
			break
		}
	}
	s.mu.RUnlock()
	if !proposedFound {
		t.Fatal("expected [plan_proposed] event to be emitted in chat history")
	}

	// 2. Authorization with mismatched ID should fail
	err = s.startChat("/go plan-wrong-id")
	if err == nil {
		t.Fatal("expected error for mismatched plan id, got nil")
	}

	// 3. Authorization with correct plan ID should approve and run
	err = s.startChat("/go " + planID)
	if err != nil {
		t.Fatalf("expected /go %s to succeed, got: %v", planID, err)
	}

	// Verify plan_approved event was emitted
	deadline = time.After(2 * time.Second)
	var approvedFound bool
	for {
		s.mu.RLock()
		for _, msg := range s.chatHistory {
			if strings.Contains(msg.Text, "[plan_approved]") && strings.Contains(msg.Text, planID) {
				approvedFound = true
				break
			}
		}
		planning := s.planning
		s.mu.RUnlock()
		if approvedFound && !planning {
			break
		}
		select {
		case <-deadline:
			t.Fatal("expected [plan_approved] event and plan completion")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestBalancePlanExcludesCodexLeader(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{
		{ID: "codex", Role: "leader"},
		{ID: "agy", Role: "worker", Kind: "coder"},
		{ID: "agy-coder", Role: "worker", Kind: "coder"},
	}
	s := NewServer(cfg)
	defer s.Shutdown(context.Background())

	plan := taskPlan{
		Steps: []planStep{
			{ID: "step-1", Agent: "codex", Task: "task 1"},
			{ID: "step-2", Agent: "codex", Task: "task 2"},
		},
	}

	s.balancePlan(&plan)

	for _, st := range plan.Steps {
		if st.Agent == "codex" {
			t.Fatalf("expected leader 'codex' to be excluded from plan step worker assignment: %+v", plan.Steps)
		}
		if st.Agent != "agy" && st.Agent != "agy-coder" {
			t.Fatalf("expected worker agy or agy-coder to be assigned, got %s", st.Agent)
		}
	}
}

func TestSolveFailedTaskResumesPlanWithoutReplanning(t *testing.T) {
	step1Executed := 0
	step2Executed := 0
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		if strings.Contains(req.Prompt, "beta task") {
			step2Executed++
			if !strings.Contains(req.Prompt, "use fix XYZ") {
				return provider.Result{}, context.DeadlineExceeded
			}
			return provider.Result{Output: "output beta with fix XYZ"}, nil
		}
		if strings.Contains(req.Prompt, "alpha task") {
			step1Executed++
			return provider.Result{Output: "output alpha"}, nil
		}
		return provider.Result{Output: "orchestrator synthesis"}, nil
	})

	plan := taskPlan{
		ID:     "plan-test-solve",
		Hash:   "hash123",
		Status: PlanApproved,
		Steps: []planStep{
			{ID: "step-1", Agent: "agy", Task: "alpha task"},
			{ID: "step-2", Agent: "codex", Task: "beta task", DependsOn: []string{"step-1"}},
		},
	}

	// Run plan, step 2 will fail
	s.runPlan(plan, "leader", false)

	s.mu.RLock()
	pending := s.pendingPlan
	if pending == nil {
		s.mu.RUnlock()
		t.Fatal("expected pending plan after failure")
	}
	if pending.FailedStep != "step-2" {
		s.mu.RUnlock()
		t.Fatalf("expected FailedStep to be step-2, got %q", pending.FailedStep)
	}
	// Verify step-1 results were preserved!
	if pending.Results == nil || pending.Results["step-1"].Output != "output alpha" {
		s.mu.RUnlock()
		t.Fatalf("expected step-1 result to be preserved in plan.Results: %+v", pending.Results)
	}
	s.mu.RUnlock()

	// Apply user solution via /solve
	err := s.SolveFailedTask("use fix XYZ")
	if err != nil {
		t.Fatalf("SolveFailedTask failed: %v", err)
	}

	// Wait for resumed plan to complete
	deadline := time.After(2 * time.Second)
	for {
		s.mu.RLock()
		planning := s.planning
		s.mu.RUnlock()
		if !planning {
			break
		}
		select {
		case <-deadline:
			t.Fatal("resumed plan did not finish in time")
		case <-time.After(10 * time.Millisecond):
		}
	}

	// Verify step 1 was NOT executed again (only executed once!)
	if step1Executed != 1 {
		t.Fatalf("expected step 1 to execute exactly once, but executed %d times", step1Executed)
	}
	if step2Executed < 2 {
		t.Fatalf("expected step 2 to execute at least twice (initial failure + resume), got %d", step2Executed)
	}
}

func TestReconcilePlansOnRestart(t *testing.T) {
	cfg := config.DefaultConfig()
	s := NewServer(cfg)
	defer s.Shutdown(context.Background())

	s.pendingPlan = &taskPlan{
		ID:     "plan-reconcile-1",
		Status: PlanRunning,
		Steps: []planStep{
			{ID: "step-1", Agent: "agy", Task: "running step"},
		},
		Results: map[string]StepResult{
			"step-0": {StepID: "step-0", Status: "done", Output: "previous done"},
		},
	}
	s.flow = []FlowStep{
		{ID: "step-1", Status: StepRunning},
	}

	s.mu.Lock()
	s.reconcilePlansLocked()
	s.mu.Unlock()

	if s.pendingPlan.Status != PlanBlocked {
		t.Fatalf("expected plan status to be %q, got %q", PlanBlocked, s.pendingPlan.Status)
	}
	if s.pendingPlan.BlockedReason != "hub reiniciado" {
		t.Fatalf("expected blocked reason 'hub reiniciado', got %q", s.pendingPlan.BlockedReason)
	}
	if s.flow[0].Status != StepBlocked || s.flow[0].Note != "hub reiniciado" {
		t.Fatalf("expected flow step to be blocked with 'hub reiniciado', got status=%q, note=%q", s.flow[0].Status, s.flow[0].Note)
	}
	// Completed results still preserved
	if s.pendingPlan.Results["step-0"].Output != "previous done" {
		t.Fatalf("expected previous results to be preserved after reconciliation")
	}
}

func TestWorkspaceIsolationPreventsConcurrentCollisions(t *testing.T) {
	releaseStep1 := make(chan struct{})
	step1Started := make(chan struct{})
	step2Started := make(chan struct{})
	var once1, once2 sync.Once

	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		if strings.Contains(req.Prompt, "task isolated 2") {
			once2.Do(func() { close(step2Started) })
			return provider.Result{Output: "output 2"}, nil
		}
		if strings.Contains(req.Prompt, "task isolated 1") {
			once1.Do(func() { close(step1Started) })
			<-releaseStep1
			return provider.Result{Output: "output 1"}, nil
		}
		return provider.Result{Output: "synthesis"}, nil
	})

	// Both agents agy and codex share the same cwd: "." in DefaultConfig
	plan := taskPlan{
		ID:     "plan-iso-1",
		Status: PlanApproved,
		Steps: []planStep{
			{ID: "step-1", Agent: "agy", Task: "task isolated 1"},
			{ID: "step-2", Agent: "codex", Task: "task isolated 2"},
		},
	}

	go s.runPlan(plan, "leader", false)

	// Wait for step 1 to start
	select {
	case <-step1Started:
	case <-time.After(2 * time.Second):
		t.Fatal("step 1 did not start")
	}

	// While step 1 is running, step 2 should NOT have started because they share "." workspace
	select {
	case <-step2Started:
		t.Fatal("step 2 started concurrently without workspace isolation!")
	case <-time.After(100 * time.Millisecond):
		// Expected: step 2 was held back due to workspace collision
	}

	// Verify step 2 is queued waiting for workspace isolation in flow
	s.mu.RLock()
	var step2Queued bool
	for _, f := range s.flow {
		if f.ID == "step-2" && f.Status == "queued" && strings.Contains(f.Note, "workspace isolation") {
			step2Queued = true
			break
		}
	}
	s.mu.RUnlock()
	if !step2Queued {
		t.Fatal("expected step-2 to be queued with note 'waiting for workspace isolation'")
	}

	// Release step 1
	close(releaseStep1)

	// Now step 2 should proceed and start
	select {
	case <-step2Started:
	case <-time.After(2 * time.Second):
		t.Fatal("step 2 did not start after step 1 finished")
	}
}

func TestWorkerBusyQueuesInsteadOfAbortingPlan(t *testing.T) {
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		return provider.Result{Output: "success"}, nil
	})

	// Mark worker agy as WORKING initially so dispatchLocked returns errBusy
	s.agentStates["agy"].Status = "WORKING"

	plan := taskPlan{
		ID:     "plan-busy-test",
		Status: PlanApproved,
		Steps: []planStep{
			{ID: "step-1", Agent: "agy", Task: "task for busy worker"},
		},
	}

	doneChan := make(chan struct{})
	go func() {
		s.runPlan(plan, "leader", false)
		close(doneChan)
	}()

	// Wait a moment for runPlan to attempt dispatch, encounter errBusy, and queue it
	time.Sleep(60 * time.Millisecond)

	s.mu.RLock()
	var stepQueued bool
	for _, f := range s.flow {
		if f.ID == "step-1" && f.Status == "queued" {
			stepQueued = true
			break
		}
	}
	s.mu.RUnlock()
	if !stepQueued {
		t.Fatal("expected step-1 to be marked queued when worker is busy, not aborted")
	}

	// Free the worker
	s.mu.Lock()
	s.agentStates["agy"].Status = "IDLE"
	s.mu.Unlock()

	// Plan should now finish successfully without aborting
	select {
	case <-doneChan:
	case <-time.After(2 * time.Second):
		t.Fatal("plan did not complete after worker freed up")
	}

	s.mu.RLock()
	var stepDone bool
	for _, f := range s.flow {
		if f.ID == "step-1" && f.Status == "done" {
			stepDone = true
			break
		}
	}
	s.mu.RUnlock()
	if !stepDone {
		t.Fatal("expected step-1 to reach done status")
	}
}

func TestCodexSynthesizesResults(t *testing.T) {
	synthesized := false
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		if strings.Contains(req.Prompt, "All steps of the multi-agent plan have completed") {
			synthesized = true
			return provider.Result{Output: "SYNTHESIZED CODEX REPORT"}, nil
		}
		return provider.Result{Output: "worker output"}, nil
	})

	plan := taskPlan{
		ID:     "plan-synth-1",
		Status: PlanApproved,
		Steps: []planStep{
			{ID: "step-1", Agent: "agy", Task: "do something"},
		},
	}

	s.runPlan(plan, "leader", false)

	if !synthesized {
		t.Fatal("expected leader to synthesize team results")
	}

	s.mu.RLock()
	last := s.chatHistory[len(s.chatHistory)-1]
	s.mu.RUnlock()
	if !strings.Contains(last.Text, "SYNTHESIZED CODEX REPORT") {
		t.Fatalf("expected last message in chat to contain synthesized report, got: %s", last.Text)
	}
}
