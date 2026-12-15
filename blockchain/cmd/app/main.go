package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"fairrate/blockchain/internal/appdb"
	"fairrate/blockchain/internal/crypto"
	"fairrate/blockchain/pkg/types"
)

var (
	validators []string
	appStore   appdb.Store
)

// validatorClient forwards client-submitted transactions to validator nodes.
type validatorClient struct {
	addrs []string
}

func newValidatorClient(addrs []string) *validatorClient {
	return &validatorClient{addrs: addrs}
}

func (c *validatorClient) submitTransaction(tx *types.Transaction) error {
	body, err := json.Marshal(map[string]interface{}{"transaction": tx})
	if err != nil {
		return err
	}
	var lastErr error
	for _, addr := range c.addrs {
		if err := c.post(addr+"/transactions", body); err != nil {
			lastErr = err
			log.Printf("[app] submit to %s failed: %v", addr, err)
			continue
		}
		return nil
	}
	if lastErr != nil {
		return fmt.Errorf("all validators unreachable; last error: %w", lastErr)
	}
	return fmt.Errorf("no validators configured")
}

func (c *validatorClient) post(url string, body []byte) error {
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(b))
	}
	return nil
}

// appServer is the client-facing HTTP API backed by PostgreSQL app data.
type appServer struct {
	store    appdb.Store
	vclient  *validatorClient
	mux      *http.ServeMux
}

func newAppServer(store appdb.Store, vclient *validatorClient) *appServer {
	s := &appServer{store: store, vclient: vclient, mux: http.NewServeMux()}
	s.registerRoutes()
	return s
}

func (s *appServer) registerRoutes() {
	m := s.mux
	m.HandleFunc("GET /health", s.handleHealth)

	// Investors
	m.HandleFunc("POST /api/v1/investors", s.handleCreateInvestor)
	m.HandleFunc("GET /api/v1/investors/{id}", s.handleGetInvestor)
	m.HandleFunc("GET /api/v1/investors", s.handleListInvestors)
	m.HandleFunc("POST /api/v1/investors/{id}/key", s.handleRegisterInvestorKey)

	// Administrators
	m.HandleFunc("POST /api/v1/administrators", s.handleCreateAdministrator)
	m.HandleFunc("GET /api/v1/administrators/{id}", s.handleGetAdministrator)

	// Properties
	m.HandleFunc("POST /api/v1/properties", s.handleCreateProperty)
	m.HandleFunc("GET /api/v1/properties", s.handleListProperties)
	m.HandleFunc("GET /api/v1/properties/{id}", s.handleGetProperty)
	m.HandleFunc("POST /api/v1/properties/{id}/activate", s.handleActivateProperty)

	// Share issuance (administrator)
	m.HandleFunc("POST /api/v1/issuances", s.handleCreateIssuance)
	m.HandleFunc("GET /api/v1/issuances", s.handleListIssuances)

	// Share transfers (investor)
	m.HandleFunc("POST /api/v1/transfers", s.handleCreateTransfer)
	m.HandleFunc("GET /api/v1/transfers", s.handleListTransfers)

	// Balances (read from validator chain state)
	m.HandleFunc("GET /api/v1/balances", s.handleGetBalance)

	// Rental periods (property manager)
	m.HandleFunc("POST /api/v1/rental-periods", s.handleCreateRentalPeriod)
	m.HandleFunc("GET /api/v1/rental-periods", s.handleListRentalPeriods)
	m.HandleFunc("POST /api/v1/rental-periods/{id}/rent", s.handleUpdateRentalPeriodRent)
	m.HandleFunc("POST /api/v1/rental-periods/{id}/status", s.handleSetRentalPeriodStatus)

	// Expenses (property manager)
	m.HandleFunc("POST /api/v1/expenses", s.handleCreateExpense)
	m.HandleFunc("GET /api/v1/expenses", s.handleListExpenses)

	// Distributions / allocations
	m.HandleFunc("POST /api/v1/distributions", s.handleCreateDistribution)
	m.HandleFunc("GET /api/v1/distributions", s.handleListDistributions)
	m.HandleFunc("GET /api/v1/distributions/{id}/allocations", s.handleListAllocations)
}

