// Package api implements the HTTP transport layer for the Merkle service.
package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/vaultvult/go-merkle-service/internal/merkle"
	"github.com/vaultvult/go-merkle-service/internal/worker"
)

// Config controls server-level behavior.
type Config struct {
	Pool            *worker.Pool
	Logger          *slog.Logger
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	MaxRequestBytes int64
}

// Server wraps an http.Server and dependencies.
type Server struct {
	cfg        Config
	mux        *http.ServeMux
	httpServer *http.Server
}

// New constructs the API server with routes and middleware.
func New(cfg Config) (*Server, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Pool == nil {
		return nil, errors.New("api: worker pool is required")
	}
	if cfg.ReadTimeout == 0 {
		cfg.ReadTimeout = 5 * time.Second
	}
	if cfg.WriteTimeout == 0 {
		cfg.WriteTimeout = 10 * time.Second
	}
	if cfg.IdleTimeout == 0 {
		cfg.IdleTimeout = 60 * time.Second
	}
	if cfg.ShutdownTimeout == 0 {
		cfg.ShutdownTimeout = 10 * time.Second
	}
	if cfg.MaxRequestBytes == 0 {
		cfg.MaxRequestBytes = 1 << 20 // 1 MiB
	}

	s := &Server{
		cfg: cfg,
		mux: http.NewServeMux(),
	}

	s.routes()

	s.httpServer = &http.Server{
		Addr:         ":8080",
		Handler:      s.withMiddleware(s.mux),
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	return s, nil
}

// Handler returns the root http.Handler (useful for httptest).
func (s *Server) Handler() http.Handler {
	return s.withMiddleware(s.mux)
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe(addr string) error {
	s.httpServer.Addr = addr
	return s.httpServer.ListenAndServe()
}

// Shutdown gracefully stops the server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /readyz", s.handleReadyz)
	s.mux.HandleFunc("POST /v1/root", s.handleRoot)
	s.mux.HandleFunc("POST /v1/proof", s.handleProof)
	s.mux.HandleFunc("POST /v1/verify", s.handleVerify)
	s.mux.HandleFunc("POST /v1/batch-root", s.handleBatchRoot)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

type rootRequest struct {
	Leaves []string `json:"leaves"`
}

type rootResponse struct {
	Root  string `json:"root"`
	Count int    `json:"count"`
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	var req rootRequest
	if err := s.decodeJSON(w, r, &req); err != nil {
		return
	}
	leaves, err := parseLeaves(req.Leaves)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tree, err := merkle.New(leaves)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	root := tree.Root()
	writeJSON(w, http.StatusOK, rootResponse{
		Root:  hex.EncodeToString(root[:]),
		Count: len(leaves),
	})
}

type proofRequest struct {
	Leaves []string `json:"leaves"`
	Index  int      `json:"index"`
}

type proofResponse struct {
	Root  string   `json:"root"`
	Leaf  string   `json:"leaf"`
	Index int      `json:"index"`
	Path  []string `json:"path"`
}

func (s *Server) handleProof(w http.ResponseWriter, r *http.Request) {
	var req proofRequest
	if err := s.decodeJSON(w, r, &req); err != nil {
		return
	}
	leaves, err := parseLeaves(req.Leaves)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tree, err := merkle.New(leaves)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	proof, err := tree.Proof(req.Index)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	path := make([]string, len(proof.Path))
	for i, h := range proof.Path {
		path[i] = hex.EncodeToString(h[:])
	}
	root := tree.Root()
	writeJSON(w, http.StatusOK, proofResponse{
		Root:  hex.EncodeToString(root[:]),
		Leaf:  hex.EncodeToString(proof.Leaf[:]),
		Index: proof.Index,
		Path:  path,
	})
}

type verifyRequest struct {
	Root  string   `json:"root"`
	Leaf  string   `json:"leaf"`
	Index int      `json:"index"`
	Path  []string `json:"path"`
}

type verifyResponse struct {
	Valid bool `json:"valid"`
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var req verifyRequest
	if err := s.decodeJSON(w, r, &req); err != nil {
		return
	}
	root, err := parseHash(req.Root)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("root: %v", err))
		return
	}
	leaf, err := parseHash(req.Leaf)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("leaf: %v", err))
		return
	}
	path := make([]merkle.Hash, len(req.Path))
	for i, p := range req.Path {
		h, err := parseHash(p)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("path[%d]: %v", i, err))
			return
		}
		path[i] = h
	}
	proof := &merkle.Proof{
		Leaf:  leaf,
		Path:  path,
		Index: req.Index,
	}
	writeJSON(w, http.StatusOK, verifyResponse{
		Valid: merkle.Verify(proof, root),
	})
}

type batchRootRequest struct {
	Batches [][]string `json:"batches"`
}

type batchRootResponse struct {
	Roots []string `json:"roots"`
}

func (s *Server) handleBatchRoot(w http.ResponseWriter, r *http.Request) {
	var req batchRootRequest
	if err := s.decodeJSON(w, r, &req); err != nil {
		return
	}
	if len(req.Batches) == 0 {
		writeError(w, http.StatusBadRequest, "batches must not be empty")
		return
	}

	batches := make([][]merkle.Hash, len(req.Batches))
	for i, raw := range req.Batches {
		leaves, err := parseLeaves(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("batches[%d]: %v", i, err))
			return
		}
		batches[i] = leaves
	}

	roots, err := worker.BatchRoot(r.Context(), s.cfg.Pool, batches)
	if err != nil {
		s.cfg.Logger.Error("batch root failed", "err", err)
		writeError(w, http.StatusInternalServerError, "batch root computation failed")
		return
	}

	out := make([]string, len(roots))
	for i, root := range roots {
		out[i] = hex.EncodeToString(root[:])
	}
	writeJSON(w, http.StatusOK, batchRootResponse{Roots: out})
}

func (s *Server) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxRequestBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON: %v", err))
		return err
	}
	return nil
}

func parseLeaves(raw []string) ([]merkle.Hash, error) {
	if len(raw) == 0 {
		return nil, errors.New("leaves must not be empty")
	}
	out := make([]merkle.Hash, len(raw))
	for i, s := range raw {
		h, err := parseHash(s)
		if err != nil {
			return nil, fmt.Errorf("leaves[%d]: %w", i, err)
		}
		out[i] = h
	}
	return out, nil
}

func parseHash(s string) (merkle.Hash, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return merkle.Hash{}, fmt.Errorf("invalid hex: %w", err)
	}
	if len(b) != 32 {
		return merkle.Hash{}, fmt.Errorf("expected 32 bytes, got %d", len(b))
	}
	var h merkle.Hash
	copy(h[:], b)
	return h, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
