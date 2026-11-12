package main

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/agentlab/agentlab/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerdictLineThroughWrappedTransportError(t *testing.T) {
	inner := &transportError{
		method: "GET", path: "/v1/status", target: "/run/x.sock",
		verdict: &protocol.ConnectionVerdict{
			Reachability: protocol.ReachabilityTimeout,
			Auth:         protocol.AuthUnknown,
			Scope:        protocol.ScopeUnknown,
			Liveness:     protocol.LivenessUnknown,
		},
		err: context.DeadlineExceeded,
	}
	wrapped := fmt.Errorf("job wait: %w", inner)

	line := verdictLine(wrapped)
	assert.Equal(t, "reachability=timeout auth=unknown scope=unknown liveness=unknown", line)

	hinted := withVerdictHint(wrapped)
	_, _, hints := describeError(hinted)
	require.Len(t, hints, 1)
	assert.Equal(t, "verdict: reachability=timeout auth=unknown scope=unknown liveness=unknown", hints[0])
}

func TestVerdictLineThroughAPIResponseError(t *testing.T) {
	err := fmt.Errorf("wrap: %w", apiResponseError{
		Status: 401,
		Code:   "v1/auth/token_expired",
		Verdict: &protocol.ConnectionVerdict{
			Reachability: protocol.ReachabilityReachable,
			Auth:         protocol.AuthExpired,
			Scope:        protocol.ScopeUnknown,
			Liveness:     protocol.LivenessUnknown,
		},
	})
	assert.Equal(t, "reachability=reachable auth=expired scope=unknown liveness=unknown", verdictLine(err))
}

func TestVerdictLineAbsentForPlainErrors(t *testing.T) {
	assert.Equal(t, "", verdictLine(errors.New("plain")))
	assert.Equal(t, "", verdictLine(nil))
	// A plain error must pass through withVerdictHint unchanged.
	plain := errors.New("plain")
	assert.Same(t, plain, withVerdictHint(plain))
}

func TestTransportErrorMetadataCarriesVerdict(t *testing.T) {
	verdict := &protocol.ConnectionVerdict{
		Reachability: protocol.ReachabilityUnreachable,
		Auth:         protocol.AuthUnknown,
		Scope:        protocol.ScopeUnknown,
		Liveness:     protocol.LivenessUnknown,
	}
	transport := &transportError{method: "GET", path: "/v1/status", target: "h:1", verdict: verdict, err: errors.New("refused")}
	metadata := transport.ErrorMetadata()
	require.NotNil(t, metadata)
	assert.Equal(t, verdict, metadata["verdict"])
	assert.Contains(t, transport.Error(), "failed to request GET /v1/status via h:1")
}
