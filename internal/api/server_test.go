package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vaultvult/go-merkle-service/internal/worker"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	pool, err := worker.New(4)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Config{
		Pool:   pool,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func makeHexLeaves(n int) []string {
	out := make([]string, n)
	for i := 0; i < n; i++ {
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(i+1))
		h := sha256.Sum256(b[:])
		out[i] = hex.EncodeToString(h[:])
	}
	return out
}

func TestHealthz(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestRootAndProofRoundTrip(t *testing.T) {
	srv := newTestServer(t)
	leaves := makeHexLeaves(8)

	body, _ := json.Marshal(map[string]any{"leaves": leaves})
	req := httptest.NewRequest(http.MethodPost, "/v1/root", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("root failed: %d %s", rr.Code, rr.Body.String())
	}

	var rootResp rootResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &rootResp); err != nil {
		t.Fatal(err)
	}
	if rootResp.Count != 8 || len(rootResp.Root) != 64 {
		t.Fatalf("unexpected root response: %+v", rootResp)
	}

	pbody, _ := json.Marshal(map[string]any{"leaves": leaves, "index": 3})
	preq := httptest.NewRequest(http.MethodPost, "/v1/proof", bytes.NewReader(pbody))
	prr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(prr, preq)
	if prr.Code != http.StatusOK {
		t.Fatalf("proof failed: %d %s", prr.Code, prr.Body.String())
	}

	var proofResp proofResponse
	if err := json.Unmarshal(prr.Body.Bytes(), &proofResp); err != nil {
		t.Fatal(err)
	}
	if proofResp.Root != rootResp.Root {
		t.Fatalf("root mismatch between endpoints: %s vs %s", proofResp.Root, rootResp.Root)
	}

	vbody, _ := json.Marshal(map[string]any{
		"root":  proofResp.Root,
		"leaf":  proofResp.Leaf,
		"index": proofResp.Index,
		"path":  proofResp.Path,
	})
	vreq := httptest.NewRequest(http.MethodPost, "/v1/verify", bytes.NewReader(vbody))
	vrr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(vrr, vreq)
	if vrr.Code != http.StatusOK {
		t.Fatalf("verify failed: %d %s", vrr.Code, vrr.Body.String())
	}
	var verifyResp verifyResponse
	if err := json.Unmarshal(vrr.Body.Bytes(), &verifyResp); err != nil {
		t.Fatal(err)
	}
	if !verifyResp.Valid {
		t.Fatal("expected valid proof")
	}
}

func TestRootRejectsEmptyLeaves(t *testing.T) {
	srv := newTestServer(t)
	body, _ := json.Marshal(map[string]any{"leaves": []string{}})
	req := httptest.NewRequest(http.MethodPost, "/v1/root", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestBatchRoot(t *testing.T) {
	srv := newTestServer(t)
	body, _ := json.Marshal(map[string]any{
		"batches": [][]string{
			makeHexLeaves(4),
			makeHexLeaves(6),
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/batch-root", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("batch root failed: %d %s", rr.Code, rr.Body.String())
	}
	var resp batchRootResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Roots) != 2 {
		t.Fatalf("expected 2 roots, got %d", len(resp.Roots))
	}
}
