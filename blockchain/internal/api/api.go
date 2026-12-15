package api

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"fairrate/blockchain/internal/blockchain"
	"fairrate/blockchain/internal/crypto"
	"fairrate/blockchain/pkg/types"
)

// Server exposes the FairRate HTTP API on top of a validator node.
type Server struct {
	node ValidatorNode
	mux  *http.ServeMux
}

// ValidatorNode is the subset of the validator node the API needs.
type ValidatorNode interface {
	SubmitTransaction(tx *types.Transaction) error
	RegisterProperty(p *types.Property)
	RegisterInvestorKey(investorID string, pubKey []byte)
	GetProperties() []*types.Property
	GetProperty(id string) (*types.Property, bool)
	GetBalance(propertyID, investorID string) int64
	GetBalances(propertyID string) map[string]int64
	GetChainHeight() int64
	GetBlocks() []*blockchain.Block
	GetPending() []types.Transaction
	GetStatus() map[string]interface{}
	DistributeRent(period types.RentalPeriod)
}

// NewServer creates an API server bound to the given validator node.
func NewServer(node ValidatorNode) *Server {
	s := &Server{node: node, mux: http.NewServeMux()}
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	m := s.mux
	m.HandleFunc("GET /health", s.handleHealth)
	m.HandleFunc("GET /status", s.handleStatus)

	// Properties
	m.HandleFunc("GET /properties", s.handleListProperties)
	m.HandleFunc("GET /properties/{id}", s.handleGetProperty)
	m.HandleFunc("POST /properties", s.handleRegisterProperty)

	// Investor keys
	m.HandleFunc("POST /investors/{id}/key", s.handleRegisterInvestorKey)

	// Balances
	m.HandleFunc("GET /balances", s.handleGetBalance)
	m.HandleFunc("GET /balances/{property_id}", s.handleListBalances)

	// Transactions
	m.HandleFunc("GET /transactions/pending", s.handlePendingTransactions)
	m.HandleFunc("POST /transactions", s.handleSubmitTransaction)

	// Dev helper: sign a transaction with a provided private key.
	m.HandleFunc("POST /dev/sign", s.handleDevSign)

	// Distribution
	m.HandleFunc("GET /distribution", s.handleCalculateDistribution)
	m.HandleFunc("POST /distribution", s.handleRecordDistribution)

	// Chain
	m.HandleFunc("GET /blocks", s.handleListBlocks)
	m.HandleFunc("GET /blocks/{index}", s.handleGetBlock)
}

// ListenAndServe starts the HTTP API server.
func (s *Server) ListenAndServe(addr string) error {
	log.Printf("[api] listening on %s", addr)
	return http.ListenAndServe(addr, s.mux)
}

// ---------- handlers ----------

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.node.GetStatus())
}

func (s *Server) handleListProperties(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.node.GetProperties())
}

