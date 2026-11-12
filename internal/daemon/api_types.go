package daemon

import (
	"encoding/json"
	"github.com/agentlab/agentlab/internal/protocol"
	"github.com/agentlab/agentlab/internal/templatebuild"
)

type V1ErrorResponse struct {
	StorageOperation    *protocol.StorageOperation       `json:"storage_operation,omitempty"`
	WorkspaceFork       *protocol.WorkspaceForkOperation `json:"workspace_fork,omitempty"`
	State               string                           `json:"state,omitempty"`
	WorkspaceAllocation *protocol.WorkspaceAllocation    `json:"workspace_allocation,omitempty"`
	Action              string                           `json:"action,omitempty"`
	Retryable           *bool                            `json:"retryable,omitempty"`
	Error               string                           `json:"error"`
	Code                string                           `json:"code,omitempty"`
	Message             string                           `json:"message,omitempty"`
	Details             string                           `json:"details,omitempty"`
	Verdict             *protocol.ConnectionVerdict      `json:"verdict,omitempty"`
}

type V1StatusArtifacts struct {
	Root       string `json:"root,omitempty"`
	TotalBytes uint64 `json:"total_bytes,omitempty"`
	FreeBytes  uint64 `json:"free_bytes,omitempty"`
	UsedBytes  uint64 `json:"used_bytes,omitempty"`
	Error      string `json:"error,omitempty"`
}

type V1StatusMetrics struct {
	Enabled bool `json:"enabled"`
}

type V1SkillBundle struct {
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
}

type V1StatusResponse struct {
	APISchemaVersion    int                               `json:"api_schema_version"`
	EventSchemaVersion  int                               `json:"event_schema_version"`
	Sandboxes           map[string]int                    `json:"sandboxes"`
	Jobs                map[string]int                    `json:"jobs"`
	NetworkModes        map[string]int                    `json:"network_modes,omitempty"`
	Artifacts           V1StatusArtifacts                 `json:"artifacts"`
	Metrics             V1StatusMetrics                   `json:"metrics"`
	SkillBundle         V1SkillBundle                     `json:"skill_bundle"`
	RecentFailures      []V1Event                         `json:"recent_failures"`
	SandboxHealth       map[int]V1SandboxLifecycleSummary `json:"sandbox_health"`
	JobTimelines        map[string]V1JobTimelineSummary   `json:"job_timelines"`
	RecentFailureDigest []V1FailureDigest                 `json:"recent_failure_digest"`
}

type V1FailureDigest struct {
	EventID     int64  `json:"event_id"`
	Timestamp   string `json:"ts"`
	Kind        string `json:"kind"`
	Schema      int    `json:"schema,omitempty"`
	Stage       string `json:"stage,omitempty"`
	SandboxVMID *int   `json:"sandbox_vmid,omitempty"`
	JobID       string `json:"job_id,omitempty"`
	Error       string `json:"error,omitempty"`
	Message     string `json:"message,omitempty"`
}

type V1GuestReadiness struct {
	Ready     bool   `json:"ready"`
	CheckedAt string `json:"checked_at"`
	ErrorCode string `json:"error_code,omitempty"`
}

type V1SandboxLifecycleSummary struct {
	Guest              *V1GuestReadiness `json:"guest,omitempty"`
	RunnerReady        bool              `json:"runner_ready"`
	TailscaleState     string            `json:"tailscale_state,omitempty"`
	RecoveryCode       string            `json:"recovery_code,omitempty"`
	BootstrapError     string            `json:"bootstrap_error,omitempty"`
	VMID               int               `json:"vmid"`
	State              string            `json:"state"`
	Healthy            bool              `json:"healthy"`
	LastEventID        int64             `json:"last_event_id"`
	LastEventKind      string            `json:"last_event_kind,omitempty"`
	LastEventAt        string            `json:"last_event_at,omitempty"`
	FailureCount       int               `json:"failure_count"`
	LastFailureAt      string            `json:"last_failure_at,omitempty"`
	LastFailureKind    string            `json:"last_failure_kind,omitempty"`
	LastFailureMessage string            `json:"last_failure_message,omitempty"`
}

type V1JobTimelineSummary struct {
	JobID              string `json:"job_id"`
	Status             string `json:"status"`
	StartedAt          string `json:"started_at,omitempty"`
	CompletedAt        string `json:"completed_at,omitempty"`
	EventCount         int    `json:"event_count"`
	FailureCount       int    `json:"failure_count"`
	LastEventID        int64  `json:"last_event_id"`
	LastEventKind      string `json:"last_event_kind,omitempty"`
	LastEventAt        string `json:"last_event_at,omitempty"`
	LastFailureAt      string `json:"last_failure_at,omitempty"`
	LastFailureKind    string `json:"last_failure_kind,omitempty"`
	LastFailureMessage string `json:"last_failure_message,omitempty"`
}

