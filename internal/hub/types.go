package hub

import (
	"context"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/memory"
	"github.com/racconrad/ohagents/internal/provider"
	"github.com/racconrad/ohagents/internal/router"
	"github.com/racconrad/ohagents/internal/usage"
	"net/http"
	"sync"
	"time"
)

type AgentState struct {
	ID               string               `json:"id"`
	Name             string               `json:"name,omitempty"`
	Title            string               `json:"title"`
	App              string               `json:"app"`
	Role             string               `json:"role"`
	Model            string               `json:"model"`
	Status           string               `json:"status"`
	EffortOverride   string               `json:"effort_override,omitempty"` // fixed by the user; empty means by task complexity
	Effort           string               `json:"effort,omitempty"`          // effort configured on the current model
	Attached         bool                 `json:"attached,omitempty"`        // a person is using the original CLI in its folder
	Connection       string               `json:"connection"`
	AvailableModels  []string             `json:"available_models"`
	ActiveTask       string               `json:"active_task,omitempty"`
	TaskStartTime    time.Time            `json:"task_start_time,omitempty"`
	TokensUsed       int64                `json:"tokens_used"`
	TokenLimit       int64                `json:"token_limit"`
	UsageKnown       bool                 `json:"usage_known"`
	ActiveTaskID     string               `json:"active_task_id,omitempty"`
	PID              int                  `json:"pid"`
	ProcessState     string               `json:"process_state"`
	LastActivityAt   time.Time            `json:"last_activity_at"`
	OutputBytes      int64                `json:"output_bytes"`
	Attention        bool                 `json:"attention"`
	ReservedTokens   int64                `json:"reserved_tokens"`
	UnverifiedTokens int64                `json:"unverified_tokens"`
	Kind             string               `json:"kind,omitempty"`
	Workspace        string               `json:"workspace,omitempty"`
	Priority         int                  `json:"priority,omitempty"`
	Icon             string               `json:"icon,omitempty"`
	Summary          string               `json:"summary,omitempty"`
	Tasks            []string             `json:"tasks,omitempty"`
	Catalog          []config.ModelConfig `json:"catalog,omitempty"`
	Activity         Activity             `json:"activity"`
	Unavailable      string               `json:"unavailable,omitempty"`  // why a LIMITED or NEEDS_HUMAN agent is skipped
	AvailableAt      time.Time            `json:"available_at,omitempty"` // when a LIMITED agent is tried again
	Rules            []string             `json:"rules,omitempty"`
	Tools            []string             `json:"tools,omitempty"`
}
type TaskRecord struct {
	ID             string            `json:"id"`
	From           string            `json:"from"`
	To             string            `json:"to"`
	Task           string            `json:"task"`
	Model          string            `json:"model"`
	Complexity     router.Complexity `json:"complexity"`
	Command        string            `json:"command,omitempty"`
	Status         string            `json:"status"`
	CreatedAt      time.Time         `json:"created_at"`
	Duration       string            `json:"duration,omitempty"`
	Error          string            `json:"error,omitempty"`
	Output         string            `json:"output,omitempty"`
	Stdout         string            `json:"stdout,omitempty"`
	Stderr         string            `json:"stderr,omitempty"`
	RoutingReason  string            `json:"routing_reason,omitempty"`
	InputTokens    int64             `json:"input_tokens"`
	OutputTokens   int64             `json:"output_tokens"`
	UsageKnown     bool              `json:"usage_known"`
	ReservedTokens int64             `json:"reserved_tokens"`
	Effort         string            `json:"effort,omitempty"` // effort the run used; empty when the model id carries it
	Skills         []string          `json:"skills,omitempty"` // skills the run called
	MCP            []string          `json:"mcp,omitempty"`    // MCP servers the run called
	Mode           string            `json:"mode,omitempty"`   // claude only: lean or full
	Kind           string            `json:"kind"`
	PID            int               `json:"pid"`
	ProcessState   string            `json:"process_state"`
	LastActivityAt time.Time         `json:"last_activity_at"`
	OutputBytes    int64             `json:"output_bytes"`
	LiveOutput     string            `json:"live_output"`
	CompletedAt    time.Time         `json:"completed_at"`
	Canceled       bool              `json:"canceled"`
	SessionID      string            `json:"session_id,omitempty"`      // provider session to pass back as session_id to resume
	FilesChanged   []string          `json:"files_changed,omitempty"`   // git status entries the run added, changed or cleared
	Worktree       string            `json:"worktree,omitempty"`        // isolated git worktree the task ran in
	WorktreeBranch string            `json:"worktree_branch,omitempty"` // branch checked out in Worktree
}
type WorktreeInfo struct {
	Path   string   `json:"path"`
	Branch string   `json:"branch,omitempty"`
	Head   string   `json:"head,omitempty"`
	Agents []string `json:"agents,omitempty"`
	Active bool     `json:"active"`
}