func (s *appServer) ListenAndServe(addr string) error {
	log.Printf("[app] listening on %s", addr)
	return http.ListenAndServe(addr, s.mux)
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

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

func newID(parts ...string) string {
	return hex.EncodeToString(crypto.HashBytes([]byte(strings.Join(parts, "|"))))
}

// ---------- health ----------

func (s *appServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ---------- investors ----------

type createInvestorRequest struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func (s *appServer) handleCreateInvestor(w http.ResponseWriter, r *http.Request) {
	var req createInvestorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ID == "" || req.Email == "" || req.Name == "" {
		writeError(w, http.StatusBadRequest, "id, email and name are required")
		return
	}
	inv := &appdb.Investor{
		ID:        req.ID,
		Email:     req.Email,
		Name:      req.Name,
		CreatedAt: time.Now().UTC(),
	}
	if err := s.store.CreateInvestor(inv); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	u := &appdb.User{
		ID:        req.ID,
		Email:     req.Email,
		Role:      appdb.RoleInvestor,
		InvestorID: req.ID,
		CreatedAt: time.Now().UTC(),
	}
	_ = s.store.CreateUser(u)
	writeJSON(w, http.StatusCreated, inv)
}

func (s *appServer) handleGetInvestor(w http.ResponseWriter, r *http.Request) {
	id := pathValue(r, "id")
	inv, err := s.store.GetInvestor(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "investor not found")
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *appServer) handleListInvestors(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListInvestors()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *appServer) handleRegisterInvestorKey(w http.ResponseWriter, r *http.Request) {
	id := pathValue(r, "id")
	var req struct{ PublicKey string `json:"public_key"` }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := hex.DecodeString(req.PublicKey); err != nil || len(req.PublicKey) != 64 {
		writeError(w, http.StatusBadRequest, "invalid public key (hex ed25519, 32 bytes)")
		return
	}
	if err := s.store.UpdateInvestorPublicKey(id, req.PublicKey); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "public_key_registered", "investor_id": id})
}

// ---------- administrators ----------

type createAdministratorRequest struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func (s *appServer) handleCreateAdministrator(w http.ResponseWriter, r *http.Request) {
	var req createAdministratorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ID == "" || req.Email == "" || req.Name == "" {
		writeError(w, http.StatusBadRequest, "id, email and name are required")
		return
	}
	admin := &appdb.Administrator{
		ID:        req.ID,
		Email:     req.Email,
		Name:      req.Name,
		CreatedAt: time.Now().UTC(),
	}
	if err := s.store.CreateAdministrator(admin); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	u := &appdb.User{
		ID:        req.ID,
		Email:     req.Email,
		Role:      appdb.RoleAdministrator,
		CreatedAt: time.Now().UTC(),
	}
	_ = s.store.CreateUser(u)
	writeJSON(w, http.StatusCreated, admin)
}

func (s *appServer) handleGetAdministrator(w http.ResponseWriter, r *http.Request) {
	id := pathValue(r, "id")
	admin, err := s.store.GetAdministrator(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "administrator not found")
		return
	}
	writeJSON(w, http.StatusOK, admin)
}

// ---------- properties ----------

type createPropertyRequest struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Address          string `json:"address"`
	AuthorizedSupply int64  `json:"authorized_supply"`
	OwnerAdminID     string `json:"owner_admin_id"`
	Active           bool   `json:"active"`
}

func (s *appServer) handleCreateProperty(w http.ResponseWriter, r *http.Request) {
	var req createPropertyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ID == "" || req.Name == "" || req.Address == "" || req.OwnerAdminID == "" {
		writeError(w, http.StatusBadRequest, "id, name, address, owner_admin_id are required")
		return
	}
	if req.AuthorizedSupply <= 0 {
		writeError(w, http.StatusBadRequest, "authorized_supply must be positive")
		return
	}
	p := &appdb.Property{
		ID:               req.ID,
		Name:             req.Name,
		Address:          req.Address,
		AuthorizedSupply: req.AuthorizedSupply,
		IssuedSupply:     0,
		Active:           req.Active,
		CreatedAt:        time.Now().UTC(),
		OwnerAdminID:     req.OwnerAdminID,
	}
	if err := s.store.CreateProperty(p); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *appServer) handleListProperties(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListProperties()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *appServer) handleGetProperty(w http.ResponseWriter, r *http.Request) {
	id := pathValue(r, "id")
	p, err := s.store.GetProperty(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "property not found")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *appServer) handleActivateProperty(w http.ResponseWriter, r *http.Request) {
	id := pathValue(r, "id")
	var req struct{ Active bool `json:"active"` }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SetPropertyActive(id, req.Active); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated", "active": strconv.FormatBool(req.Active)})
}