type V1GuestRecoveryCapability struct {
	Enabled        bool   `json:"enabled"`
	Protocol       string `json:"protocol"`
	TemplateRunner string `json:"template_runner"`
	LegacyRecovery string `json:"legacy_recovery"`
	NativeSSH      bool   `json:"native_ssh"`
}
type V1HostResponse struct {
	ServerIdentity string                    `json:"server_identity,omitempty"`
	GuestRecovery  V1GuestRecoveryCapability `json:"guest_recovery"`
	Version        string                    `json:"version"`
	AgentSubnet    string                    `json:"agent_subnet,omitempty"`
	TailscaleDNS   string                    `json:"tailscale_dns,omitempty"`
}

type V1BootstrapFetchRequest struct {
	Token string `json:"token"`
	VMID  int    `json:"vmid"`
}

type V1BootstrapGit struct {
	Token         string `json:"token,omitempty"`
	Username      string `json:"username,omitempty"`
	SSHPrivateKey string `json:"ssh_private_key,omitempty"`
	SSHPublicKey  string `json:"ssh_public_key,omitempty"`
	KnownHosts    string `json:"known_hosts,omitempty"`
}

type V1BootstrapArtifact struct {
	Endpoint string `json:"endpoint,omitempty"`
	Token    string `json:"token,omitempty"`
}

type V1BootstrapJob struct {
	RepositorySnapshot *protocol.RepositorySource `json:"repository_snapshot,omitempty"`
	ID                 string                     `json:"id"`
	RepoURL            string                     `json:"repo_url"`
	Ref                string                     `json:"ref"`
	Task               string                     `json:"task,omitempty"`
	TestCommands       []string                   `json:"test_commands,omitempty"`
	Mode               string                     `json:"mode,omitempty"`
	Profile            string                     `json:"profile,omitempty"`
	Keepalive          bool                       `json:"keepalive,omitempty"`
	TTLMinutes         *int                       `json:"ttl_minutes,omitempty"`
}

type V1BootstrapPolicy struct {
	Mode             string   `json:"mode,omitempty"`
	InnerSandbox     string   `json:"inner_sandbox,omitempty"`
	InnerSandboxArgs []string `json:"inner_sandbox_args,omitempty"`
}