type ChatMessage struct {
	Kind      string    `json:"kind"`
	ID        string    `json:"id"`
	Sender    string    `json:"sender"`
	AgentID   string    `json:"agent_id,omitempty"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
	Channel   string    `json:"channel,omitempty"` // "direct" or "team"
}
type DelegateRequest struct {
	From              string            `json:"from"`
	To                string            `json:"to"`
	Task              string            `json:"task"`
	Complexity        router.Complexity `json:"complexity,omitempty"`
	Model             string            `json:"model,omitempty"`
	Cwd               string            `json:"cwd,omitempty"`
	Skills            []string          `json:"skills,omitempty"`
	Raw               bool              `json:"raw"`
	SessionID         string            `json:"session_id,omitempty"` // provider session to resume; needs an explicit agent
	Effort            string            `json:"effort,omitempty"`     // reasoning effort for this task only; auto keeps the agent default
	Isolation         string            `json:"isolation,omitempty"`  // "worktree" runs the task in a temporary git worktree
	Queue             bool              `json:"queue,omitempty"`      // wait in the queue instead of failing when agents are busy
	taskID            string            // record created when the request was queued
	worktree, branch  string
	planOnly          bool
	internal          bool
	kind              string
	requiredWorkspace string
	routingTask       string
	role              string // agent kind a plan step asks for; best effort
	full              bool   // load the provider's skills and MCP for this task
	avoid             string // agent that just failed this task
	attempt           int    // failovers already made for this task
}
type LeaderSwitchRequest struct {
	LeaderID string `json:"leader_id"`
	Model    string `json:"model,omitempty"`
}
type ChatRequest struct {
	Message string `json:"message"`
}
type taskRunner interface {
	Run(context.Context, provider.Request) (provider.Result, error)
}
type Server struct {
	cfg                                           *config.Config
	mu                                            sync.RWMutex
	tasks                                         []TaskRecord
	chatHistory                                   []ChatMessage
	agentStates                                   map[string]*AgentState
	activeLeaderID, activeLeaderModel             string
	totalTokens, reservedTokens, unverifiedTokens int64
	agentReserved, agentUnverified                map[string]int64
	httpServer                                    *http.Server
	circuitTripped, planning                      bool
	runner                                        taskRunner
	check                                         func(config.AgentConfig) error
	ctx                                           context.Context
	cancel                                        context.CancelFunc
	wg                                            sync.WaitGroup
	runs                                          map[string]context.CancelFunc
	usage                                         *usage.Cache
	memory                                        *memory.Store
	effortOverride                                map[string]string
	sessions                                      providerSessions
	persist                                       persistState
	idleTimeout                                   time.Duration
	quotaApprovals                                map[string]string
	attached                                      map[string]time.Time // agent id -> lease end of an interactive session
	queue                                         []DelegateRequest
	inbox                                         []string // chat messages that wait for the running orchestration
	flow                                          []FlowStep
	pendingPlan                                   *taskPlan
	pendingQuestion                               *pendingQuestion
	mode                                          string
	lastFailedTask                                *TaskRecord
	lastFailedAgent                               string
	planStartedAt                                 time.Time
	planDuration                                  string
	tokensByModel                                 map[string]int64
	tokensBySkill                                 map[string]int64
	promptTokens                                  int64
	completionTokens                              int64
	stream                                        streamBroker
	mcpCache                                      []MCPItem
	mcpCacheTime                                  time.Time
	mcpMu                                         sync.RWMutex
	wtCache                                       worktreeCache
}