func (s *Server) handleGetProperty(w http.ResponseWriter, r *http.Request) {
	id := pathValue(r, "id")
	p, ok := s.node.GetProperty(id)
	if !ok {
		writeError(w, http.StatusNotFound, "property not found")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

type registerPropertyRequest struct {
	Name            string `json:"name"`
	Address         string `json:"address"`
	AuthorizedSupply int64  `json:"authorized_supply"`
	Owner           string `json:"owner"`
	Active          bool   `json:"active"`
}

func (s *Server) handleRegisterProperty(w http.ResponseWriter, r *http.Request) {
	var req registerPropertyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" || req.Address == "" || req.Owner == "" {
		writeError(w, http.StatusBadRequest, "name, address and owner are required")
		return
	}
	if req.AuthorizedSupply <= 0 {
		writeError(w, http.StatusBadRequest, "authorized_supply must be positive")
		return
	}
	id := hex.EncodeToString(crypto.HashBytes([]byte(
		req.Name+"|"+req.Address+"|"+req.Owner+"|"+strconv.FormatInt(time.Now().UnixNano(), 10),
	)))
	p := &types.Property{
		ID:               id,
		Name:             req.Name,
		Address:          req.Address,
		AuthorizedSupply: req.AuthorizedSupply,
		IssuedSupply:     0,
		Active:           req.Active,
		CreatedAt:        time.Now().Unix(),
		Owner:            req.Owner,
	}
	s.node.RegisterProperty(p)
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleRegisterInvestorKey(w http.ResponseWriter, r *http.Request) {
	id := pathValue(r, "id")
	var req struct {
		PublicKey string `json:"public_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	pubKey, err := hex.DecodeString(req.PublicKey)
	if err != nil || len(pubKey) != ed25519.PublicKeySize {
		writeError(w, http.StatusBadRequest, "invalid public key (hex ed25519)")
		return
	}
	s.node.RegisterInvestorKey(id, pubKey)
	writeJSON(w, http.StatusOK, map[string]string{"status": "registered", "investor_id": id})
}

func (s *Server) handleGetBalance(w http.ResponseWriter, r *http.Request) {
	propertyID := r.URL.Query().Get("property_id")
	investorID := r.URL.Query().Get("investor_id")
	if propertyID == "" || investorID == "" {
		writeError(w, http.StatusBadRequest, "property_id and investor_id are required")
		return
	}
	shares := s.node.GetBalance(propertyID, investorID)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"property_id": propertyID,
		"investor_id": investorID,
		"shares":      shares,
	})
}

func (s *Server) handleListBalances(w http.ResponseWriter, r *http.Request) {
	propertyID := pathValue(r, "property_id")
	balances := s.node.GetBalances(propertyID)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"property_id": propertyID,
		"balances":    balances,
	})
}

func (s *Server) handlePendingTransactions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"pending": s.node.GetPending(),
		"count":   len(s.node.GetPending()),
	})
}

type submitTransactionRequest struct {
	Transaction types.Transaction `json:"transaction"`
	// Dev-only: private key hex to sign the transaction if caller cannot sign off-chain.
	PrivateKey string `json:"private_key,omitempty"`
}

func (s *Server) handleSubmitTransaction(w http.ResponseWriter, r *http.Request) {
	var req submitTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tx := req.Transaction
	if tx.ID == "" {
		tx.ID = hex.EncodeToString(crypto.HashBytes([]byte(
			string(tx.Type)+"|"+tx.PropertyID+"|"+tx.Sender+"|"+tx.Recipient+
				"|"+strconv.FormatInt(tx.Quantity, 10)+"|"+strconv.FormatInt(tx.Nonce, 10)+"|"+strconv.FormatInt(tx.Timestamp, 10),
		)))
	}
	if tx.Timestamp == 0 {
		tx.Timestamp = time.Now().Unix()
	}
	// Dev-only signing helper.
	if req.PrivateKey != "" {
		priv, err := crypto.PrivateKeyFromHex(req.PrivateKey)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid private key")
			return
		}
		sig, err := priv.Sign([]byte(tx.Hash()))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "signing failed")
			return
		}
		tx.Signature = sig
	}
	if err := s.node.SubmitTransaction(&tx); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"status":  "accepted",
		"tx_id":   tx.ID,
		"tx_hash": tx.Hash(),
		"pooled":  true,
	})
}

func (s *Server) handleDevSign(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Transaction types.Transaction `json:"transaction"`
		PrivateKey  string            `json:"private_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	priv, err := crypto.PrivateKeyFromHex(req.PrivateKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid private key")
		return
	}
	tx := req.Transaction
	if tx.Timestamp == 0 {
		tx.Timestamp = time.Now().Unix()
	}
	if tx.ID == "" {
		tx.ID = hex.EncodeToString(crypto.HashBytes([]byte(tx.Hash())))
	}
	sig, err := priv.Sign([]byte(tx.Hash()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "signing failed")
		return
	}
	tx.Signature = sig
	writeJSON(w, http.StatusOK, tx)
}

type calculateDistributionRequest struct {
	PropertyID  string `json:"property_id"`
	StartTime   int64  `json:"start_time"`
	EndTime     int64  `json:"end_time"`
	GrossRent   int64  `json:"gross_rent"`
	Expenses    int64  `json:"expenses"`
}

func (s *Server) handleCalculateDistribution(w http.ResponseWriter, r *http.Request) {
	var req calculateDistributionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.EndTime <= req.StartTime {
		writeError(w, http.StatusBadRequest, "invalid rental period")
		return
	}
	period := types.RentalPeriod{
		PropertyID: req.PropertyID,
		StartTime:  req.StartTime,
		EndTime:    req.EndTime,
		GrossRent:  req.GrossRent,
		Expenses:   req.Expenses,
		NetRent:    req.GrossRent - req.Expenses,
	}
	balances := s.node.GetBalances(req.PropertyID)
	intervals := make([]types.OwnershipInterval, 0, len(balances))
	for investorID, shares := range balances {
		intervals = append(intervals, types.OwnershipInterval{
			PropertyID: req.PropertyID,
			InvestorID: investorID,
			Shares:     shares,
			StartTime:  req.StartTime,
			EndTime:    req.EndTime,
		})
	}
	shareDays, total, err := computeShareDays(period, intervals)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	allocs, err := allocate(period, shareDays)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"property_id":      req.PropertyID,
		"net_rent":         period.NetRent,
		"total_share_days": total,
		"allocations":      allocs,
	})
}