// V1BootstrapTailscale carries per-VM Tailscale enrollment parameters so the
// guest can run `tailscale up` and join the tailnet as agentlab-{vmid}. The
// auth key is delivered transiently over this single-use, subnet-gated channel
// rather than written into the host-readable cloud-init snippet.
type V1BootstrapTailscale struct {
	AuthKey   string   `json:"authkey,omitempty"`
	Hostname  string   `json:"hostname,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	ExtraArgs []string `json:"extra_args,omitempty"`
}

type V1BootstrapSandbox struct {
	VMID    int    `json:"vmid"`
	Name    string `json:"name"`
	Profile string `json:"profile"`
}

type V1BootstrapFetchResponse struct {
	Sandbox            *V1BootstrapSandbox   `json:"sandbox,omitempty"`
	Job                V1BootstrapJob        `json:"job"`
	Git                *V1BootstrapGit       `json:"git,omitempty"`
	Env                map[string]string     `json:"env,omitempty"`
	ClaudeSettingsJSON string                `json:"claude_settings_json,omitempty"`
	Artifact           *V1BootstrapArtifact  `json:"artifact,omitempty"`
	Policy             *V1BootstrapPolicy    `json:"policy,omitempty"`
	Tailscale          *V1BootstrapTailscale `json:"tailscale,omitempty"`
	// SandboxSecret proves this sandbox's identity to the /metadata/* and
	// /proxy/* endpoints. The daemon stores only its hash and rotates it on
	// every bootstrap fetch (review F4).
	SandboxSecret string `json:"sandbox_secret,omitempty"`
}

// V1SecretsEnvSetRequest merges the given environment variables into the
// secrets bundle. This is how a laptop-resident agent registers LLM API keys
// (e.g. ANTHROPIC_API_KEY) without needing a local age key.
type V1SecretsEnvSetRequest struct {
	Env map[string]string `json:"env"`
}

// V1SecretsGitSetRequest merges git credentials into the bundle. Only non-empty
// fields are applied (merge semantics); individual fields cannot be cleared via
// this endpoint.
type V1SecretsGitSetRequest struct {
	Token         string `json:"token,omitempty"`
	Username      string `json:"username,omitempty"`
	SSHPrivateKey string `json:"ssh_private_key,omitempty"`
	SSHPublicKey  string `json:"ssh_public_key,omitempty"`
	KnownHosts    string `json:"known_hosts,omitempty"`
}

// V1SecretsTailscaleSetRequest configures per-VM Tailscale enrollment. An
// authkey OR an admin_api_key is required; admin_api_key (+ optional tailnet)
// enables per-VM authkey minting at bootstrap time instead of a shared key.
type V1SecretsTailscaleSetRequest struct {
	AuthKey          string   `json:"authkey,omitempty"`
	HostnameTemplate string   `json:"hostname_template,omitempty"`
	Tags             []string `json:"tags,omitempty"`
	ExtraArgs        []string `json:"extra_args,omitempty"`
	AdminAPIKey      string   `json:"admin_api_key,omitempty"`
	Tailnet          string   `json:"tailnet,omitempty"`
}

// V1SecretsSSHKeyAddRequest adds an SSH public key under the given name.
type V1SecretsSSHKeyAddRequest struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}

// V1SecretsMutationResponse is returned by every secrets mutation and by
// GET /v1/secrets. Raw secret values are never included; see V1SecretsView.
type V1SecretsMutationResponse struct {
	Bundle  string        `json:"bundle"`
	Path    string        `json:"path,omitempty"`
	Secrets V1SecretsView `json:"secrets"`
}

// V1SecretsView is a redacted projection of the secrets bundle. Sensitive
// values are replaced with "[REDACTED]"; only key names and non-secret metadata
// are exposed so an agent can verify state without receiving the secrets.
type V1SecretsView struct {
	Env       map[string]string              `json:"env,omitempty"`
	Git       *V1SecretsGitView              `json:"git,omitempty"`
	SSH       map[string]V1SecretsSSHKeyView `json:"ssh,omitempty"`
	Tailscale *V1SecretsTailscaleView        `json:"tailscale,omitempty"`
}

// V1SecretsGitView shows which git fields are configured without their values.
type V1SecretsGitView struct {
	Token         string `json:"token,omitempty"` // "[REDACTED]" when set
	Username      string `json:"username,omitempty"`
	SSHPrivateKey string `json:"ssh_private_key,omitempty"` // "[REDACTED]" when set
	SSHPublicKey  string `json:"ssh_public_key,omitempty"`
	KnownHosts    string `json:"known_hosts,omitempty"`
}

// V1SecretsSSHKeyView shows a registered SSH public key. Public keys are not
// secret, so the key material is included verbatim.
type V1SecretsSSHKeyView struct {
	Key     string `json:"key"`
	Type    string `json:"type,omitempty"`
	Comment string `json:"comment,omitempty"`
}

// V1SecretsTailscaleView shows the Tailscale enrollment config minus secret
// values (only whether an authkey and/or admin_api_key is configured).
type V1SecretsTailscaleView struct {
	HostnameTemplate      string   `json:"hostname_template,omitempty"`
	Tags                  []string `json:"tags,omitempty"`
	ExtraArgs             []string `json:"extra_args,omitempty"`
	Tailnet               string   `json:"tailnet,omitempty"`
	AuthKeyConfigured     bool     `json:"authkey_configured"`
	AdminAPIKeyConfigured bool     `json:"admin_api_key_configured"`
}

type V1PreflightIssue struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

type V1JobCreateRequest struct {
	RepoURL              string                    `json:"repo_url"`
	Ref                  string                    `json:"ref"`
	Profile              string                    `json:"profile"`
	Task                 string                    `json:"task"`
	TestCommands         []string                  `json:"test_commands,omitempty"`
	Mode                 string                    `json:"mode"`
	TTLMinutes           *int                      `json:"ttl_minutes,omitempty"`
	Keepalive            *bool                     `json:"keepalive,omitempty"`
	WorkspaceID          *string                   `json:"workspace_id,omitempty"`
	WorkspaceCreate      *V1WorkspaceCreateRequest `json:"workspace_create,omitempty"`
	WorkspaceWaitSeconds *int                      `json:"workspace_wait_seconds,omitempty"`
	SessionID            *string                   `json:"session_id,omitempty"`
}

type V1JobValidatePlanRequest struct {
	RepoURL              string                    `json:"repo_url"`
	Ref                  string                    `json:"ref"`
	Profile              string                    `json:"profile"`
	Task                 string                    `json:"task"`
	TestCommands         []string                  `json:"test_commands,omitempty"`
	Mode                 string                    `json:"mode"`
	TTLMinutes           *int                      `json:"ttl_minutes,omitempty"`
	Keepalive            *bool                     `json:"keepalive,omitempty"`
	WorkspaceID          *string                   `json:"workspace_id,omitempty"`
	WorkspaceCreate      *V1WorkspaceCreateRequest `json:"workspace_create,omitempty"`
	WorkspaceWaitSeconds *int                      `json:"workspace_wait_seconds,omitempty"`
	SessionID            *string                   `json:"session_id,omitempty"`
}

type V1JobValidatePlan struct {
	RepoURL              string                    `json:"repo_url"`
	Ref                  string                    `json:"ref"`
	Profile              string                    `json:"profile"`
	Task                 string                    `json:"task"`
	TestCommands         []string                  `json:"test_commands,omitempty"`
	Mode                 string                    `json:"mode"`
	TTLMinutes           *int                      `json:"ttl_minutes,omitempty"`
	Keepalive            bool                      `json:"keepalive"`
	WorkspaceID          *string                   `json:"workspace_id,omitempty"`
	WorkspaceCreate      *V1WorkspaceCreateRequest `json:"workspace_create,omitempty"`
	WorkspaceWaitSeconds *int                      `json:"workspace_wait_seconds,omitempty"`
	SessionID            *string                   `json:"session_id,omitempty"`
}

type V1JobValidatePlanResponse struct {
	OK       bool               `json:"ok"`
	Errors   []V1PreflightIssue `json:"errors"`
	Warnings []V1PreflightIssue `json:"warnings"`
	Plan     *V1JobValidatePlan `json:"plan,omitempty"`
}

type V1JobResponse struct {
	Cancellation *protocol.JobCancellation `json:"cancellation,omitempty"`
	ID           string                    `json:"id"`
	RepoURL      string                    `json:"repo_url"`
	Ref          string                    `json:"ref"`
	Profile      string                    `json:"profile"`
	Task         string                    `json:"task,omitempty"`
	TestCommands []string                  `json:"test_commands,omitempty"`
	Mode         string                    `json:"mode,omitempty"`
	TTLMinutes   *int                      `json:"ttl_minutes,omitempty"`
	Keepalive    bool                      `json:"keepalive"`
	WorkspaceID  *string                   `json:"workspace_id,omitempty"`
	SessionID    *string                   `json:"session_id,omitempty"`
	Status       string                    `json:"status"`
	SandboxVMID  *int                      `json:"sandbox_vmid,omitempty"`
	Result       json.RawMessage           `json:"result,omitempty"`
	Events       []V1Event                 `json:"events,omitempty"`
	Timeline     *V1JobTimelineSummary     `json:"timeline,omitempty"`
	CreatedAt    string                    `json:"created_at"`
	UpdatedAt    string                    `json:"updated_at"`
}

type V1SandboxCreateRequest struct {
	Name       string   `json:"name"`
	Profile    string   `json:"profile"`
	Keepalive  *bool    `json:"keepalive,omitempty"`
	TTLMinutes *int     `json:"ttl_minutes,omitempty"`
	Workspace  *string  `json:"workspace_id,omitempty"`
	VMID       *int     `json:"vmid,omitempty"`
	JobID      string   `json:"job_id,omitempty"`
	Type       string   `json:"type,omitempty"`   // "vm" or "lxc"
	Image      string   `json:"image,omitempty"`  // Container image for LXC (e.g., "ubuntu:22.04")
	Prompt     string   `json:"prompt,omitempty"` // Initial agent prompt for agent-ready sandboxes
	Tags       []string `json:"tags,omitempty"`   // Integration-attachment tags (normalized, case-insensitive)
}

type V1SandboxValidatePlanRequest struct {
	Name       string   `json:"name"`
	Profile    string   `json:"profile"`
	Keepalive  *bool    `json:"keepalive,omitempty"`
	TTLMinutes *int     `json:"ttl_minutes,omitempty"`
	Workspace  *string  `json:"workspace_id,omitempty"`
	VMID       *int     `json:"vmid,omitempty"`
	JobID      string   `json:"job_id,omitempty"`
	Tags       []string `json:"tags,omitempty"`
}

type V1SandboxValidatePlan struct {
	Name       string                 `json:"name"`
	Profile    string                 `json:"profile"`
	Keepalive  bool                   `json:"keepalive"`
	TTLMinutes *int                   `json:"ttl_minutes,omitempty"`
	Workspace  *string                `json:"workspace_id,omitempty"`
	VMID       *int                   `json:"vmid,omitempty"`
	JobID      string                 `json:"job_id,omitempty"`
	Tags       []string               `json:"tags,omitempty"`
	Capacity   *V1SandboxPlanCapacity `json:"capacity,omitempty"`
}

// V1SandboxPlanCapacity is a non-reserving check of configured pool limits.
// It does not disclose allocations belonging to other sandbox scopes.
type V1SandboxPlanCapacity struct {
	Checked    bool `json:"checked"`
	Cores      int  `json:"cores"`
	MemoryMB   int  `json:"memory_mb"`
	AllowBurst bool `json:"allow_burst"`
}

type V1SandboxValidatePlanResponse struct {
	OK       bool                   `json:"ok"`
	Errors   []V1PreflightIssue     `json:"errors"`
	Warnings []V1PreflightIssue     `json:"warnings"`
	Plan     *V1SandboxValidatePlan `json:"plan,omitempty"`
}

type V1SandboxDestroyRequest struct {
	Force bool `json:"force"`
}

type V1SandboxRevertRequest struct {
	Force   bool  `json:"force"`
	Restart *bool `json:"restart,omitempty"`
}

type V1SandboxUpdateRequest struct {
	Cores    *int `json:"cores,omitempty"`
	MemoryMB *int `json:"memory_mb,omitempty"`
	// Tags replaces the sandbox's tag set in full when non-nil. Omitting it
	// leaves tags unchanged; an explicit empty slice clears them. Merge is not
	// supported to keep the lifecycle unambiguous (review M6).
	Tags *[]string `json:"tags,omitempty"`
}

type V1SandboxSnapshotCreateRequest struct {
	Name  string `json:"name"`
	Force bool   `json:"force,omitempty"`
}

type V1SandboxSnapshotRestoreRequest struct {
	Force bool `json:"force,omitempty"`
}

type V1SandboxResources struct {
	Cores    int `json:"cores,omitempty"`
	MemoryMB int `json:"memory_mb,omitempty"`
}

type V1SandboxResponse struct {
	VMID          int                        `json:"vmid"`
	Name          string                     `json:"name"`
	Profile       string                     `json:"profile"`
	Type          string                     `json:"type,omitempty"`
	Image         string                     `json:"image,omitempty"`
	Prompt        string                     `json:"prompt,omitempty"`
	Tags          []string                   `json:"tags,omitempty"`
	State         string                     `json:"state"`
	IP            string                     `json:"ip,omitempty"`
	WorkspaceID   *string                    `json:"workspace_id,omitempty"`
	Network       *V1SandboxNetwork          `json:"network,omitempty"`
	Keepalive     bool                       `json:"keepalive"`
	LeaseExpires  *string                    `json:"lease_expires_at,omitempty"`
	LastUsedAt    *string                    `json:"last_used_at,omitempty"`
	Resources     *V1SandboxResources        `json:"resources,omitempty"`
	Health        *V1SandboxLifecycleSummary `json:"health,omitempty"`
	CreatedAt     string                     `json:"created_at"`
	LastUpdatedAt string                     `json:"updated_at"`
}

type V1SandboxNetwork struct {
	Mode          string `json:"mode,omitempty"`
	Firewall      *bool  `json:"firewall,omitempty"`
	FirewallGroup string `json:"firewall_group,omitempty"`
}

type V1SandboxesResponse struct {
	Sandboxes []V1SandboxResponse `json:"sandboxes"`
}

type V1SandboxInventoryEntry struct {
	VMID          int      `json:"vmid"`
	Name          string   `json:"name,omitempty"`
	Managed       bool     `json:"managed"`
	Profile       string   `json:"profile,omitempty"`
	AgentlabState string   `json:"agentlab_state,omitempty"`
	ProxmoxStatus string   `json:"proxmox_status,omitempty"`
	AgentlabIP    string   `json:"agentlab_ip,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	TailscaleDNS  string   `json:"tailscale_dns,omitempty"`
	TailscaleIPs  []string `json:"tailscale_ips,omitempty"`
	Drift         []string `json:"drift,omitempty"`
}

