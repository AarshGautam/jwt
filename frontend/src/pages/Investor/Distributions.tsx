import { useState, useEffect } from 'react';
import { listDistributions, listAllocations, listRentalPeriods } from '../../api';
import { useAuth } from '../../auth';

export function Distributions() {
  const { user } = useAuth();
  const [distributions, setDistributions] = useState<any[]>([]);
  const [allocations, setAllocations] = useState<any[]>([]);
  const [selectedDist, setSelectedDist] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!user) return;
    listDistributions()
      .then(setDistributions)
      .catch((err) => setError(err.message))
      .finally(() => setLoading(false));
  }, [user]);

  const loadAllocations = async (distId: string) => {
    try {
      const allocs = await listAllocations(distId);
      setAllocations(allocs);
      setSelectedDist(distId);
    } catch (err: any) {
      setError(err.message);
    }
  };

  if (loading) return <div className="loading">Loading distributions…</div>;
  if (error) return <div className="alert alert-error">{error}</div>;

  const myAllocs = selectedDist ? allocations.filter((a) => a.investor_id === user?.id) : [];

  return (
    <div className="container">
      <div className="page-header">
        <div>
          <h1>Rental Distributions</h1>
          <p className="page-subtitle">Time-weighted rental income allocated to your shares.</p>
        </div>
      </div>

      <div className="card">
        <h2>Distributions</h2>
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
                      <button
                        className="btn btn-primary btn-sm"
                        onClick={() => loadAllocations(d.id)}
                      >
                        View My Allocation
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
          <h2>My Allocation — {selectedDist}</h2>
          {myAllocs.length === 0 ? (
            <div className="empty">No allocation for your investor ID in this distribution.</div>
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Investor</th>
                    <th>Share-Days</th>
                    <th>Amount</th>
                  </tr>
                </thead>
                <tbody>
                  {myAllocs.map((a) => (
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
