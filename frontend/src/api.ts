const API_BASE = import.meta.env.VITE_API_BASE || '/api';

async function request(path: string, opts: RequestInit = {}): Promise<Response> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(opts.headers as Record<string, string>),
  };
  const res = await fetch(`${API_BASE}${path}`, { ...opts, headers });
  return res;
}

async function json<T>(path: string, opts: RequestInit = {}): Promise<T> {
  const res = await request(path, opts);
  if (!res.ok) {
    let msg = `Request failed (${res.status})`;
    try {
      const body = await res.json();
      if (body.error) msg = body.error;
    } catch {}
    throw new Error(msg);
  }
  if (res.status === 204) return undefined as T;
  return res.json();
}

// ---------- Properties ----------
export interface Property {
  id: string;
  name: string;
  address: string;
  authorized_supply: number;
  issued_supply: number;
  active: boolean;
  created_at: string;
  owner_admin_id: string;
}

export function listProperties(): Promise<Property[]> {
  return json<Property[]>('/api/v1/properties');
}

export function getProperty(id: string): Promise<Property> {
  return json<Property>(`/api/v1/properties/${id}`);
}

export function createProperty(body: {
  name: string;
  address: string;
  authorized_supply: number;
  owner_admin_id: string;
  active?: boolean;
}): Promise<Property> {
  return json<Property>('/api/v1/properties', {
    method: 'POST',
    body: JSON.stringify(body),
  });
}

export function activateProperty(id: string, active: boolean): Promise<any> {
  return json('/api/v1/properties/' + id + '/activate', {
    method: 'POST',
    body: JSON.stringify({ active }),
  });
}

// ---------- Investors ----------
export interface Investor {
  id: string;
  email: string;
  name: string;
  public_key?: string;
  created_at: string;
}

export function createInvestor(body: { id: string; email: string; name: string }): Promise<Investor> {
  return json<Investor>('/api/v1/investors', { method: 'POST', body: JSON.stringify(body) });
}

export function getInvestor(id: string): Promise<Investor> {
  return json<Investor>(`/api/v1/investors/${id}`);
}

export function listInvestors(): Promise<Investor[]> {
  return json<Investor[]>('/api/v1/investors');
}

export function registerInvestorKey(id: string, publicKey: string): Promise<any> {
  return json(`/api/v1/investors/${id}/key`, {
    method: 'POST',
    body: JSON.stringify({ public_key: publicKey }),
  });
}

// ---------- Administrators ----------
export interface Administrator {
  id: string;
  email: string;
  name: string;
  created_at: string;
}

export function createAdministrator(body: {
  id: string;
  email: string;
  name: string;
}): Promise<Administrator> {
  return json<Administrator>('/api/v1/administrators', {
    method: 'POST',
    body: JSON.stringify(body),
  });
}

export function getAdministrator(id: string): Promise<Administrator> {
  return json<Administrator>(`/api/v1/administrators/${id}`);
}

// ---------- Issuances ----------
export interface Issuance {
  id: string;
  property_id: string;
  investor_id: string;
  quantity: number;
  transaction_id?: string;
  issued_at: string;
}

export function createIssuance(body: {
  property_id: string;
  investor_id: string;
  quantity: number;
  owner_admin_id: string;
  private_key?: string;
}): Promise<any> {
  return json('/api/v1/issuances', {
    method: 'POST',
    body: JSON.stringify(body),
  });
}

export function listIssuances(property_id?: string): Promise<Issuance[]> {
  const qs = property_id ? `?property_id=${encodeURIComponent(property_id)}` : '';
  return json<Issuance[]>(`/api/v1/issuances${qs}`);
}

// ---------- Transfers ----------
export interface Transaction {
  id: string;
  type: string;
  property_id: string;
  sender: string;
  recipient: string;
  quantity: number;
  nonce: number;
  timestamp: number;
  signature?: string;
}

