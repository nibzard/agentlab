// ABOUTME: The agentlab doctor command runs typed diagnostics against the daemon.
// ABOUTME: doctor reachability probes the connection and prints a four-value verdict.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/agentlab/agentlab/internal/protocol"
)

func runDoctorCommand(ctx context.Context, args []string, base commonFlags) error {
	if len(args) == 0 {
		if !base.jsonOutput {
			printDoctorUsage()
			return nil
		}
		return newUsageError(errors.New("doctor command is required"), false)
	}
	if isHelpToken(args[0]) {
		printDoctorUsage()
		return errHelp
	}
	switch args[0] {
	case "reachability":
		return runDoctorReachability(ctx, args[1:], base)
	default:
		return unknownSubcommandError("doctor", args[0], []string{"reachability"})
	}
}

func printDoctorUsage() {
	fmt.Fprintln(os.Stdout, "Usage: agentlab doctor reachability [--sandbox <vmid>]")
}

// doctorServerInfo describes the daemon that answered the probe.
type doctorServerInfo struct {
	Version             string `json:"version,omitempty"`
	ServerIdentity      string `json:"server_identity,omitempty"`
	AuthorizationMethod string `json:"authorization_method,omitempty"`
}

// doctorReachabilityResult is the full probe output.
type doctorReachabilityResult struct {
	Target  string                     `json:"target"`
	Verdict protocol.ConnectionVerdict `json:"verdict"`
	Detail  string                     `json:"detail,omitempty"`
	Server  *doctorServerInfo          `json:"server,omitempty"`
}

func runDoctorReachability(ctx context.Context, args []string, base commonFlags) error {
	fs := newFlagSet("doctor reachability")
	opts := base
	opts.bind(fs)
	var sandboxVMID int
	fs.IntVar(&sandboxVMID, "sandbox", 0, "sandbox VMID to also probe for liveness")
	help := bindHelpFlag(fs)
	if err := parseFlags(fs, args, printDoctorUsage, help, opts.jsonOutput); err != nil {
		return err
	}
	sandboxSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "sandbox" {
			sandboxSet = true
		}
	})
	if sandboxSet && sandboxVMID <= 0 {
		return newUsageError(errors.New("--sandbox must be a positive VMID"), true)
	}

	client, err := apiClientFromFlags(opts)
	if err != nil {
		return err
	}

	result := doctorReachabilityResult{Target: client.target()}
	result.Verdict = protocol.UnknownVerdict()
	refused := ""

	payload, err := client.doJSON(ctx, http.MethodGet, "/v1/capabilities", nil)
	switch {
	case err == nil:
		result.Verdict = protocol.ConnectionVerdict{
			Reachability: protocol.ReachabilityReachable,
			Auth:         protocol.AuthUnknown,
			Scope:        protocol.ScopeUnknown,
			Liveness:     protocol.LivenessUnknown,
		}
		// A 200 on the authenticated endpoint transport means a credential
		// was presented, accepted, and authorized. The trusted local socket
		// bypasses auth, so its credential dimensions stay unknown.
		if client.endpoint != "" {
			result.Verdict.Auth = protocol.AuthValid
			result.Verdict.Scope = protocol.ScopeSufficient
		}
		var caps protocol.Capabilities
		if jsonErr := json.Unmarshal(payload, &caps); jsonErr != nil {
			result.Detail = "capabilities response is not valid JSON: " + jsonErr.Error()
			refused = "malformed capabilities response"
		} else {
			result.Server = &doctorServerInfo{Version: caps.Version, ServerIdentity: caps.ServerIdentity, AuthorizationMethod: caps.Authorization.Method}
			if !caps.Compatible() {
				result.Detail = fmt.Sprintf("incompatible server: protocol_version=%d api_schema_version=%d", caps.ProtocolVersion, caps.APISchemaVersion)
				refused = "incompatible server"
			}
			// The capabilities probe skips the client-side identity preflight
			// every other request runs, so check the binding here: a green
			// probe against the wrong server is worse than a red one.
			if client.serverIdentity != "" && caps.ServerIdentity != "" && client.serverIdentity != caps.ServerIdentity {
				result.Detail = fmt.Sprintf("server identity mismatch: context pins %s but %s answered", client.serverIdentity, caps.ServerIdentity)
				refused = "server identity mismatch"
			}
		}
	case isTransportFailure(err):
		var transport *transportError
		if errors.As(err, &transport) && transport.verdict != nil {
			result.Verdict = *transport.verdict
		}
		result.Detail = err.Error()
	default:
		var apiErr apiResponseError
		if errors.As(err, &apiErr) {
			if apiErr.Verdict != nil {
				result.Verdict = *apiErr.Verdict
			} else {
				result.Verdict = *verdictFromAPIError(apiErr.Status, apiErr.Code)
			}
			result.Detail = apiErr.Error()
			// A decisive refusal the daemon reported about itself (identity,
			// credential status) must fail the probe even when no verdict
			// dimension is a definite negative.
			switch apiErr.Code {
			case "v1/auth/server_identity_mismatch", "v1/auth/server_identity_unavailable":
				refused = "server identity mismatch"
			case "v1/auth/credential_status_unavailable":
				refused = "credential status unavailable"
			}
		} else {
			result.Detail = err.Error()
		}
	}

	if sandboxVMID > 0 && result.Verdict.Reachability == protocol.ReachabilityReachable && result.Verdict.Auth != protocol.AuthMissing && result.Verdict.Auth != protocol.AuthInvalid {
		result.Verdict.Liveness = probeSandboxLiveness(ctx, client, sandboxVMID, &result.Detail)
	}

	if opts.jsonOutput {
		data, marshalErr := json.Marshal(result)
		if marshalErr != nil {
			return marshalErr
		}
		if err := prettyPrintJSON(os.Stdout, data); err != nil {
			return err
		}
	} else {
		printDoctorReachability(os.Stdout, result)
	}

	reason := reachabilityFailure(result.Verdict)
	if reason == "" {
		reason = refused
	}
	if reason != "" {
		if opts.jsonOutput {
			return newPrintedJSONOnlyError(fmt.Errorf("reachability check failed: %s: %w", reason, probeError(err)))
		}
		return newCLIError("reachability check failed: "+reason, "agentlab connect --help",
			"run agentlab doctor reachability --json for the structured verdict")
	}
	return nil
}

