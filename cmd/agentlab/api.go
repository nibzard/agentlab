// ABOUTME: HTTP client for communicating with agentlabd daemon over Unix socket.
// ABOUTME: Provides type-safe request/response structures and JSON serialization.

// Package main provides the HTTP client for communicating with agentlabd.
//
// The apiClient communicates with the agentlabd daemon over a Unix socket
// using HTTP. All responses are JSON-encoded.
//
// # API Client
//
// The client supports both JSON and raw HTTP operations:
//
//   - doJSON: For typical JSON request/response operations
//   - doRequest: For operations requiring custom headers or streaming responses
//
// # Error Handling
//
// API errors are returned as both HTTP status codes (>= 400) and JSON
// responses with an "error" field.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/agentlab/agentlab/internal/connection"
	"github.com/agentlab/agentlab/internal/hostidentity"
	"github.com/agentlab/agentlab/internal/protocol"
	tb "github.com/agentlab/agentlab/internal/templatebuild"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultSocketPath = "/run/agentlab/agentlabd.sock"

const (
	maxJSONOutputBytes = 4 << 20 // 4MB maximum JSON response size
)

const (
	apiErrorCodeValidationBadRequest    = "v1/validation/bad_request"
	apiErrorCodeValidationMalformedJSON = "v1/validation/malformed_json"
	apiErrorCodeAuthUnauthorized        = "v1/auth/unauthorized"
	apiErrorCodeAuthForbidden           = "v1/auth/forbidden"
	apiErrorCodeAuthMissingBearerToken  = "v1/auth/missing_bearer_token"
	apiErrorCodeAuthInvalidBearerToken  = "v1/auth/invalid_bearer_token"
	apiErrorCodeAuthRemoteAddress       = "v1/auth/remote_address_denied"
	apiErrorCodeResourceNotFound        = "v1/resource/not_found"
	apiErrorCodeConflict                = "v1/resource/conflict"
	apiErrorCodeValidationConflict      = "v1/validation/conflict"
	apiErrorCodeServerError             = "v1/internal/server_error"
	apiErrorCodeServiceUnavailable      = "v1/internal/unavailable"
	apiErrorCodeInternalError           = "v1/internal/error"
)

// apiClient is an HTTP client for communicating with agentlabd.
type apiClient struct {
	serverIdentity string
	socketPath     string
	endpoint       string
	baseURL        string
	token          string
	httpClient     *http.Client
	timeout        time.Duration
}

// apiError represents an error response from the agentlabd API.
type apiError struct {
	StorageOperation    *protocol.StorageOperation       `json:"storage_operation,omitempty"`
	WorkspaceFork       *protocol.WorkspaceForkOperation `json:"workspace_fork,omitempty"`
	WorkspaceAllocation *protocol.WorkspaceAllocation    `json:"workspace_allocation,omitempty"`
	Action              string                           `json:"action,omitempty"`
	Retryable           *bool                            `json:"retryable,omitempty"`
	Error               string                           `json:"error"`
	Code                string                           `json:"code,omitempty"`
	Message             string                           `json:"message,omitempty"`
	Details             string                           `json:"details,omitempty"`
	Verdict             *protocol.ConnectionVerdict      `json:"verdict,omitempty"`
}

type apiResponseError struct {
	StorageOperation    *protocol.StorageOperation
	WorkspaceFork       *protocol.WorkspaceForkOperation
	WorkspaceAllocation *protocol.WorkspaceAllocation
	Action              string
	Retryable           *bool
	Status              int
	ErrorID             string
	Code                string
	Message             string
	Details             string
	Verdict             *protocol.ConnectionVerdict
}

func (e apiResponseError) Error() string {
	if strings.TrimSpace(e.Message) != "" {
		return strings.TrimSpace(e.Message)
	}
	if strings.TrimSpace(e.ErrorID) != "" {
		return strings.TrimSpace(e.ErrorID)
	}
	if e.Status > 0 {
		return fmt.Sprintf("request failed with status %d", e.Status)
	}
	return "request failed"
}

func (e apiResponseError) ErrorMetadata() map[string]any {
	var metadata map[string]any
	switch e.Code {
	case "v1/auth/token_revoked", "v1/auth/token_expired":
		metadata = map[string]any{"state": "blocked", "requirement": "daemon_credential"}
	case "v1/auth/credential_status_unavailable":
		metadata = map[string]any{"state": "blocked", "requirement": "credential_status_store"}
	case "v1/auth/server_identity_mismatch", "v1/auth/server_identity_unavailable":
		metadata = map[string]any{"state": "blocked", "requirement": "verified_server_identity", "action": e.Action}
	}
	if e.Verdict != nil {
		if metadata == nil {
			metadata = map[string]any{}
		}
		metadata["verdict"] = e.Verdict
	}
	return metadata
}

// transportError wraps a transport failure with a typed connection verdict.
// Its message matches the historical wrap format so existing output and tests
// are unchanged; the verdict adds the structured classification on top.
type transportError struct {
	method  string
	path    string
	target  string
	verdict *protocol.ConnectionVerdict
	err     error
}

