package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agentlab/agentlab/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const capabilitiesBody = `{"version":"test","protocol_version":1,"api_schema_version":1,"event_schema_version":1,"server_identity":"host-a","features":{},"authorization":{"method":"local_trusted","commands":["*"],"scope":[]}}`

func TestDoctorReachabilityReachableSocketIsTrustedUnknownAuth(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/capabilities", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(capabilitiesBody))
	})
	socket := startUnixHTTPServer(t, mux)

	var result doctorReachabilityResult
	out := captureStdout(t, func() {
		err := runDoctorReachability(context.Background(), nil, commonFlags{socketPath: socket, jsonOutput: true, timeout: time.Second})
		require.NoError(t, err)
	})
	require.NoError(t, json.Unmarshal([]byte(out), &result))
	assert.Equal(t, "reachable", result.Verdict.Reachability)
	// The trusted local socket bypasses auth; no credential decision exists.
	assert.Equal(t, "unknown", result.Verdict.Auth)
	assert.Equal(t, "unknown", result.Verdict.Scope)
	assert.Equal(t, "unknown", result.Verdict.Liveness)
	require.NotNil(t, result.Server)
	assert.Equal(t, "test", result.Server.Version)
	assert.Equal(t, "host-a", result.Server.ServerIdentity)
	assert.Equal(t, "local_trusted", result.Server.AuthorizationMethod)
}

func TestDoctorReachabilityEndpointValidToken(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/capabilities", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(capabilitiesBody))
	})
	go func() { _ = http.Serve(listener, mux) }()

	var result doctorReachabilityResult
	out := captureStdout(t, func() {
		err := runDoctorReachability(context.Background(), nil, commonFlags{endpoint: "http://" + listener.Addr().String(), token: "tok", jsonOutput: true, timeout: time.Second})
		require.NoError(t, err)
	})
	require.NoError(t, json.Unmarshal([]byte(out), &result))
	assert.Equal(t, "reachable", result.Verdict.Reachability)
	// A 200 on the authenticated transport means the credential was accepted.
	assert.Equal(t, "valid", result.Verdict.Auth)
	assert.Equal(t, "sufficient", result.Verdict.Scope)
}

func TestDoctorReachabilityTextMode(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/capabilities", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(capabilitiesBody))
	})
	socket := startUnixHTTPServer(t, mux)

	out := captureStdout(t, func() {
		err := runDoctorReachability(context.Background(), nil, commonFlags{socketPath: socket, timeout: time.Second})
		require.NoError(t, err)
	})
	for _, want := range []string{
		"reachability:  reachable",
		"auth:          unknown",
		"scope:         unknown",
		"liveness:      unknown",
		"server:        version test, auth method local_trusted",
	} {
		assert.Contains(t, out, want)
	}
}

func TestDoctorReachabilityUnreachableSocket(t *testing.T) {
	err := runDoctorReachability(context.Background(), nil, commonFlags{socketPath: "/run/agentlab/does-not-exist.sock", jsonOutput: true, timeout: time.Second})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reachability check failed: unreachable")

	var transport *transportError
	require.ErrorAs(t, err, &transport)
	require.NotNil(t, transport.verdict)
	assert.Equal(t, "unreachable", transport.verdict.Reachability)
	assert.Equal(t, "unknown", transport.verdict.Auth)
}