func (s *Server) handleRecordDistribution(w http.ResponseWriter, r *http.Request) {
	var req calculateDistributionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	period := types.RentalPeriod{
		PropertyID: req.PropertyID,
		StartTime:  req.StartTime,
		EndTime:    req.EndTime,
		GrossRent:  req.GrossRent,
		Expenses:   req.Expenses,
		NetRent:    req.GrossRent - req.Expenses,
	}
	s.node.DistributeRent(period)
	writeJSON(w, http.StatusAccepted, map[string]string{
		"status":        "distribution proposed",
		"property_id":   req.PropertyID,
	})
}

func (s *Server) handleListBlocks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"blocks": s.node.GetBlocks(),
		"height": s.node.GetChainHeight(),
	})
}

func (s *Server) handleGetBlock(w http.ResponseWriter, r *http.Request) {
	idxStr := pathValue(r, "index")
	idx, err := strconv.ParseInt(idxStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid block index")
		return
	}
	blocks := s.node.GetBlocks()
	if idx < 0 || idx >= int64(len(blocks)) {
		writeError(w, http.StatusNotFound, "block not found")
		return
	}
	writeJSON(w, http.StatusOK, blocks[idx])
}

// ---------- helpers ----------

func pathValue(r *http.Request, key string) string {
	if v := r.PathValue(key); v != "" {
		return v
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	if len(parts) >= 2 {
		return parts[len(parts)-1]
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// computeShareDays reconstructs ownership intervals and share-days.
func computeShareDays(period types.RentalPeriod, intervals []types.OwnershipInterval) ([]types.ShareDay, float64, error) {
	if period.EndTime <= period.StartTime {
		return nil, 0, errInvalidPeriod
	}
	acc := make(map[string]float64)
	for _, iv := range intervals {
		if iv.PropertyID != period.PropertyID {
			continue
		}
		start := iv.StartTime
		if start < period.StartTime {
			start = period.StartTime
		}
		end := iv.EndTime
		if end > period.EndTime {
			end = period.EndTime
		}
		if end <= start {
			continue
		}
		days := float64(end-start) / 86400.0
		acc[iv.InvestorID] += float64(iv.Shares) * days
	}
	shareDays := make([]types.ShareDay, 0, len(acc))
	total := 0.0
	for investorID, sd := range acc {
		shareDays = append(shareDays, types.ShareDay{InvestorID: investorID, ShareDays: sd})
		total += sd
	}
	return shareDays, total, nil
}

// allocate distributes netRent using largest-remainder rounding.
func allocate(period types.RentalPeriod, shareDays []types.ShareDay) ([]types.Allocation, error) {
	if period.NetRent < 0 {
		return nil, errNegativeRent
	}
	total := 0.0
	for _, sd := range shareDays {
		total += sd.ShareDays
	}
	if total <= 0 {
		return nil, nil
	}
	netRent := float64(period.NetRent)
	exact := make([]float64, len(shareDays))
	floors := make([]int64, len(shareDays))
	remainders := make([]float64, len(shareDays))
	sumFloors := int64(0)
	for i, sd := range shareDays {
		exact[i] = netRent * sd.ShareDays / total
		floors[i] = int64(floorF64(exact[i]))
		remainders[i] = exact[i] - float64(floors[i])
		sumFloors += floors[i]
	}
	remaining := int64(netRent) - sumFloors
	order := sortByRemainder(shareDays, remainders)
	for i := int64(0); i < remaining; i++ {
		idx := int(i % int64(len(order)))
		floors[order[idx]]++
	}
	allocations := make([]types.Allocation, len(shareDays))
	for i, sd := range shareDays {
		allocations[i] = types.Allocation{
			InvestorID: sd.InvestorID,
			PropertyID: period.PropertyID,
			ShareDays:  sd.ShareDays,
			Amount:     floors[i],
		}
	}
	return allocations, nil
}

var (
	errInvalidPeriod = errNew("invalid rental period")
	errNegativeRent  = errNew("negative net rent")
)

func errNew(msg string) error { return &simpleErr{msg: msg} }

type simpleErr struct{ msg string }

func (e *simpleErr) Error() string { return e.msg }

func floorF64(x float64) int64 {
	if x < 0 {
		return int64(x - 0.9999999999)
	}
	return int64(x)
}

func sortByRemainder(sds []types.ShareDay, rem []float64) []int {
	idx := make([]int, len(sds))
	for i := range idx {
		idx[i] = i
	}
	for i := 1; i < len(idx); i++ {
		j := i
		for j > 0 && (rem[idx[j]] > rem[idx[j-1]] ||
			(rem[idx[j]] == rem[idx[j-1]] && sds[idx[j]].InvestorID < sds[idx[j-1]].InvestorID)) {
			idx[j], idx[j-1] = idx[j-1], idx[j]
			j--
		}
	}
	return idx
}