func (e *transportError) Error() string {
	return fmt.Sprintf("failed to request %s %s via %s: %v", e.method, e.path, e.target, e.err)
}

func (e *transportError) Unwrap() error { return e.err }

func (e *transportError) ErrorMetadata() map[string]any {
	if e.verdict == nil {
		return nil
	}
	return map[string]any{"verdict": e.verdict}
}

// classifyTransportError derives the reachability verdict from the error
// chain, never from message text. A canceled context says nothing about the
// link: the client itself aborted, so the verdict stays unknown.
func classifyTransportError(err error) *protocol.ConnectionVerdict {
	verdict := &protocol.ConnectionVerdict{
		Reachability: protocol.ReachabilityUnreachable,
		Auth:         protocol.AuthUnknown,
		Scope:        protocol.ScopeUnknown,
		Liveness:     protocol.LivenessUnknown,
	}
	if err == nil {
		return verdict
	}
	if errors.Is(err, context.Canceled) {
		verdict.Reachability = protocol.ReachabilityUnknown
		return verdict
	}
	if errors.Is(err, context.DeadlineExceeded) {
		verdict.Reachability = protocol.ReachabilityTimeout
		return verdict
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		verdict.Reachability = protocol.ReachabilityTimeout
	}
	return verdict
}

// verdictFromAPIError derives a minimal verdict from the HTTP status and error
// code when the daemon did not send one (older daemons). Status takes
// precedence: a 401 always means the credential was not accepted, even when
// the client-side code inference mislabeled it.
func verdictFromAPIError(status int, code string) *protocol.ConnectionVerdict {
	verdict := &protocol.ConnectionVerdict{
		Reachability: protocol.ReachabilityReachable,
		Auth:         protocol.AuthUnknown,
		Scope:        protocol.ScopeUnknown,
		Liveness:     protocol.LivenessUnknown,
	}
	switch {
	case status == http.StatusUnauthorized:
		switch code {
		case apiErrorCodeAuthMissingBearerToken:
			verdict.Auth = protocol.AuthMissing
		case "v1/auth/token_expired":
			verdict.Auth = protocol.AuthExpired
		case "v1/auth/token_revoked":
			verdict.Auth = protocol.AuthRevoked
		default:
			verdict.Auth = protocol.AuthInvalid
		}
	case status == http.StatusForbidden:
		// A 403 proves authorization failed. For a scope denial the
		// credential was accepted; for a source-address denial it was
		// never examined, so Auth stays unknown there.
		verdict.Scope = protocol.ScopeInsufficient
		if code != apiErrorCodeAuthRemoteAddress {
			verdict.Auth = protocol.AuthValid
		}
	}
	return verdict
}

// knownReachability reports whether v is one of the defined reachability
// values. A server-sent verdict without a usable reachability value is
// treated as absent so the derived verdict applies.
func knownReachability(v string) bool {
	switch v {
	case protocol.ReachabilityReachable, protocol.ReachabilityUnreachable, protocol.ReachabilityTimeout, protocol.ReachabilityUnknown:
		return true
	default:
		return false
	}
}

// jobCreateRequest contains parameters for creating a new job.
type jobCreateRequest struct {
	RepoURL              string                  `json:"repo_url"`
	Ref                  string                  `json:"ref,omitempty"`
	Profile              string                  `json:"profile"`
	Task                 string                  `json:"task"`
	TestCommands         []string                `json:"test_commands,omitempty"`
	Mode                 string                  `json:"mode,omitempty"`
	TTLMinutes           *int                    `json:"ttl_minutes,omitempty"`
	Keepalive            *bool                   `json:"keepalive,omitempty"`
	WorkspaceID          *string                 `json:"workspace_id,omitempty"`
	WorkspaceCreate      *workspaceCreateRequest `json:"workspace_create,omitempty"`
	WorkspaceWaitSeconds *int                    `json:"workspace_wait_seconds,omitempty"`
	SessionID            *string                 `json:"session_id,omitempty"`
}

type preflightIssue struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

type jobValidatePlanRequest struct {
	RepoURL              string                  `json:"repo_url"`
	Ref                  string                  `json:"ref,omitempty"`
	Profile              string                  `json:"profile"`
	Task                 string                  `json:"task"`
	TestCommands         []string                `json:"test_commands,omitempty"`
	Mode                 string                  `json:"mode"`
	TTLMinutes           *int                    `json:"ttl_minutes,omitempty"`
	Keepalive            *bool                   `json:"keepalive,omitempty"`
	WorkspaceID          *string                 `json:"workspace_id,omitempty"`
	WorkspaceCreate      *workspaceCreateRequest `json:"workspace_create,omitempty"`
	WorkspaceWaitSeconds *int                    `json:"workspace_wait_seconds,omitempty"`
	SessionID            *string                 `json:"session_id,omitempty"`
}

