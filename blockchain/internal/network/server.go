package network

import (
	"encoding/json"
	"log"
	"net/http"

	"fairrate/blockchain/internal/consensus"
)

// Server exposes an HTTP endpoint for receiving consensus messages from peer validators.
type Server struct {
	addr     string
	handler  consensus.MessageHandler
}

// NewServer creates an HTTP server listening on addr.
func NewServer(addr string, handler consensus.MessageHandler) *Server {
	return &Server{addr: addr, handler: handler}
}

// Start begins listening for peer messages.
func (s *Server) Start() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/consensus", s.handleConsensus)
	mux.HandleFunc("/sync", s.handleSync)
	log.Printf("[network] listening on %s", s.addr)
	return http.ListenAndServe(s.addr, mux)
}

func (s *Server) handleConsensus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var msg consensus.Message
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.handler(&msg); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	// Placeholder for chain-sync endpoints used during recovery.
	w.WriteHeader(http.StatusNotImplemented)
}

// MessageHandler is implemented by the validator node to route incoming messages.
type MessageHandler func(*consensus.Message) error