func TestDoctorReachabilityTimeoutVerdict(t *testing.T) {
	// A unix socket whose server never answers classifies as a timeout via
	// the request deadline, not as generic unreachability.
	path := filepath.Join(t.TempDir(), "stalled.sock")
	listener, err := net.Listen("unix", path)
	require.NoError(t, err)
	defer listener.Close()

	client := newAPIClient(clientOptions{SocketPath: path}, 50*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = client.doJSON(ctx, http.MethodGet, "/v1/capabilities", nil)
	require.Error(t, err)
	var transport *transportError
	require.ErrorAs(t, err, &transport)
	assert.Equal(t, "timeout", transport.verdict.Reachability)
}

func TestDoctorReachabilityCanceledContextStaysUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stalled.sock")
	listener, err := net.Listen("unix", path)
	require.NoError(t, err)
	defer listener.Close()

	client := newAPIClient(clientOptions{SocketPath: path}, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = client.doJSON(ctx, http.MethodGet, "/v1/capabilities", nil)
	require.Error(t, err)
	var transport *transportError
	require.ErrorAs(t, err, &transport)
	assert.Equal(t, "unknown", transport.verdict.Reachability)
}

func TestDoctorReachabilityAuthFailureCarriesServerVerdict(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/capabilities", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"token expired","code":"v1/auth/token_expired","verdict":{"reachability":"reachable","auth":"expired","scope":"unknown","liveness":"unknown"}}`))
	})
	socket := startUnixHTTPServer(t, mux)

	var result doctorReachabilityResult
	out := captureStdout(t, func() {
		err := runDoctorReachability(context.Background(), nil, commonFlags{socketPath: socket, jsonOutput: true, timeout: time.Second})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reachability check failed: auth expired")
	})
	require.NoError(t, json.Unmarshal([]byte(out), &result))
	assert.Equal(t, "reachable", result.Verdict.Reachability)
	assert.Equal(t, "expired", result.Verdict.Auth)
}

func TestDoctorReachabilityEmptyVerdictFallsBackToDerivation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/capabilities", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"missing bearer token","verdict":{}}`))
	})
	socket := startUnixHTTPServer(t, mux)

	var result doctorReachabilityResult
	out := captureStdout(t, func() {
		err := runDoctorReachability(context.Background(), nil, commonFlags{socketPath: socket, jsonOutput: true, timeout: time.Second})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "auth missing")
	})
	require.NoError(t, json.Unmarshal([]byte(out), &result))
	assert.Equal(t, "reachable", result.Verdict.Reachability)
	assert.Equal(t, "missing", result.Verdict.Auth)
}

func TestDoctorReachabilityServerIdentityRefusalFailsProbe(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/capabilities", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		w.Write([]byte(`{"error":"The request targets another server.","code":"v1/auth/server_identity_mismatch","state":"blocked"}`))
	})
	socket := startUnixHTTPServer(t, mux)

	out := captureStdout(t, func() {
		err := runDoctorReachability(context.Background(), nil, commonFlags{socketPath: socket, jsonOutput: true, timeout: time.Second})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reachability check failed: server identity mismatch")
	})
	assert.True(t, strings.HasPrefix(strings.TrimSpace(out), "{"))
}

func TestDoctorReachabilitySandboxLiveness(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/capabilities", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(capabilitiesBody))
	})
	mux.HandleFunc("/v1/sandboxes/100", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"vmid":100,"state":"RUNNING","health":{"guest":{"ready":true}}}`))
	})
	mux.HandleFunc("/v1/sandboxes/200", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"vmid":200,"state":"BOOTING","health":{"guest":{"ready":false}}}`))
	})
	mux.HandleFunc("/v1/sandboxes/300", func(w http.ResponseWriter, _ *http.Request) {
		// RUNNING without a health entry: the guest state is uncertain.
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"vmid":300,"state":"RUNNING"}`))
	})
	mux.HandleFunc("/v1/sandboxes/400", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"vmid":400,"state":"DESTROYED"}`))
	})
	socket := startUnixHTTPServer(t, mux)

	for _, tc := range []struct {
		vmid     int
		liveness string
	}{
		{vmid: 100, liveness: "running"},
		{vmid: 200, liveness: "booting"},
		{vmid: 300, liveness: "unknown"},
		{vmid: 400, liveness: "stopped"},
	} {
		var result doctorReachabilityResult
		out := captureStdout(t, func() {
			err := runDoctorReachability(context.Background(), []string{"--sandbox", strconv.Itoa(tc.vmid)}, commonFlags{socketPath: socket, jsonOutput: true, timeout: time.Second})
			require.NoError(t, err)
		})
		require.NoError(t, json.Unmarshal([]byte(out), &result))
		assert.Equal(t, "reachable", result.Verdict.Reachability)
		assert.Equal(t, tc.liveness, result.Verdict.Liveness)
	}
}