type jobValidatePlan struct {
	RepoURL              string                  `json:"repo_url"`
	Ref                  string                  `json:"ref"`
	Profile              string                  `json:"profile"`
	Task                 string                  `json:"task"`
	TestCommands         []string                `json:"test_commands,omitempty"`
	Mode                 string                  `json:"mode"`
	TTLMinutes           *int                    `json:"ttl_minutes,omitempty"`
	Keepalive            bool                    `json:"keepalive"`
	WorkspaceID          *string                 `json:"workspace_id,omitempty"`
	WorkspaceCreate      *workspaceCreateRequest `json:"workspace_create,omitempty"`
	WorkspaceWaitSeconds *int                    `json:"workspace_wait_seconds,omitempty"`
	SessionID            *string                 `json:"session_id,omitempty"`
}

type jobValidatePlanResponse struct {
	OK       bool             `json:"ok"`
	Errors   []preflightIssue `json:"errors"`
	Warnings []preflightIssue `json:"warnings"`
	Plan     *jobValidatePlan `json:"plan,omitempty"`
}

// jobResponse represents a job returned from the API.
type jobResponse struct {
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
	Events       []eventResponse           `json:"events,omitempty"`
	CreatedAt    string                    `json:"created_at"`
	UpdatedAt    string                    `json:"updated_at"`
}