type V1SandboxInventoryResponse struct {
	Sandboxes []V1SandboxInventoryEntry `json:"sandboxes"`
}

type V1SandboxReconcileRequest struct {
	Apply bool `json:"apply,omitempty"`
}

type V1SandboxReconcileResponse struct {
	DryRun     bool                      `json:"dry_run"`
	Checked    int                       `json:"checked"`
	Drifted    int                       `json:"drifted"`
	Reconciled int                       `json:"reconciled"`
	Results    []V1SandboxInventoryEntry `json:"results"`
}

type V1Profile struct {
	Name         string `json:"name"`
	TemplateVMID int    `json:"template_vmid"`
	Type         string `json:"type,omitempty"`
	Image        string `json:"image,omitempty"`
	UpdatedAt    string `json:"updated_at"`
}

type V1ProfilesResponse struct {
	Profiles []V1Profile `json:"profiles"`
}

type V1SandboxRevertResponse struct {
	Sandbox    V1SandboxResponse `json:"sandbox"`
	Restarted  bool              `json:"restarted"`
	WasRunning bool              `json:"was_running"`
	Snapshot   string            `json:"snapshot"`
}

type V1SandboxSnapshotResponse struct {
	VMID      int    `json:"vmid"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at,omitempty"`
}

type V1SandboxSnapshotsResponse struct {
	Snapshots []V1SandboxSnapshotResponse `json:"snapshots"`
}

