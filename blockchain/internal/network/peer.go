package network

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"fairrate/blockchain/internal/consensus"
)

// Peer sends consensus messages to a remote validator.
type Peer struct {
	addr string
}

// NewPeer creates a peer client for the given validator address.
func NewPeer(addr string) *Peer {
	if addr != "" && len(addr) >= 7 && addr[:7] == "http://" {
		return &Peer{addr: addr}
	}
	return &Peer{addr: "http://" + addr}
}

// Send transmits a consensus message to the peer.
func (p *Peer) Send(msg *consensus.Message) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	resp, err := http.Post(p.addr+"/consensus", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("peer %s unreachable: %w", p.addr, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		return fmt.Errorf("peer %s returned %d", p.addr, resp.StatusCode)
	}
	return nil
}