// artifactInfo represents a single artifact uploaded from a sandbox.
type artifactInfo struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
	Sha256    string `json:"sha256"`
	MIME      string `json:"mime,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// artifactsResponse contains a list of artifacts for a job.
type artifactsResponse struct {
	JobID     string         `json:"job_id"`
	Artifacts []artifactInfo `json:"artifacts"`
}

// sandboxCreateRequest contains parameters for creating a new sandbox.
type sandboxCreateRequest struct {
	Name       string   `json:"name,omitempty"`
	Profile    string   `json:"profile"`
	Keepalive  *bool    `json:"keepalive,omitempty"`
	TTLMinutes *int     `json:"ttl_minutes,omitempty"`
	Workspace  *string  `json:"workspace_id,omitempty"`
	VMID       *int     `json:"vmid,omitempty"`
	JobID      string   `json:"job_id,omitempty"`
	Type       string   `json:"type,omitempty"`
	Image      string   `json:"image,omitempty"`
	Prompt     string   `json:"prompt,omitempty"`
	Tags       []string `json:"tags,omitempty"`
}

type sandboxValidatePlanRequest struct {
	Name       string   `json:"name,omitempty"`
	Profile    string   `json:"profile"`
	Keepalive  *bool    `json:"keepalive,omitempty"`
	TTLMinutes *int     `json:"ttl_minutes,omitempty"`
	Workspace  *string  `json:"workspace_id,omitempty"`
	VMID       *int     `json:"vmid,omitempty"`
	JobID      string   `json:"job_id,omitempty"`
	Tags       []string `json:"tags,omitempty"`
}

type sandboxValidatePlan struct {
	Name       string   `json:"name,omitempty"`
	Profile    string   `json:"profile"`
	Keepalive  bool     `json:"keepalive"`
	TTLMinutes *int     `json:"ttl_minutes,omitempty"`
	Workspace  *string  `json:"workspace_id,omitempty"`
	VMID       *int     `json:"vmid,omitempty"`
	JobID      string   `json:"job_id,omitempty"`
	Tags       []string `json:"tags,omitempty"`
}

type sandboxValidatePlanResponse struct {
	OK       bool                 `json:"ok"`
	Errors   []preflightIssue     `json:"errors"`
	Warnings []preflightIssue     `json:"warnings"`
	Plan     *sandboxValidatePlan `json:"plan,omitempty"`
}

// sandboxDestroyRequest contains parameters for destroying a sandbox.
type sandboxDestroyRequest struct {
	Force bool `json:"force"`
}

// sandboxRevertRequest contains parameters for reverting a sandbox to clean.
type sandboxRevertRequest struct {
	Force   bool  `json:"force"`
	Restart *bool `json:"restart,omitempty"`
}

type sandboxUpdateRequest struct {
	Cores    *int      `json:"cores,omitempty"`
	MemoryMB *int      `json:"memory_mb,omitempty"`
	Tags     *[]string `json:"tags,omitempty"`
}

type sandboxResourcesResponse struct {
	Cores    int `json:"cores,omitempty"`
	MemoryMB int `json:"memory_mb,omitempty"`
}

// sandboxResponse represents a sandbox returned from the API.
type sandboxGuestReadiness struct {
	Ready     bool   `json:"ready"`
	CheckedAt string `json:"checked_at"`
	ErrorCode string `json:"error_code,omitempty"`
}
type sandboxHealthResponse struct {
	Healthy        bool                   `json:"healthy"`
	Guest          *sandboxGuestReadiness `json:"guest,omitempty"`
	RunnerReady    bool                   `json:"runner_ready"`
	TailscaleState string                 `json:"tailscale_state,omitempty"`
	RecoveryCode   string                 `json:"recovery_code,omitempty"`
	BootstrapError string                 `json:"bootstrap_error,omitempty"`
}
type sandboxResponse struct {
	Health        *sandboxHealthResponse    `json:"health,omitempty"`
	VMID          int                       `json:"vmid"`
	Name          string                    `json:"name"`
	Profile       string                    `json:"profile"`
	Type          string                    `json:"type,omitempty"`
	Image         string                    `json:"image,omitempty"`
	Prompt        string                    `json:"prompt,omitempty"`
	Tags          []string                  `json:"tags,omitempty"`
	State         string                    `json:"state"`
	IP            string                    `json:"ip,omitempty"`
	WorkspaceID   *string                   `json:"workspace_id,omitempty"`
	Network       *sandboxNetworkResponse   `json:"network,omitempty"`
	Keepalive     bool                      `json:"keepalive"`
	LeaseExpires  *string                   `json:"lease_expires_at,omitempty"`
	LastUsedAt    *string                   `json:"last_used_at,omitempty"`
	Resources     *sandboxResourcesResponse `json:"resources,omitempty"`
	CreatedAt     string                    `json:"created_at"`
	LastUpdatedAt string                    `json:"updated_at"`
}

type sandboxNetworkResponse struct {
	Mode          string `json:"mode,omitempty"`
	Firewall      *bool  `json:"firewall,omitempty"`
	FirewallGroup string `json:"firewall_group,omitempty"`
}

// sandboxesResponse contains a list of sandboxes.
type sandboxesResponse struct {
	Sandboxes []sandboxResponse `json:"sandboxes"`
}

type sandboxInventoryEntry struct {
	VMID          int      `json:"vmid"`
	Name          string   `json:"name,omitempty"`
	Managed       bool     `json:"managed"`
	Profile       string   `json:"profile,omitempty"`
	AgentlabState string   `json:"agentlab_state,omitempty"`
	ProxmoxStatus string   `json:"proxmox_status,omitempty"`
	AgentlabIP    string   `json:"agentlab_ip,omitempty"`
	TailscaleDNS  string   `json:"tailscale_dns,omitempty"`
	TailscaleIPs  []string `json:"tailscale_ips,omitempty"`
	Drift         []string `json:"drift,omitempty"`
}

type sandboxInventoryResponse struct {
	Sandboxes []sandboxInventoryEntry `json:"sandboxes"`
}

type sandboxReconcileRequest struct {
	Apply bool `json:"apply,omitempty"`
}

type sandboxReconcileResponse struct {
	DryRun     bool                    `json:"dry_run"`
	Checked    int                     `json:"checked"`
	Drifted    int                     `json:"drifted"`
	Reconciled int                     `json:"reconciled"`
	Results    []sandboxInventoryEntry `json:"results"`
}

// profileResponse represents a profile returned from the API.
type profileResponse struct {
	Name         string `json:"name"`
	TemplateVMID int    `json:"template_vmid"`
	UpdatedAt    string `json:"updated_at"`
}

// profilesResponse contains a list of profiles.
type profilesResponse struct {
	Profiles []profileResponse `json:"profiles"`
}

// statusArtifactsResponse represents artifact storage status in the status summary.
type statusArtifactsResponse struct {
	Root       string `json:"root,omitempty"`
	TotalBytes uint64 `json:"total_bytes,omitempty"`
	FreeBytes  uint64 `json:"free_bytes,omitempty"`
	UsedBytes  uint64 `json:"used_bytes,omitempty"`
	Error      string `json:"error,omitempty"`
}

// statusMetricsResponse represents metrics listener status.
type statusMetricsResponse struct {
	Enabled bool `json:"enabled"`
}

type statusSkillBundleResponse struct {
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
}

// statusResponse represents the control plane status summary.
type statusResponse struct {
	SandboxHealth       map[string]json.RawMessage `json:"sandbox_health,omitempty"`
	JobTimelines        map[string]json.RawMessage `json:"job_timelines,omitempty"`
	RecentFailureDigest []json.RawMessage          `json:"recent_failure_digest,omitempty"`
	APISchemaVersion    int                        `json:"api_schema_version"`
	EventSchemaVersion  int                        `json:"event_schema_version"`
	Sandboxes           map[string]int             `json:"sandboxes"`
	Jobs                map[string]int             `json:"jobs"`
	NetworkModes        map[string]int             `json:"network_modes,omitempty"`
	Artifacts           statusArtifactsResponse    `json:"artifacts"`
	Metrics             statusMetricsResponse      `json:"metrics"`
	SkillBundle         statusSkillBundleResponse  `json:"skill_bundle"`
	RecentFailures      []eventResponse            `json:"recent_failures"`
}

type hostResponse struct {
	ServerIdentity string          `json:"server_identity,omitempty"`
	GuestRecovery  json.RawMessage `json:"guest_recovery,omitempty"`
	Version        string          `json:"version"`
	AgentSubnet    string          `json:"agent_subnet,omitempty"`
	TailscaleDNS   string          `json:"tailscale_dns,omitempty"`
}

// sandboxRevertResponse contains the result of a revert operation.
type sandboxRevertResponse struct {
	Sandbox    sandboxResponse `json:"sandbox"`
	Restarted  bool            `json:"restarted"`
	WasRunning bool            `json:"was_running"`
	Snapshot   string          `json:"snapshot"`
}

type sandboxSnapshotCreateRequest struct {
	Name  string `json:"name"`
	Force bool   `json:"force,omitempty"`
}

type sandboxSnapshotRestoreRequest struct {
	Force bool `json:"force,omitempty"`
}

type sandboxSnapshotResponse struct {
	VMID      int    `json:"vmid"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at,omitempty"`
}

