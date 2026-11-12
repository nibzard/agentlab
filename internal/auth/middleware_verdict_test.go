package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/agentlab/agentlab/internal/hostidentity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// verdictBody decodes the verdict object from an auth error response.
func verdictBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var body struct {
		Verdict map[string]string `json:"verdict"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "body: %s", rec.Body.String())
	require.NotNil(t, body.Verdict, "response carries no verdict: %s", rec.Body.String())
	return body.Verdict
}

func TestMiddleware_VerdictMissingToken(t *testing.T) {
	mw, _ := testAuthMiddleware(t)
	handler := mw.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler must not run")
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	req.RemoteAddr = "10.0.0.1:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	verdict := verdictBody(t, rec)
	assert.Equal(t, "reachable", verdict["reachability"])
	assert.Equal(t, "missing", verdict["auth"])
	assert.Equal(t, "unknown", verdict["scope"])
	assert.Equal(t, "unknown", verdict["liveness"])
}

func TestMiddleware_VerdictInvalidToken(t *testing.T) {
	mw, _ := testAuthMiddleware(t)
	handler := mw.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler must not run")
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	req.Header.Set("Authorization", "Bearer wrong-token")
	req.RemoteAddr = "10.0.0.1:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	verdict := verdictBody(t, rec)
	assert.Equal(t, "reachable", verdict["reachability"])
	assert.Equal(t, "invalid", verdict["auth"])
}

func TestMiddleware_VerdictExpiredToken(t *testing.T) {
	mw, signer := testAuthMiddleware(t)
	tokenStr, err := CreateToken(signer, TokenCreateRequest{
		Subject:  "test",
		Commands: []string{"*"},
		TTL:      -time.Minute, // Already expired.
	})
	require.NoError(t, err)

	handler := mw.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler must not run")
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	req.RemoteAddr = "10.0.0.1:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	verdict := verdictBody(t, rec)
	assert.Equal(t, "expired", verdict["auth"])
}

func TestMiddleware_VerdictRevokedToken(t *testing.T) {
	mw, signer := testAuthMiddleware(t)
	tokenStr, err := CreateToken(signer, TokenCreateRequest{
		Subject:  "test",
		Commands: []string{"*"},
		TTL:      time.Hour,
	})
	require.NoError(t, err)

	mw = mw.WithRevocationChecker(staticRevocationChecker{revoked: true})

	handler := mw.WrapNetwork(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler must not run")
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	req.RemoteAddr = "10.0.0.1:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	verdict := verdictBody(t, rec)
	assert.Equal(t, "revoked", verdict["auth"])
}

func TestMiddleware_VerdictCIDRDenied(t *testing.T) {
	mw, _ := testAuthMiddleware(t)
	cidrs, err := parseCIDRs([]string{"10.9.9.0/24"})
	require.NoError(t, err)
	mw.allowCIDRs = cidrs

	handler := mw.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler must not run")
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	req.Header.Set("Authorization", "Bearer legacy-secret")
	req.RemoteAddr = "10.0.0.1:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	verdict := verdictBody(t, rec)
	assert.Equal(t, "reachable", verdict["reachability"])
	assert.Equal(t, "unknown", verdict["auth"])
	assert.Equal(t, "insufficient", verdict["scope"])

	// The coded body lets clients classify without message sniffing.
	var body struct {
		Code string `json:"code"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "v1/auth/remote_address_denied", body.Code)
}

func TestMiddleware_VerdictMissingTokenCarriesCode(t *testing.T) {
	mw, _ := testAuthMiddleware(t)
	handler := mw.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler must not run")
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	req.RemoteAddr = "10.0.0.1:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var body struct {
		Code string `json:"code"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "v1/auth/missing_bearer_token", body.Code)
}

func TestMiddleware_VerdictServerIdentityMismatch(t *testing.T) {
	mw, _ := testAuthMiddleware(t)
	handler := mw.WrapNetwork(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler must not run")
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	req.Header.Set("Authorization", "Bearer legacy-secret")
	req.Header.Set(hostidentity.RequestHeader, "definitely-not-this-host")
	req.RemoteAddr = "10.0.0.1:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusConflict, rec.Code)
	verdict := verdictBody(t, rec)
	// Authentication passed; the request was definitively refused.
	assert.Equal(t, "reachable", verdict["reachability"])
	assert.Equal(t, "valid", verdict["auth"])
	assert.Equal(t, "insufficient", verdict["scope"])
}

func TestMiddleware_VerdictCredentialStatusUnavailable(t *testing.T) {
	mw, signer := testAuthMiddleware(t)
	tokenStr, err := CreateToken(signer, TokenCreateRequest{
		Subject:  "test",
		Commands: []string{"*"},
		TTL:      time.Hour,
	})
	require.NoError(t, err)

	mw = mw.WithRevocationChecker(erroringRevocationChecker{})

	handler := mw.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler must not run")
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	req.RemoteAddr = "10.0.0.1:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	verdict := verdictBody(t, rec)
	assert.Equal(t, "reachable", verdict["reachability"])
	assert.Equal(t, "unknown", verdict["auth"])
	assert.Equal(t, "unknown", verdict["scope"])
}

type staticRevocationChecker struct {
	revoked bool
}

func (c staticRevocationChecker) TokenRevoked(_ context.Context, _, _ string) (bool, error) {
	return c.revoked, nil
}

type erroringRevocationChecker struct{}

func (erroringRevocationChecker) TokenRevoked(_ context.Context, _, _ string) (bool, error) {
	return false, errors.New("store down")
}
