package daemon

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/agentlab/agentlab/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWriteAuthzDeniedVerdict asserts the 403 authorization denial carries a
// typed connection verdict: the credential was accepted, the scope was not.
func TestWriteAuthzDeniedVerdict(t *testing.T) {
	rec := httptest.NewRecorder()
	writeAuthzDenied(rec, "sandbox.read")

	require.Equal(t, 403, rec.Code)
	var body struct {
		Error   string                      `json:"error"`
		Code    string                      `json:"code"`
		Verdict *protocol.ConnectionVerdict `json:"verdict"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "v1/auth/forbidden", body.Code)
	require.NotNil(t, body.Verdict)
	assert.Equal(t, "reachable", body.Verdict.Reachability)
	assert.Equal(t, "valid", body.Verdict.Auth)
	assert.Equal(t, "insufficient", body.Verdict.Scope)
	assert.Equal(t, "unknown", body.Verdict.Liveness)
}