type V1SandboxStopAllResult struct {
	VMID    int    `json:"vmid"`
	Name    string `json:"name,omitempty"`
	Profile string `json:"profile,omitempty"`
	State   string `json:"state"`
	Result  string `json:"result"`
	Error   string `json:"error,omitempty"`
}

type V1SandboxStopAllResponse struct {
	Total   int                      `json:"total"`
	Stopped int                      `json:"stopped"`
	Skipped int                      `json:"skipped"`
	Failed  int                      `json:"failed"`
	Results []V1SandboxStopAllResult `json:"results"`
}

type V1SandboxStopAllRequest struct {
	Force bool `json:"force,omitempty"`
}

type V1LeaseRenewRequest struct {
	TTLMinutes int `json:"ttl_minutes"`
}

type V1LeaseRenewResponse struct {
	VMID         int    `json:"vmid"`
	LeaseExpires string `json:"lease_expires_at"`
}

type V1WorkspaceCreateRequest struct {
	Name    string `json:"name"`
	SizeGB  int    `json:"size_gb"`
	Storage string `json:"storage,omitempty"`
}

type V1WorkspaceForkRequest struct {
	Name         string `json:"name"`
	FromSnapshot string `json:"from_snapshot,omitempty"`
}

type V1WorkspaceAttachRequest struct {
	VMID int `json:"vmid"`
}

