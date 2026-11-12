package protocol

// ConnectionVerdict types why a request to the daemon failed along four
// orthogonal dimensions so clients and agents can branch on structured
// values instead of parsing error message text.
//
// Every dimension is always present when a verdict is emitted; use the
// "unknown" value when a dimension was not probed or cannot be decided.
// The verdict answers "what failed", not "why" in detail: pair it with the
// error code and message for the specific cause.
type ConnectionVerdict struct {
	// Reachability reports whether the transport reached the daemon.
	Reachability string `json:"reachability"`
	// Auth reports the credential decision for the request.
	Auth string `json:"auth"`
	// Scope reports the authorization decision. It covers token scope and
	// source-address admission denials; Auth tells them apart (valid points
	// to token scope, unknown to source-address policy) and the error code
	// names the specific denial.
	Scope string `json:"scope"`
	// Liveness reports the sandbox target state when one was probed.
	Liveness string `json:"liveness"`
}

// Reachability values. Unknown means the transport outcome was not decided:
// for example a client-side cancel or an unclassified failure.
const (
	ReachabilityReachable   = "reachable"
	ReachabilityUnreachable = "unreachable"
	ReachabilityTimeout     = "timeout"
	ReachabilityUnknown     = "unknown"
)

// Auth values.
const (
	AuthValid   = "valid"
	AuthMissing = "missing"
	AuthInvalid = "invalid"
	AuthExpired = "expired"
	AuthRevoked = "revoked"
	AuthUnknown = "unknown"
)

// Scope values.
const (
	ScopeSufficient   = "sufficient"
	ScopeInsufficient = "insufficient"
	ScopeUnknown      = "unknown"
)

// Liveness values. Booting is synthesized from the daemon state machine, not
// the Proxmox backend, which only reports running, stopped, or unknown.
const (
	LivenessRunning = "running"
	LivenessStopped = "stopped"
	LivenessBooting = "booting"
	LivenessUnknown = "unknown"
)

// UnknownVerdict returns a verdict with every dimension set to "unknown".
func UnknownVerdict() ConnectionVerdict {
	return ConnectionVerdict{
		Reachability: ReachabilityUnknown,
		Auth:         AuthUnknown,
		Scope:        ScopeUnknown,
		Liveness:     LivenessUnknown,
	}
}