export function createTransfer(body: {
  property_id: string;
  sender_id: string;
  recipient_id: string;
  quantity: number;
  nonce: number;
  signature: string; // hex
}): Promise<any> {
  return json('/api/v1/transfers', {
    method: 'POST',
    body: JSON.stringify(body),
  });
}

export function listTransfers(property_id?: string): Promise<any[]> {
  const qs = property_id ? `?property_id=${encodeURIComponent(property_id)}` : '';
  return json<any[]>(`/api/v1/transfers${qs}`);
}

// ---------- Balances ----------
export interface Balance {
  property_id: string;
  investor_id: string;
  shares: number;
}

export function getBalance(property_id: string, investor_id: string): Promise<Balance> {
  return json<Balance>(
    `/api/v1/balances?property_id=${encodeURIComponent(property_id)}&investor_id=${encodeURIComponent(investor_id)}`
  );
}

// ---------- Rental Periods ----------
export interface RentalPeriod {
  id: string;
  property_id: string;
  start_time: number;
  end_time: number;
  gross_rent: number;
  expenses: number;
  net_rent: number;
  status: string;
  created_at: string;
}

export function createRentalPeriod(body: {
  id: string;
  property_id: string;
  start_time: number;
  end_time: number;
  gross_rent: number;
  expenses: number;
}): Promise<RentalPeriod> {
  return json<RentalPeriod>('/api/v1/rental-periods', {
    method: 'POST',
    body: JSON.stringify(body),
  });
}

export function listRentalPeriods(property_id?: string): Promise<RentalPeriod[]> {
  const qs = property_id ? `?property_id=${encodeURIComponent(property_id)}` : '';
  return json<RentalPeriod[]>(`/api/v1/rental-periods${qs}`);
}

export function updateRentalPeriodRent(id: string, grossRent: number, expenses: number): Promise<RentalPeriod> {
  return json<RentalPeriod>(`/api/v1/rental-periods/${id}/rent`, {
    method: 'POST',
    body: JSON.stringify({ gross_rent: grossRent, expenses }),
  });
}

export function setRentalPeriodStatus(id: string, status: string): Promise<any> {
  return json(`/api/v1/rental-periods/${id}/status`, {
    method: 'POST',
    body: JSON.stringify({ status }),
  });
}

// ---------- Expenses ----------
export interface Expense {
  id: string;
  rental_period_id: string;
  description: string;
  amount: number;
  submitted_by: string;
  receipt_ref?: string;
  created_at: string;
}

export function createExpense(body: {
  id: string;
  rental_period_id: string;
  description: string;
  amount: number;
  submitted_by: string;
  receipt_ref?: string;
}): Promise<Expense> {
  return json<Expense>('/api/v1/expenses', { method: 'POST', body: JSON.stringify(body) });
}

export function listExpenses(rental_period_id: string): Promise<Expense[]> {
  return json<Expense[]>(
    `/api/v1/expenses?rental_period_id=${encodeURIComponent(rental_period_id)}`
  );
}

// ---------- Distributions ----------
export interface Distribution {
  id: string;
  rental_period_id: string;
  total_net_rent: number;
  total_share_days?: number;
  computed_at: string;
  transaction_id?: string;
}

export interface Allocation {
  id: string;
  distribution_id: string;
  investor_id: string;
  share_days: number;
  amount_cents: number;
}

export function createDistribution(body: {
  rental_period_id: string;
  private_key?: string;
}): Promise<any> {
  return json('/api/v1/distributions', {
    method: 'POST',
    body: JSON.stringify(body),
  });
}

export function listDistributions(rental_period_id?: string): Promise<Distribution[]> {
  const qs = rental_period_id ? `?rental_period_id=${encodeURIComponent(rental_period_id)}` : '';
  return json<Distribution[]>(`/api/v1/distributions${qs}`);
}

export function listAllocations(distribution_id: string): Promise<Allocation[]> {
  return json<Allocation[]>(`/api/v1/distributions/${distribution_id}/allocations`);
}

// ---------- Health ----------
export function health(): Promise<any> {
  return json('/health');
}