type V1WorkspaceRebindRequest struct {
	Profile    string `json:"profile"`
	TTLMinutes *int   `json:"ttl_minutes,omitempty"`
	KeepOld    bool   `json:"keep_old,omitempty"`
}

type V1WorkspaceResponse struct {
	OwnerVMID      int    `json:"owner_vmid,omitempty"`
	AllocationName string `json:"allocation_name,omitempty"`
	ID             string `json:"id"`
	Name           string `json:"name"`
	Storage        string `json:"storage"`
	VolumeID       string `json:"volid"`
	SizeGB         int    `json:"size_gb"`
	AttachedVMID   *int   `json:"attached_vmid,omitempty"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

type V1WorkspaceLeaseClearResponse struct {
	Workspace     V1WorkspaceResponse `json:"workspace"`
	Cleared       bool                `json:"cleared"`
	PreviousOwner string              `json:"previous_owner,omitempty"`
}

type V1WorkspacesResponse struct {
	Workspaces []V1WorkspaceResponse `json:"workspaces"`
}

type V1WorkspaceSnapshotCreateRequest struct {
	Name string `json:"name"`
}

type V1WorkspaceSnapshotResponse struct {
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	BackendRef  string `json:"backend_ref"`
	CreatedAt   string `json:"created_at"`
}

type V1WorkspaceSnapshotsResponse struct {
	Snapshots []V1WorkspaceSnapshotResponse `json:"snapshots"`
}

type V1WorkspaceCheckVolume struct {
	VolumeID string `json:"volid"`
	Storage  string `json:"storage,omitempty"`
	Path     string `json:"path,omitempty"`
	Exists   bool   `json:"exists"`
}

type V1WorkspaceCheckRemediation struct {
	Action  string `json:"action"`
	Command string `json:"command,omitempty"`
	Note    string `json:"note,omitempty"`
}

type V1WorkspaceCheckFinding struct {
	Code        string                        `json:"code"`
	Severity    string                        `json:"severity"`
	Message     string                        `json:"message"`
	Details     map[string]string             `json:"details,omitempty"`
	Remediation []V1WorkspaceCheckRemediation `json:"remediation,omitempty"`
}

type V1WorkspaceCheckResponse struct {
	Workspace V1WorkspaceResponse       `json:"workspace"`
	Volume    V1WorkspaceCheckVolume    `json:"volume"`
	Findings  []V1WorkspaceCheckFinding `json:"findings"`
	CheckedAt string                    `json:"checked_at"`
}

type V1WorkspaceFSCKRequest struct {
	Repair bool `json:"repair,omitempty"`
}

type V1WorkspaceFSCKVolume struct {
	VolumeID string `json:"volid"`
	Storage  string `json:"storage,omitempty"`
	Path     string `json:"path,omitempty"`
}

type V1WorkspaceFSCKResponse struct {
	Workspace      V1WorkspaceResponse   `json:"workspace"`
	Volume         V1WorkspaceFSCKVolume `json:"volume"`
	Method         string                `json:"method"`
	Mode           string                `json:"mode"`
	Status         string                `json:"status"`
	ExitCode       int                   `json:"exit_code"`
	ExitSummary    string                `json:"exit_summary,omitempty"`
	NeedsRepair    bool                  `json:"needs_repair,omitempty"`
	RebootRequired bool                  `json:"reboot_required,omitempty"`
	Command        string                `json:"command,omitempty"`
	Output         string                `json:"output,omitempty"`
	StartedAt      string                `json:"started_at"`
	CompletedAt    string                `json:"completed_at"`
}

type V1WorkspaceRebindResponse struct {
	Workspace V1WorkspaceResponse `json:"workspace"`
	Sandbox   V1SandboxResponse   `json:"sandbox"`
	OldVMID   *int                `json:"old_vmid,omitempty"`
}

type V1SessionCreateRequest struct {
	Name            string                    `json:"name"`
	Profile         string                    `json:"profile"`
	WorkspaceID     *string                   `json:"workspace_id,omitempty"`
	WorkspaceCreate *V1WorkspaceCreateRequest `json:"workspace_create,omitempty"`
	Branch          string                    `json:"branch,omitempty"`
}

type V1SessionResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	WorkspaceID string `json:"workspace_id"`
	CurrentVMID *int   `json:"current_vmid,omitempty"`
	Profile     string `json:"profile"`
	Branch      string `json:"branch,omitempty"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

type V1SessionsResponse struct {
	Sessions []V1SessionResponse `json:"sessions"`
}

type V1SessionResumeResponse struct {
	Session   V1SessionResponse   `json:"session"`
	Workspace V1WorkspaceResponse `json:"workspace"`
	Sandbox   V1SandboxResponse   `json:"sandbox"`
	OldVMID   *int                `json:"old_vmid,omitempty"`
}

type V1SessionForkRequest struct {
	Name            string                    `json:"name"`
	Profile         string                    `json:"profile,omitempty"`
	WorkspaceID     *string                   `json:"workspace_id,omitempty"`
	WorkspaceCreate *V1WorkspaceCreateRequest `json:"workspace_create,omitempty"`
	Branch          string                    `json:"branch,omitempty"`
}

// V1ExposureCreateRequest creates an exposure. The target address is not
// caller-controlled: the daemon derives it from the referenced sandbox row
// (review F2). A request that carries target_ip is rejected by the strict
// decoder.
type V1ExposureCreateRequest struct {
	Name  string `json:"name"`
	VMID  int    `json:"vmid"`
	Port  int    `json:"port"`
	Force bool   `json:"force,omitempty"`
	URL   string `json:"url,omitempty"`
	State string `json:"state,omitempty"`
}

type V1Exposure struct {
	Name      string `json:"name"`
	VMID      int    `json:"vmid"`
	Port      int    `json:"port"`
	TargetIP  string `json:"target_ip"`
	URL       string `json:"url,omitempty"`
	State     string `json:"state"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type V1ExposuresResponse struct {
	Exposures []V1Exposure `json:"exposures"`
}

type V1Event struct {
	ID          int64           `json:"id"`
	Timestamp   string          `json:"ts"`
	Kind        string          `json:"kind"`
	Schema      int             `json:"schema_version,omitempty"`
	Stage       string          `json:"stage,omitempty"`
	SandboxVMID *int            `json:"sandbox_vmid,omitempty"`
	JobID       string          `json:"job_id,omitempty"`
	Message     string          `json:"msg,omitempty"`
	Payload     json.RawMessage `json:"json,omitempty"`
}

type V1EventsResponse struct {
	Events []V1Event `json:"events"`
	LastID int64     `json:"last_id,omitempty"`
}

type V1MessageCreateRequest struct {
	ScopeType string          `json:"scope_type"`
	ScopeID   string          `json:"scope_id"`
	Author    string          `json:"author,omitempty"`
	Kind      string          `json:"kind,omitempty"`
	Text      string          `json:"text,omitempty"`
	Payload   json.RawMessage `json:"json,omitempty"`
}

type V1Message struct {
	ID        int64           `json:"id"`
	Timestamp string          `json:"ts"`
	ScopeType string          `json:"scope_type"`
	ScopeID   string          `json:"scope_id"`
	Author    string          `json:"author,omitempty"`
	Kind      string          `json:"kind,omitempty"`
	Text      string          `json:"text,omitempty"`
	Payload   json.RawMessage `json:"json,omitempty"`
}

type V1MessagesResponse struct {
	Messages []V1Message `json:"messages"`
	LastID   int64       `json:"last_id,omitempty"`
}

type V1ArtifactMetadata struct {
	Name      string `json:"name"`
	Path      string `json:"path,omitempty"`
	SizeBytes int64  `json:"size_bytes,omitempty"`
	Sha256    string `json:"sha256,omitempty"`
	MIME      string `json:"mime,omitempty"`
}

type V1Artifact struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
	Sha256    string `json:"sha256"`
	MIME      string `json:"mime,omitempty"`
	CreatedAt string `json:"created_at"`
}

type V1ArtifactsResponse struct {
	JobID     string       `json:"job_id"`
	Artifacts []V1Artifact `json:"artifacts"`
}

type V1ArtifactUploadResponse struct {
	JobID    string             `json:"job_id"`
	Artifact V1ArtifactMetadata `json:"artifact"`
}

type V1RunnerReportRequest struct {
	JobID     string               `json:"job_id"`
	VMID      int                  `json:"vmid"`
	Status    string               `json:"status"`
	Message   string               `json:"message,omitempty"`
	Artifacts []V1ArtifactMetadata `json:"artifacts,omitempty"`
	Result    json.RawMessage      `json:"result,omitempty"`
}

type V1RunnerReportResponse struct {
	JobStatus     string `json:"job_status"`
	SandboxStatus string `json:"sandbox_status,omitempty"`
}

// Metadata API types

// MetadataIndexResponse describes available metadata endpoints.
type MetadataIndexResponse struct {
	Endpoints []MetadataEndpoint `json:"endpoints"`
}

// MetadataEndpoint describes a single metadata API endpoint.
type MetadataEndpoint struct {
	Path        string `json:"path"`
	Method      string `json:"method"`
	Description string `json:"description"`
}

// MetadataIdentityResponse returns sandbox identity information.
//
// This endpoint allows a sandbox to discover its own identity
// by querying the metadata service using its source IP address.
type MetadataIdentityResponse struct {
	VMID        int    `json:"vmid"`
	Name        string `json:"name"`
	Profile     string `json:"profile"`
	State       string `json:"state"`
	IP          string `json:"ip,omitempty"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	CreatedAt   string `json:"created_at,omitempty"`
}

// MetadataMetadataResponse returns sandbox metadata key-value pairs.
type MetadataMetadataResponse struct {
	Metadata map[string]string `json:"metadata"`
}

// MetadataSecretResponse returns a single secret value.
type MetadataSecretResponse struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Remote template contracts are shared with the CLI and trusted worker.
type V1TemplateBuildRequest = templatebuild.Plan
type V1TemplateBuild = templatebuild.Build
type V1TemplateManifest = templatebuild.Manifest
type V1TemplateCapabilities = templatebuild.Capabilities
type V1TemplateValidation = templatebuild.Validation
type V1TemplateLogs = templatebuild.Logs

// V1TemplateActivateRequest selects a profile and guards its current template.
type V1TemplateActivateRequest struct {
	Profile  string `json:"profile"`
	Expected *int   `json:"expected_template_vmid"`
}
type V1TemplateActivateResponse struct {
	Profile         string `json:"profile"`
	OldTemplateVMID int    `json:"old_template_vmid"`
	TemplateVMID    int    `json:"template_vmid"`
}

type V1WorkspaceForksResponse struct {
	Operations []protocol.WorkspaceForkOperation `json:"fork_operations"`
}
