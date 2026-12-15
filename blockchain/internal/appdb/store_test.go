package appdb

import (
	"os"
	"testing"
	"time"
)

func testDSN() string {
	return os.Getenv("FAIRRATE_TEST_DB_DSN")
}

func newTestStore(t *testing.T) Store {
	t.Helper()
	dsn := testDSN()
	if dsn == "" {
		t.Skip("FAIRRATE_TEST_DB_DSN not set; skipping PostgreSQL store test")
	}
	store, err := NewStore(dsn)
	if err != nil {
		t.Skipf("cannot connect to postgres: %v", err)
	}
	return store
}

func TestStoreInvestorCRUD(t *testing.T) {
	store := newTestStore(t)
	inv := &Investor{
		ID:        "inv-test-1",
		Email:     "alice@example.com",
		Name:      "Alice",
		CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateInvestor(inv); err != nil {
		t.Fatalf("CreateInvestor: %v", err)
	}
	got, err := store.GetInvestor("inv-test-1")
	if err != nil {
		t.Fatalf("GetInvestor: %v", err)
	}
	if got.Email != "alice@example.com" {
		t.Errorf("expected alice@example.com, got %s", got.Email)
	}
	list, err := store.ListInvestors()
	if err != nil {
		t.Fatalf("ListInvestors: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("expected at least one investor")
	}
	if err := store.UpdateInvestorPublicKey("inv-test-1", "ab"); err != nil {
		t.Fatalf("UpdateInvestorPublicKey: %v", err)
	}
}

func TestStorePropertyCRUD(t *testing.T) {
	store := newTestStore(t)
	p := &Property{
		ID:               "prop-test-1",
		Name:             "Test Property",
		Address:          "123 Main St",
		AuthorizedSupply: 1000,
		IssuedSupply:     0,
		Active:           true,
		CreatedAt:        time.Now().UTC(),
		OwnerAdminID:     "admin-1",
	}
	if err := store.CreateProperty(p); err != nil {
		t.Fatalf("CreateProperty: %v", err)
	}
	got, err := store.GetProperty("prop-test-1")
	if err != nil {
		t.Fatalf("GetProperty: %v", err)
	}
	if got.AuthorizedSupply != 1000 {
		t.Errorf("expected authorized_supply 1000, got %d", got.AuthorizedSupply)
	}
	if err := store.UpdatePropertySupply("prop-test-1", 200); err != nil {
		t.Fatalf("UpdatePropertySupply: %v", err)
	}
	if err := store.SetPropertyActive("prop-test-1", false); err != nil {
		t.Fatalf("SetPropertyActive: %v", err)
	}
}

func TestStoreIssuanceAndTransfer(t *testing.T) {
	store := newTestStore(t)
	iss := &ShareIssuance{
		ID:           "iss-1",
		PropertyID:   "prop-test-1",
		InvestorID:   "inv-test-1",
		Quantity:     100,
		TransactionID: "tx-iss-1",
		IssuedAt:     time.Now().UTC(),
	}
	if err := store.CreateShareIssuance(iss); err != nil {
		t.Fatalf("CreateShareIssuance: %v", err)
	}
	list, err := store.ListShareIssuances("prop-test-1")
	if err != nil {
		t.Fatalf("ListShareIssuances: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("expected at least one issuance")
	}

	tr := &ShareTransfer{
		ID:            "tr-1",
		PropertyID:    "prop-test-1",
		SenderID:      "inv-test-1",
		RecipientID:   "inv-test-2",
		Quantity:      30,
		Nonce:         0,
		TransactionID: "tx-tr-1",
		TransferredAt: time.Now().UTC(),
	}
	if err := store.CreateShareTransfer(tr); err != nil {
		t.Fatalf("CreateShareTransfer: %v", err)
	}
	tlist, err := store.ListShareTransfers("prop-test-1")
	if err != nil {
		t.Fatalf("ListShareTransfers: %v", err)
	}
	if len(tlist) == 0 {
		t.Fatal("expected at least one transfer")
	}
}

func TestStoreRentalPeriodAndDistribution(t *testing.T) {
	store := newTestStore(t)
	rp := &RentalPeriod{
		ID:        "rp-1",
		PropertyID: "prop-test-1",
		StartTime: 0,
		EndTime:   30 * 86400,
		GrossRent: 300000,
		Expenses:  0,
		NetRent:   300000,
		Status:    "open",
		CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateRentalPeriod(rp); err != nil {
		t.Fatalf("CreateRentalPeriod: %v", err)
	}
	if err := store.UpdateRentalPeriodRent("rp-1", 300000, 0, 300000); err != nil {
		t.Fatalf("UpdateRentalPeriodRent: %v", err)
	}
	dist := &Distribution{
		ID:             "dist-1",
		RentalPeriodID: "rp-1",
		TotalNetRent:   300000,
		TotalShareDays: 3000,
		ComputedAt:     time.Now().UTC(),
		TransactionID:  "tx-dist-1",
	}
	if err := store.CreateDistribution(dist); err != nil {
		t.Fatalf("CreateDistribution: %v", err)
	}
	dists, err := store.ListDistributions("rp-1")
	if err != nil {
		t.Fatalf("ListDistributions: %v", err)
	}
	if len(dists) == 0 {
		t.Fatal("expected at least one distribution")
	}
	alloc := &Allocation{
		ID:            "alloc-1",
		DistributionID: "dist-1",
		InvestorID:    "inv-test-1",
		ShareDays:     3000,
		AmountCents:   300000,
	}
	if err := store.CreateAllocation(alloc); err != nil {
		t.Fatalf("CreateAllocation: %v", err)
	}
	allocs, err := store.ListAllocations("dist-1")
	if err != nil {
		t.Fatalf("ListAllocations: %v", err)
	}
	if len(allocs) == 0 {
		t.Fatal("expected at least one allocation")
	}
}

func TestStoreUserAuth(t *testing.T) {
	store := newTestStore(t)
	u := &User{
		ID:           "user-1",
		Email:        "alice@example.com",
		PasswordHash: "hash",
		Role:         RoleInvestor,
		InvestorID:   "inv-test-1",
		CreatedAt:    time.Now().UTC(),
	}
	if err := store.CreateUser(u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	got, err := store.GetUserByEmail("alice@example.com")
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if got.Role != RoleInvestor {
		t.Errorf("expected role investor, got %s", got.Role)
	}
	if _, err := store.GetUser("user-1"); err != nil {
		t.Fatalf("GetUser: %v", err)
	}
}