type sandboxSnapshotsResponse struct {
	Snapshots []sandboxSnapshotResponse `json:"snapshots"`
}

type sandboxStopAllResult struct {
	VMID    int    `json:"vmid"`
	Name    string `json:"name,omitempty"`
	Profile string `json:"profile,omitempty"`
	State   string `json:"state"`
	Result  string `json:"result"`
	Error   string `json:"error,omitempty"`
}

type sandboxStopAllResponse struct {
	Total   int                    `json:"total"`
	Stopped int                    `json:"stopped"`
	Skipped int                    `json:"skipped"`
	Failed  int                    `json:"failed"`
	Results []sandboxStopAllResult `json:"results"`
}

type sandboxStopAllRequest struct {
	Force bool `json:"force,omitempty"`
}

// leaseRenewRequest contains parameters for renewing a sandbox lease.
type leaseRenewRequest struct {
	TTLMinutes int `json:"ttl_minutes"`
}

// leaseRenewResponse contains the result of a lease renewal.
type leaseRenewResponse struct {
	VMID         int    `json:"vmid"`
	LeaseExpires string `json:"lease_expires_at"`
}

// pruneResponse contains the result of a prune operation.
type pruneResponse struct {
	Count int `json:"count"`
}

// workspaceCreateRequest contains parameters for creating a workspace.
type workspaceCreateRequest struct {
	Name    string `json:"name"`
	SizeGB  int    `json:"size_gb"`
	Storage string `json:"storage,omitempty"`
}

// workspaceForkRequest contains parameters for forking a workspace.
type workspaceForkRequest struct {
	Name         string `json:"name"`
	FromSnapshot string `json:"from_snapshot,omitempty"`
}

// workspaceAttachRequest contains parameters for attaching a workspace.
type workspaceAttachRequest struct {
	VMID int `json:"vmid"`
}

// workspaceRebindRequest contains parameters for rebinding a workspace to a new sandbox.
type workspaceRebindRequest struct {
	Profile    string `json:"profile"`
	TTLMinutes *int   `json:"ttl_minutes,omitempty"`
	KeepOld    bool   `json:"keep_old,omitempty"`
}

