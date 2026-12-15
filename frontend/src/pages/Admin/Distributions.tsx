import { useState, useEffect } from 'react';
import { useAuth } from '../../auth';
import {
  createDistribution,
  listDistributions,
  listAllocations,
  listRentalPeriods,
} from '../../api';

export function Distributions() {
  const { user } = useAuth();
  const [periods, setPeriods] = useState<any[]>([]);
  const [distributions, setDistributions] = useState<any[]>([]);
  const [periodId, setPeriodId] = useState('');
  const [privateKey, setPrivateKey] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);
  const [selectedDist, setSelectedDist] = useState<string | null>(null);
  const [allocations, setAllocations] = useState<any[]>([]);

  useEffect(() => {
    listRentalPeriods().then(setPeriods).catch(() => {});
  }, []);

  useEffect(() => {
    listDistributions().then(setDistributions).catch(() => {});
  }, []);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    if (!periodId) {
      setError('Select a rental period.');
      return;
    }
    setLoading(true);
    try {
      await createDistribution({
        rental_period_id: periodId,
        private_key: privateKey || undefined,
      });
      setSuccess('Distribution submitted to validator network.');
      setPrivateKey('');
      listDistributions().then(setDistributions);
    } catch (err: any) {
      setError(err.message || 'Distribution failed');
    } finally {
      setLoading(false);
    }
  };

  const viewAllocations = async (distId: string) => {
    setSelectedDist(distId);
    try {
      const allocs = await listAllocations(distId);
      setAllocations(allocs);
    } catch (err: any) {
      setError(err.message);
    }
  };

  if (error) return <div className="alert alert-error">{error}</div>;

  return (
    <div className="container">
      <div className="page-header">
        <div>
          <h1>Rental Distributions</h1>
          <p className="page-subtitle">Trigger time-weighted rental income distribution for a rental period.</p>
        </div>
      </div>

      {success && <div className="alert alert-success">{success}</div>}

      <div className="card">
        <h2>New Distribution</h2>
        <form onSubmit={handleCreate} className="form-grid">
          <div className="form-field">
            <label>Rental Period</label>
            <select required value={periodId} onChange={(e) => setPeriodId(e.target.value)}>
              <option value="">Select a rental period</option>
              {periods.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.id} (net rent: ${((p.net_rent) / 100).toFixed(2)})
                </option>
              ))}
            </select>
          </div>
          <div className="form-field" style={{ gridColumn: '1 / -1' }}>
            <label>Admin Private Key (hex — prototype dev signing)</label>
            <input
              type="text"
              value={privateKey}
              onChange={(e) => setPrivateKey(e.target.value)}
              placeholder="Ed25519 private key to sign distribution transaction"
              style={{ fontFamily: 'monospace', fontSize: '0.85rem' }}
            />
          </div>
          <div className="form-actions" style={{ gridColumn: '1 / -1' }}>
            <button type="submit" className="btn btn-primary" disabled={loading || !user}>
              {loading ? 'Submitting…' : 'Submit Distribution'}
            </button>
          </div>
        </form>
      </div>

      <div className="card">
        <h2>Computed Distributions</h2>
        {distributions.length === 0 ? (
          <div className="empty">No distributions yet.</div>
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Rental Period</th>
                  <th>Net Rent</th>
                  <th>Total Share-Days</th>
                  <th>Tx ID</th>
                  <th>Computed At</th>
                  <th>Action</th>
                </tr>
              </thead>
              <tbody>
                {distributions.map((d) => (
                  <tr key={d.id}>
                    <td>{d.rental_period_id}</td>
                    <td className="money money-positive">${(d.total_net_rent / 100).toFixed(2)}</td>
                    <td>{(d.total_share_days ?? 0).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })}</td>
                    <td style={{ fontFamily: 'monospace', fontSize: '0.85rem' }}>{d.transaction_id || '—'}</td>
                    <td>{new Date(d.computed_at).toLocaleDateString()}</td>
                    <td>
                      <button className="btn btn-primary btn-sm" onClick={() => viewAllocations(d.id)}>
                        View Allocations
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {selectedDist && (
        <div className="card">
          <h2>Allocations — {selectedDist}</h2>
          {allocations.length === 0 ? (
            <div className="empty">No allocations for this distribution.</div>
          ) : (
            <div className="table-wrap">
              <table>
                <thead><tr><th>Investor</th><th>Share-Days</th><th>Amount</th></tr></thead>
                <tbody>
                  {allocations.map((a) => (
                    <tr key={a.id}>
                      <td>{a.investor_id}</td>
                      <td>{a.share_days.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })}</td>
                      <td className="money money-positive">${(a.amount_cents / 100).toFixed(2)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