// isTransportFailure reports whether err is a transport-level failure, as
// opposed to an HTTP response the daemon returned.
func isTransportFailure(err error) bool {
	var transport *transportError
	return errors.As(err, &transport)
}

// probeError keeps the underlying probe failure in the returned error chain
// so callers can inspect the typed verdict; nil when the daemon answered.
func probeError(err error) error {
	if err == nil {
		return errors.New("daemon response")
	}
	return err
}

// probeSandboxLiveness asks the daemon for the sandbox and derives the
// liveness verdict from the daemon state machine, never from silence:
// a stopped answer is ground truth, an uncertain answer stays unknown.
func probeSandboxLiveness(ctx context.Context, client *apiClient, vmid int, detail *string) string {
	payload, err := client.doJSON(ctx, http.MethodGet, "/v1/sandboxes/"+strconv.Itoa(vmid), nil)
	if err != nil {
		var apiErr apiResponseError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
			if detail != nil && *detail == "" {
				*detail = fmt.Sprintf("sandbox %d not found", vmid)
			}
			return protocol.LivenessUnknown
		}
		if detail != nil && *detail == "" {
			*detail = err.Error()
		}
		return protocol.LivenessUnknown
	}
	var resp struct {
		State  string `json:"state"`
		Health *struct {
			Guest *struct {
				Ready     bool   `json:"ready"`
				ErrorCode string `json:"error_code"`
			} `json:"guest"`
		} `json:"health"`
	}
	if err := json.Unmarshal(payload, &resp); err != nil {
		return protocol.LivenessUnknown
	}
	guestReady := resp.Health != nil && resp.Health.Guest != nil && resp.Health.Guest.Ready
	errorCode := ""
	if resp.Health != nil && resp.Health.Guest != nil {
		errorCode = resp.Health.Guest.ErrorCode
	}
	liveness := livenessFromSandboxState(resp.State, guestReady)
	if detail != nil && *detail == "" && errorCode != "" {
		*detail = fmt.Sprintf("sandbox %d state %s: %s", vmid, resp.State, errorCode)
	}
	return liveness
}

// livenessFromSandboxState maps the daemon sandbox state to a liveness
// verdict. Only definite power-off states report stopped: failure states do
// not imply the VM is off. A running or ready state without a ready guest
// reports unknown, not booting: the guest may have finished booting long ago
// and died, which silence cannot distinguish from a slow boot.
func livenessFromSandboxState(state string, guestReady bool) string {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "RUNNING", "READY":
		if guestReady {
			return protocol.LivenessRunning
		}
		return protocol.LivenessUnknown
	case "REQUESTED", "PROVISIONING", "BOOTING":
		return protocol.LivenessBooting
	case "STOPPED", "SUSPENDED", "COMPLETED", "DESTROYED":
		return protocol.LivenessStopped
	default:
		return protocol.LivenessUnknown
	}
}

// reachabilityFailure names the first failed dimension, or "" when the probe
// passed. A definite negative verdict (unreachable, timeout, or an auth value
// other than valid/unknown) fails the probe; unknown answers do not, so the
// trusted local socket passes. Liveness is reported information and never
// fails the probe.
func reachabilityFailure(verdict protocol.ConnectionVerdict) string {
	switch {
	case verdict.Reachability != protocol.ReachabilityReachable:
		return verdict.Reachability
	case verdict.Auth != protocol.AuthValid && verdict.Auth != protocol.AuthUnknown:
		return "auth " + verdict.Auth
	case verdict.Scope == protocol.ScopeInsufficient:
		return "scope " + verdict.Scope
	default:
		return ""
	}
}

func printDoctorReachability(w io.Writer, result doctorReachabilityResult) {
	fmt.Fprintf(w, "target:        %s\n", result.Target)
	fmt.Fprintf(w, "reachability:  %s\n", result.Verdict.Reachability)
	fmt.Fprintf(w, "auth:          %s\n", result.Verdict.Auth)
	fmt.Fprintf(w, "scope:         %s\n", result.Verdict.Scope)
	fmt.Fprintf(w, "liveness:      %s\n", result.Verdict.Liveness)
	if result.Server != nil {
		parts := []string{}
		if result.Server.Version != "" {
			parts = append(parts, "version "+result.Server.Version)
		}
		if result.Server.AuthorizationMethod != "" {
			parts = append(parts, "auth method "+result.Server.AuthorizationMethod)
		}
		if result.Server.ServerIdentity != "" {
			parts = append(parts, "identity "+result.Server.ServerIdentity)
		}
		if len(parts) > 0 {
			fmt.Fprintf(w, "server:        %s\n", strings.Join(parts, ", "))
		}
	}
	if result.Detail != "" {
		fmt.Fprintf(w, "detail:        %s\n", result.Detail)
	}
}