// workspaceResponse represents a workspace returned from the API.
type workspaceResponse struct {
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

type workspaceLeaseClearResponse struct {
	Workspace     workspaceResponse `json:"workspace"`
	Cleared       bool              `json:"cleared"`
	PreviousOwner string            `json:"previous_owner,omitempty"`
}

// workspacesResponse contains a list of workspaces.
type workspacesResponse struct {
	Workspaces []workspaceResponse `json:"workspaces"`
}

type workspaceSnapshotCreateRequest struct {
	Name string `json:"name"`
}

type workspaceSnapshotResponse struct {
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	BackendRef  string `json:"backend_ref"`
	CreatedAt   string `json:"created_at"`
}

type workspaceSnapshotsResponse struct {
	Snapshots []workspaceSnapshotResponse `json:"snapshots"`
}

// workspaceRebindResponse contains the result of a workspace rebind operation.
type workspaceRebindResponse struct {
	Workspace workspaceResponse `json:"workspace"`
	Sandbox   sandboxResponse   `json:"sandbox"`
	OldVMID   *int              `json:"old_vmid,omitempty"`
}

// sessionCreateRequest contains parameters for creating a session.
type sessionCreateRequest struct {
	Name            string                  `json:"name"`
	Profile         string                  `json:"profile"`
	WorkspaceID     *string                 `json:"workspace_id,omitempty"`
	WorkspaceCreate *workspaceCreateRequest `json:"workspace_create,omitempty"`
	Branch          string                  `json:"branch,omitempty"`
}

// sessionResponse represents a session returned from the API.
type sessionResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	WorkspaceID string `json:"workspace_id"`
	CurrentVMID *int   `json:"current_vmid,omitempty"`
	Profile     string `json:"profile"`
	Branch      string `json:"branch,omitempty"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// sessionsResponse contains a list of sessions.
type sessionsResponse struct {
	Sessions []sessionResponse `json:"sessions"`
}

// sessionResumeResponse contains the result of a session resume operation.
type sessionResumeResponse struct {
	Session   sessionResponse   `json:"session"`
	Workspace workspaceResponse `json:"workspace"`
	Sandbox   sandboxResponse   `json:"sandbox"`
	OldVMID   *int              `json:"old_vmid,omitempty"`
}

// sessionForkRequest contains parameters for forking a session.
type sessionForkRequest struct {
	Name            string                  `json:"name"`
	Profile         string                  `json:"profile,omitempty"`
	WorkspaceID     *string                 `json:"workspace_id,omitempty"`
	WorkspaceCreate *workspaceCreateRequest `json:"workspace_create,omitempty"`
	Branch          string                  `json:"branch,omitempty"`
}

type workspaceCheckVolume struct {
	VolumeID string `json:"volid"`
	Storage  string `json:"storage,omitempty"`
	Path     string `json:"path,omitempty"`
	Exists   bool   `json:"exists"`
}

type workspaceCheckRemediation struct {
	Action  string `json:"action"`
	Command string `json:"command,omitempty"`
	Note    string `json:"note,omitempty"`
}

type workspaceCheckFinding struct {
	Code        string                      `json:"code"`
	Severity    string                      `json:"severity"`
	Message     string                      `json:"message"`
	Details     map[string]string           `json:"details,omitempty"`
	Remediation []workspaceCheckRemediation `json:"remediation,omitempty"`
}

type workspaceCheckResponse struct {
	Workspace workspaceResponse       `json:"workspace"`
	Volume    workspaceCheckVolume    `json:"volume"`
	Findings  []workspaceCheckFinding `json:"findings"`
	CheckedAt string                  `json:"checked_at"`
}

type workspaceFsckRequest struct {
	Repair bool `json:"repair,omitempty"`
}

type workspaceFsckVolume struct {
	VolumeID string `json:"volid"`
	Storage  string `json:"storage,omitempty"`
	Path     string `json:"path,omitempty"`
}

type workspaceFsckResponse struct {
	Workspace      workspaceResponse   `json:"workspace"`
	Volume         workspaceFsckVolume `json:"volume"`
	Method         string              `json:"method"`
	Mode           string              `json:"mode"`
	Status         string              `json:"status"`
	ExitCode       int                 `json:"exit_code"`
	ExitSummary    string              `json:"exit_summary,omitempty"`
	NeedsRepair    bool                `json:"needs_repair,omitempty"`
	RebootRequired bool                `json:"reboot_required,omitempty"`
	Command        string              `json:"command,omitempty"`
	Output         string              `json:"output,omitempty"`
	StartedAt      string              `json:"started_at"`
	CompletedAt    string              `json:"completed_at"`
}

// exposureCreateRequest contains parameters for creating a new exposure.
type exposureCreateRequest struct {
	Name  string `json:"name"`
	VMID  int    `json:"vmid"`
	Port  int    `json:"port"`
	Force bool   `json:"force,omitempty"`
}

// exposureResponse represents an exposure returned from the API.
type exposureResponse struct {
	Name      string `json:"name"`
	VMID      int    `json:"vmid"`
	Port      int    `json:"port"`
	URL       string `json:"url,omitempty"`
	State     string `json:"state"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// exposuresResponse contains a list of exposures.
type exposuresResponse struct {
	Exposures []exposureResponse `json:"exposures"`
}

// eventResponse represents a single event from a sandbox.
type eventResponse struct {
	ID          int64           `json:"id"`
	Timestamp   string          `json:"ts"`
	Kind        string          `json:"kind"`
	SandboxVMID *int            `json:"sandbox_vmid,omitempty"`
	JobID       string          `json:"job_id,omitempty"`
	Message     string          `json:"msg,omitempty"`
	Payload     json.RawMessage `json:"json,omitempty"`
}

// eventsResponse contains a list of sandbox events.
type eventsResponse struct {
	Events []eventResponse `json:"events"`
	LastID int64           `json:"last_id,omitempty"`
}

type messageCreateRequest struct {
	ScopeType string          `json:"scope_type"`
	ScopeID   string          `json:"scope_id"`
	Author    string          `json:"author,omitempty"`
	Kind      string          `json:"kind,omitempty"`
	Text      string          `json:"text,omitempty"`
	Payload   json.RawMessage `json:"json,omitempty"`
}

type messageResponse struct {
	ID        int64           `json:"id"`
	Timestamp string          `json:"ts"`
	ScopeType string          `json:"scope_type"`
	ScopeID   string          `json:"scope_id"`
	Author    string          `json:"author,omitempty"`
	Kind      string          `json:"kind,omitempty"`
	Text      string          `json:"text,omitempty"`
	Payload   json.RawMessage `json:"json,omitempty"`
}

type messagesResponse struct {
	Messages []messageResponse `json:"messages"`
	LastID   int64             `json:"last_id,omitempty"`
}

// newAPIClient creates a new API client for communicating with agentlabd.
// The client uses HTTP over a Unix socket or a remote HTTP endpoint.
func newAPIClient(opts clientOptions, timeout time.Duration) *apiClient {
	baseURL, client := connection.Transport(opts.Endpoint, opts.SocketPath, 0)
	socket := opts.SocketPath
	if socket == "" {
		socket = defaultSocketPath
	}
	if opts.Endpoint != "" {
		socket = ""
	}
	identity := ""
	if opts.Endpoint != "" {
		identity = opts.ServerIdentity
	}
	return &apiClient{serverIdentity: identity, endpoint: strings.TrimRight(strings.TrimSpace(opts.Endpoint), "/"), socketPath: socket, baseURL: baseURL, token: strings.TrimSpace(opts.Token), httpClient: client, timeout: timeout}
}

func endpointRedirectError() error {
	return &blockedRequirement{Code: "endpoint_redirect", Requirement: "verified_server_identity", Action: "use the verified server endpoint directly; redirects cannot change the selected server"}
}

func (c *apiClient) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	if c.serverIdentity != "" && path != "/v1/capabilities" {
		if _, err := fetchCapabilities(ctx, c); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if c.endpoint != "" && c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.serverIdentity != "" {
		req.Header.Set(hostidentity.RequestHeader, c.serverIdentity)
	}
	return req, nil
}

func endpointPath(base string, segments ...string) (string, error) {
	base = strings.TrimSpace(base)
	if base == "" {
		return "", errors.New("endpoint base path is required")
	}
	if strings.ContainsAny(base, "?#") {
		return "", fmt.Errorf("endpoint base path must not include query or fragment")
	}
	if !strings.HasPrefix(base, "/") {
		base = "/" + base
	}
	base = strings.TrimRight(base, "/")
	if len(segments) == 0 {
		return base, nil
	}
	escaped := make([]string, 0, len(segments))
	for _, segment := range segments {
		value, err := sanitizePathSegment(segment)
		if err != nil {
			return "", err
		}
		escaped = append(escaped, value)
	}
	return base + "/" + strings.Join(escaped, "/"), nil
}

func sanitizePathSegment(segment string) (string, error) {
	if segment == "" {
		return "", errors.New("path segment is required")
	}
	if segment == "." || segment == ".." {
		return "", fmt.Errorf("invalid path segment %q", segment)
	}
	if strings.Contains(segment, "/") || strings.Contains(segment, "\\") {
		return "", fmt.Errorf("invalid path segment %q", segment)
	}
	for _, r := range segment {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("invalid path segment %q", segment)
		}
	}
	escaped := url.PathEscape(segment)
	if escaped == "" {
		return "", fmt.Errorf("invalid path segment %q", segment)
	}
	return escaped, nil
}