// ---------- issuances ----------

type createIssuanceRequest struct {
	PropertyID  string `json:"property_id"`
	InvestorID  string `json:"investor_id"`
	Quantity    int64  `json:"quantity"`
	OwnerAdminID string `json:"owner_admin_id"`
	PrivateKey  string `json:"private_key,omitempty"` // dev signing helper
}

func (s *appServer) handleCreateIssuance(w http.ResponseWriter, r *http.Request) {
	var req createIssuanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.PropertyID == "" || req.InvestorID == "" || req.Quantity <= 0 || req.OwnerAdminID == "" {
		writeError(w, http.StatusBadRequest, "property_id, investor_id, quantity, owner_admin_id are required")
		return
	}
	p, err := s.store.GetProperty(req.PropertyID)
	if err != nil {
		writeError(w, http.StatusNotFound, "property not found")
		return
	}
	if p.OwnerAdminID != req.OwnerAdminID {
		writeError(w, http.StatusForbidden, "only the property owner administrator may issue shares")
		return
	}
	if !p.Active {
		writeError(w, http.StatusBadRequest, "property is inactive")
		return
	}

	iss := &appdb.ShareIssuance{
		ID:          newID(req.PropertyID, req.InvestorID, strconv.FormatInt(req.Quantity, 10), strconv.FormatInt(time.Now().UnixNano(), 10)),
		PropertyID:  req.PropertyID,
		InvestorID:  req.InvestorID,
		Quantity:    req.Quantity,
		IssuedAt:    time.Now().UTC(),
	}
	tx := &types.Transaction{
		ID:          iss.ID,
		Type:        types.TxTypeIssuance,
		PropertyID:  req.PropertyID,
		Sender:      req.OwnerAdminID,
		Recipient:   req.InvestorID,
		Quantity:    req.Quantity,
		Nonce:       0,
		Timestamp:   time.Now().Unix(),
	}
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
	if err := s.vclient.submitTransaction(tx); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	iss.TransactionID = tx.ID
	if err := s.store.CreateShareIssuance(iss); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.UpdatePropertySupply(req.PropertyID, p.IssuedSupply+req.Quantity); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"status":      "submitted",
		"issuance":    iss,
		"transaction": tx,
	})
}

func (s *appServer) handleListIssuances(w http.ResponseWriter, r *http.Request) {
	propertyID := r.URL.Query().Get("property_id")
	list, err := s.store.ListShareIssuances(propertyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---------- transfers ----------

type createTransferRequest struct {
	PropertyID  string `json:"property_id"`
	SenderID    string `json:"sender_id"`
	RecipientID string `json:"recipient_id"`
	Quantity    int64  `json:"quantity"`
	Nonce       int64  `json:"nonce"`
	Signature   string `json:"signature"` // hex ed25519 signature over tx hash, signed off-chain by sender
}

func (s *appServer) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	var req createTransferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.PropertyID == "" || req.SenderID == "" || req.RecipientID == "" || req.Quantity <= 0 {
		writeError(w, http.StatusBadRequest, "property_id, sender_id, recipient_id, quantity are required")
		return
	}
	tx := &types.Transaction{
		ID:          newID("transfer", req.PropertyID, req.SenderID, req.RecipientID, strconv.FormatInt(req.Quantity, 10), strconv.FormatInt(req.Nonce, 10), strconv.FormatInt(time.Now().UnixNano(), 10)),
		Type:        types.TxTypeTransfer,
		PropertyID:  req.PropertyID,
		Sender:      req.SenderID,
		Recipient:   req.RecipientID,
		Quantity:    req.Quantity,
		Nonce:       req.Nonce,
		Timestamp:   time.Now().Unix(),
	}
	if req.Signature != "" {
		sig, err := hex.DecodeString(req.Signature)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid signature hex")
			return
		}
		tx.Signature = sig
	}
	if err := s.vclient.submitTransaction(tx); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	tr := &appdb.ShareTransfer{
		ID:            tx.ID,
		PropertyID:    req.PropertyID,
		SenderID:      req.SenderID,
		RecipientID:   req.RecipientID,
		Quantity:      req.Quantity,
		Nonce:         req.Nonce,
		TransactionID: tx.ID,
		TransferredAt: time.Now().UTC(),
	}
	if err := s.store.CreateShareTransfer(tr); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"status":      "submitted",
		"transfer":    tr,
		"transaction": tx,
	})
}