func TestDoctorReachabilitySandboxLivenessFailurePaths(t *testing.T) {
	for _, tc := range []struct {
		name     string
		handler  func(w http.ResponseWriter, _ *http.Request)
		liveness string
		detail   string
	}{
		{
			name: "not found",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"error":"sandbox not found","code":"v1/resource/not_found"}`))
			},
			liveness: "unknown",
			detail:   "sandbox 500 not found",
		},
		{
			name: "server error",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte(`{"error":"boom","code":"v1/internal/server_error"}`))
			},
			liveness: "unknown",
		},
		{
			name: "malformed body",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`not json`))
			},
			liveness: "unknown",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/v1/capabilities", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(capabilitiesBody))
			})
			mux.HandleFunc("/v1/sandboxes/500", tc.handler)
			socket := startUnixHTTPServer(t, mux)

			var result doctorReachabilityResult
			out := captureStdout(t, func() {
				err := runDoctorReachability(context.Background(), []string{"--sandbox", "500"}, commonFlags{socketPath: socket, jsonOutput: true, timeout: time.Second})
				require.NoError(t, err)
			})
			require.NoError(t, json.Unmarshal([]byte(out), &result))
			assert.Equal(t, tc.liveness, result.Verdict.Liveness)
			if tc.detail != "" {
				assert.Contains(t, result.Detail, tc.detail)
			}
		})
	}
}

func TestDoctorReachabilityRejectsNonPositiveSandbox(t *testing.T) {
	err := runDoctorReachability(context.Background(), []string{"--sandbox", "-1"}, commonFlags{jsonOutput: true, timeout: time.Second})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--sandbox must be a positive VMID")
}

func TestDoctorCommandJSONUsageError(t *testing.T) {
	err := runDoctorCommand(context.Background(), nil, commonFlags{jsonOutput: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "doctor command is required")
}

func TestLivenessFromSandboxState(t *testing.T) {
	for _, tc := range []struct {
		state      string
		guestReady bool
		want       string
	}{
		{"RUNNING", true, "running"},
		{"RUNNING", false, "unknown"},
		{"READY", true, "running"},
		{"BOOTING", false, "booting"},
		{"PROVISIONING", false, "booting"},
		{"STOPPED", false, "stopped"},
		{"DESTROYED", false, "stopped"},
		{"FAILED", false, "unknown"},
		{"TIMEOUT", false, "unknown"},
		{"weird", false, "unknown"},
		{"", false, "unknown"},
	} {
		assert.Equal(t, tc.want, livenessFromSandboxState(tc.state, tc.guestReady), "state %q guest=%v", tc.state, tc.guestReady)
	}
}

func TestVerdictFromAPIErrorCodes(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
		auth   string
		scope  string
	}{
		{http.StatusUnauthorized, "v1/auth/missing_bearer_token", "missing", "unknown"},
		{http.StatusUnauthorized, "v1/auth/invalid_bearer_token", "invalid", "unknown"},
		{http.StatusUnauthorized, "v1/auth/token_expired", "expired", "unknown"},
		{http.StatusUnauthorized, "v1/auth/token_revoked", "revoked", "unknown"},
		// The client-side code inference mislabels invalid tokens on old
		// daemons; the 401 status must win over the forbidden code.
		{http.StatusUnauthorized, "v1/auth/forbidden", "invalid", "unknown"},
		{http.StatusUnauthorized, "", "invalid", "unknown"},
		{http.StatusForbidden, "v1/auth/forbidden", "valid", "insufficient"},
		// A source-address denial never examined the credential.
		{http.StatusForbidden, "v1/auth/remote_address_denied", "unknown", "insufficient"},
		{http.StatusNotFound, "v1/resource/not_found", "unknown", "unknown"},
	} {
		verdict := verdictFromAPIError(tc.status, tc.code)
		assert.Equal(t, "reachable", verdict.Reachability, "code %q", tc.code)
		assert.Equal(t, tc.auth, verdict.Auth, "code %q", tc.code)
		assert.Equal(t, tc.scope, verdict.Scope, "code %q", tc.code)
	}
}

func TestClassifyTransportErrorPreservesVerdictValues(t *testing.T) {
	verdict := classifyTransportError(nil)
	assert.Equal(t, protocol.ReachabilityUnreachable, verdict.Reachability)
}