// doJSON sends an HTTP request with a JSON payload and returns the JSON response.
// It handles timeout, request serialization, and error parsing.
func (c *apiClient) doJSON(ctx context.Context, method, path string, payload any) ([]byte, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var body io.Reader
	if payload != nil {
		buf := &bytes.Buffer{}
		enc := json.NewEncoder(buf)
		if err := enc.Encode(payload); err != nil {
			return nil, err
		}
		body = buf
	}
	req, err := c.newRequest(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost && path == "/v1/template-builds" {
		if p, ok := payload.(tb.Plan); ok {
			req.Header.Set("Idempotency-Key", p.RequestID)
		}
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &transportError{method: method, path: path, target: c.target(), verdict: classifyTransportError(err), err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, endpointRedirectError()
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONOutputBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, parseAPIError(resp.StatusCode, data)
	}
	return data, nil
}

// doRequest sends an HTTP request with a raw body and custom headers.
// Returns the raw HTTP response for streaming operations.
func (c *apiClient) doRequest(ctx context.Context, method, path string, body io.Reader, headers map[string]string) (*http.Response, error) {
	ctx, cancel := c.withTimeout(ctx)
	keepBody := false
	defer func() {
		if !keepBody {
			cancel()
		}
	}()
	req, err := c.newRequest(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	for key, value := range headers {
		if strings.TrimSpace(key) == "" {
			continue
		}
		if c.serverIdentity != "" && strings.EqualFold(key, hostidentity.RequestHeader) && value != c.serverIdentity {
			return nil, &blockedRequirement{Code: "server_identity_override", Requirement: "verified_server_identity", Action: "preserve the request identity bound to the selected context"}
		}
		req.Header.Set(key, value)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &transportError{method: method, path: path, target: c.target(), verdict: classifyTransportError(err), err: err}
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		_ = resp.Body.Close()
		return nil, endpointRedirectError()
	}
	if resp.StatusCode >= 400 {
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxJSONOutputBytes))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("request failed with status %d", resp.StatusCode)
		}
		return nil, parseAPIError(resp.StatusCode, data)
	}
	resp.Body = &requestBody{ReadCloser: resp.Body, cancel: cancel}
	keepBody = true
	return resp, nil
}

type requestBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *requestBody) Read(data []byte) (int, error) {
	n, err := b.ReadCloser.Read(data)
	if err != nil {
		b.cancel()
	}
	return n, err
}