func (s *appServer) handleListTransfers(w http.ResponseWriter, r *http.Request) {
	propertyID := r.URL.Query().Get("property_id")
	list, err := s.store.ListShareTransfers(propertyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---------- balances ----------

func (s *appServer) handleGetBalance(w http.ResponseWriter, r *http.Request) {
	propertyID := r.URL.Query().Get("property_id")
	investorID := r.URL.Query().Get("investor_id")
	if propertyID == "" || investorID == "" {
		writeError(w, http.StatusBadRequest, "property_id and investor_id are required")
		return
	}
	if len(s.vclient.addrs) == 0 {
		writeError(w, http.StatusBadGateway, "no validators configured")
		return
	}
	url := s.vclient.addrs[0] + "/balances?property_id=" + propertyID + "&investor_id=" + investorID
	resp, err := http.Get(url)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
}

// ---------- rental periods ----------

type createRentalPeriodRequest struct {
	ID        string `json:"id"`
	PropertyID string `json:"property_id"`
	StartTime int64  `json:"start_time"`
	EndTime   int64  `json:"end_time"`
	GrossRent int64  `json:"gross_rent"`
	Expenses  int64  `json:"expenses"`
}

func (s *appServer) handleCreateRentalPeriod(w http.ResponseWriter, r *http.Request) {
	var req createRentalPeriodRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ID == "" || req.PropertyID == "" || req.EndTime <= req.StartTime {
		writeError(w, http.StatusBadRequest, "id, property_id, start_time, end_time (end>start) are required")
		return
	}
	rp := &appdb.RentalPeriod{
		ID:        req.ID,
		PropertyID: req.PropertyID,
		StartTime: req.StartTime,
		EndTime:   req.EndTime,
		GrossRent: req.GrossRent,
		Expenses:  req.Expenses,
		NetRent:   req.GrossRent - req.Expenses,
		Status:    "open",
		CreatedAt: time.Now().UTC(),
	}
	if err := s.store.CreateRentalPeriod(rp); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rp)
}

func (s *appServer) handleListRentalPeriods(w http.ResponseWriter, r *http.Request) {
	propertyID := r.URL.Query().Get("property_id")
	list, err := s.store.ListRentalPeriods(propertyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *appServer) handleUpdateRentalPeriodRent(w http.ResponseWriter, r *http.Request) {
	id := pathValue(r, "id")
	var req struct {
		GrossRent int64 `json:"gross_rent"`
		Expenses  int64 `json:"expenses"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.store.GetRentalPeriod(id); err != nil {
		writeError(w, http.StatusNotFound, "rental period not found")
		return
	}
	netRent := req.GrossRent - req.Expenses
	if err := s.store.UpdateRentalPeriodRent(id, req.GrossRent, req.Expenses, netRent); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rp := &appdb.RentalPeriod{
		ID:        id,
		GrossRent: req.GrossRent,
		Expenses:  req.Expenses,
		NetRent:   netRent,
	}
	writeJSON(w, http.StatusOK, rp)
}

func (s *appServer) handleSetRentalPeriodStatus(w http.ResponseWriter, r *http.Request) {
	id := pathValue(r, "id")
	var req struct{ Status string `json:"status"` }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Status != "open" && req.Status != "distributed" && req.Status != "closed" {
		writeError(w, http.StatusBadRequest, "invalid status")
		return
	}
	if err := s.store.SetRentalPeriodStatus(id, req.Status); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// ---------- expenses ----------

type createExpenseRequest struct {
	ID            string `json:"id"`
	RentalPeriodID string `json:"rental_period_id"`
	Description   string `json:"description"`
	Amount        int64  `json:"amount"`
	SubmittedBy   string `json:"submitted_by"`
	ReceiptRef    string `json:"receipt_ref"`
}

func (s *appServer) handleCreateExpense(w http.ResponseWriter, r *http.Request) {
	var req createExpenseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ID == "" || req.RentalPeriodID == "" || req.Description == "" || req.SubmittedBy == "" {
		writeError(w, http.StatusBadRequest, "id, rental_period_id, description, submitted_by are required")
		return
	}
	e := &appdb.Expense{
		ID:            req.ID,
		RentalPeriodID: req.RentalPeriodID,
		Description:   req.Description,
		Amount:        req.Amount,
		SubmittedBy:   req.SubmittedBy,
		ReceiptRef:    req.ReceiptRef,
		CreatedAt:     time.Now().UTC(),
	}
	if err := s.store.CreateExpense(e); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *appServer) handleListExpenses(w http.ResponseWriter, r *http.Request) {
	rentalPeriodID := r.URL.Query().Get("rental_period_id")
	list, err := s.store.ListExpenses(rentalPeriodID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---------- distributions ----------

type createDistributionRequest struct {
	RentalPeriodID string `json:"rental_period_id"`
	PrivateKey     string `json:"private_key,omitempty"` // dev signing helper
}

func (s *appServer) handleCreateDistribution(w http.ResponseWriter, r *http.Request) {
	var req createDistributionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.RentalPeriodID == "" {
		writeError(w, http.StatusBadRequest, "rental_period_id is required")
		return
	}
	rp, err := s.store.GetRentalPeriod(req.RentalPeriodID)
	if err != nil {
		writeError(w, http.StatusNotFound, "rental period not found")
		return
	}
	if rp.Status == "distributed" {
		writeError(w, http.StatusBadRequest, "rental period already distributed")
		return
	}
	tx := &types.Transaction{
		ID:          newID("distribution", rp.PropertyID, strconv.FormatInt(rp.StartTime, 10)),
		Type:        types.TxTypeDistribution,
		PropertyID:  rp.PropertyID,
		Quantity:    rp.NetRent,
		Timestamp:   rp.EndTime,
	}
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
	if err := s.vclient.submitTransaction(tx); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	dist := &appdb.Distribution{
		ID:             tx.ID,
		RentalPeriodID: req.RentalPeriodID,
		TotalNetRent:   rp.NetRent,
		ComputedAt:     time.Now().UTC(),
		TransactionID:  tx.ID,
	}
	if err := s.store.CreateDistribution(dist); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.SetRentalPeriodStatus(req.RentalPeriodID, "distributed"); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"status":       "submitted",
		"distribution": dist,
		"transaction":  tx,
	})
}

func (s *appServer) handleListDistributions(w http.ResponseWriter, r *http.Request) {
	rentalPeriodID := r.URL.Query().Get("rental_period_id")
	list, err := s.store.ListDistributions(rentalPeriodID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *appServer) handleListAllocations(w http.ResponseWriter, r *http.Request) {
	distributionID := pathValue(r, "id")
	list, err := s.store.ListAllocations(distributionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func main() {
	validatorsCSV := os.Getenv("FAIRRATE_VALIDATORS")
	dbDSN := os.Getenv("FAIRRATE_DB_DSN")
	appAddr := os.Getenv("FAIRRATE_APP_ADDR")
	if validatorsCSV == "" {
		validatorsCSV = "127.0.0.1:8001"
	}
	if dbDSN == "" {
		dbDSN = "host=localhost port=5432 user=fairrate dbname=fairrate sslmode=disable"
	}
	if appAddr == "" {
		appAddr = "127.0.0.1:8080"
	}
	validators = splitCSV(validatorsCSV)

	store, err := appdb.NewStore(dbDSN)
	if err != nil {
		log.Fatalf("open app store: %v", err)
	}
	defer store.Close()
	appStore = store

	vclient := newValidatorClient(validators)
	appServer := newAppServer(store, vclient)
	log.Fatal(appServer.ListenAndServe(appAddr))
}

func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}