func (b *requestBody) Close() error { err := b.ReadCloser.Close(); b.cancel(); return err }

// parseAPIError converts an HTTP error response into an error.
// It attempts to parse the response as JSON and extract the error message.
func parseAPIError(status int, data []byte) error {
	if len(data) > 0 {
		var apiErr apiError
		if err := json.Unmarshal(data, &apiErr); err == nil {
			msg := strings.TrimSpace(apiErr.Message)
			if msg == "" {
				msg = strings.TrimSpace(apiErr.Error)
			}
			if msg != "" {
				code := strings.TrimSpace(apiErr.Code)
				if code == "" {
					code = apiErrorCode(status, msg)
				}
				verdict := apiErr.Verdict
				if verdict == nil || !knownReachability(verdict.Reachability) {
					verdict = verdictFromAPIError(status, code)
				}
				return apiResponseError{
					StorageOperation: apiErr.StorageOperation, WorkspaceFork: apiErr.WorkspaceFork, Action: apiErr.Action, Retryable: apiErr.Retryable, WorkspaceAllocation: apiErr.WorkspaceAllocation,
					Status:  status,
					ErrorID: strings.TrimSpace(apiErr.Error),
					Code:    code,
					Message: msg,
					Details: strings.TrimSpace(apiErr.Details),
					Verdict: verdict,
				}
			}
		}
	}
	msg := fmt.Sprintf("request failed with status %d", status)
	return apiResponseError{
		Status:  status,
		ErrorID: msg,
		Code:    apiErrorCode(status, ""),
		Message: msg,
	}
}

func apiErrorCode(status int, message string) string {
	normalized := strings.TrimSpace(strings.ToLower(message))
	switch {
	case strings.Contains(normalized, "invalid request body"):
		return apiErrorCodeValidationMalformedJSON
	case strings.Contains(normalized, "unexpected trailing data"):
		return apiErrorCodeValidationMalformedJSON
	case strings.Contains(normalized, "request body is required"):
		return apiErrorCodeValidationBadRequest
	case strings.Contains(normalized, "invalid json"):
		return apiErrorCodeValidationMalformedJSON
	case strings.Contains(normalized, "malformed"):
		return apiErrorCodeValidationMalformedJSON
	case strings.Contains(normalized, "missing bearer token"):
		return apiErrorCodeAuthMissingBearerToken
	case strings.Contains(normalized, "invalid bearer token"):
		return apiErrorCodeAuthInvalidBearerToken
	case strings.Contains(normalized, "forbidden"):
		return apiErrorCodeAuthForbidden
	case strings.Contains(normalized, "remote address not allowed"):
		return apiErrorCodeAuthRemoteAddress
	case strings.Contains(normalized, "not found"):
		return apiErrorCodeResourceNotFound
	case strings.Contains(normalized, "conflict"):
		return apiErrorCodeValidationConflict
	case strings.Contains(normalized, "already exists"):
		return apiErrorCodeConflict
	case strings.Contains(normalized, "is required") ||
		strings.Contains(normalized, "must be") ||
		strings.Contains(normalized, "invalid value") ||
		strings.Contains(normalized, "invalid state"):
		return apiErrorCodeValidationBadRequest
	}

	switch status {
	case http.StatusBadRequest:
		return apiErrorCodeValidationBadRequest
	case http.StatusUnauthorized:
		return apiErrorCodeAuthUnauthorized
	case http.StatusForbidden:
		return apiErrorCodeAuthForbidden
	case http.StatusNotFound:
		return apiErrorCodeResourceNotFound
	case http.StatusConflict:
		return apiErrorCodeConflict
	case http.StatusServiceUnavailable:
		return apiErrorCodeServiceUnavailable
	case http.StatusInternalServerError:
		return apiErrorCodeServerError
	default:
		if status >= http.StatusInternalServerError {
			return apiErrorCodeServerError
		}
		return apiErrorCodeInternalError
	}
}

func (c *apiClient) target() string {
	if c == nil {
		return ""
	}
	if strings.TrimSpace(c.endpoint) != "" {
		return c.endpoint
	}
	return c.socketPath
}

// withTimeout adds the client's timeout to the context if configured.
func (c *apiClient) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if c == nil || c.timeout <= 0 {
		return ctx, func() {}
	}
	if deadline, ok := ctx.Deadline(); ok {
		// Respect existing deadlines by taking the earlier of the current deadline and (now + c.timeout).
		timeoutDeadline := time.Now().Add(c.timeout)
		if timeoutDeadline.Before(deadline) {
			return context.WithDeadline(ctx, timeoutDeadline)
		}
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, c.timeout)
}

// prettyPrintJSON formats JSON data with indentation and writes it to the writer.
func prettyPrintJSON(w io.Writer, data []byte) error {
	var out bytes.Buffer
	if err := json.Indent(&out, data, "", "  "); err != nil {
		_, err = w.Write(data)
		return err
	}
	out.WriteByte('\n')
	_, err := w.Write(out.Bytes())
	return err
}
