import { useState, useEffect } from 'react';
import { listProperties, getBalance } from '../../api';
import { useAuth } from '../../auth';

export function Balances() {
  const { user } = useAuth();
  const [properties, setProperties] = useState<any[]>([]);
  const [balances, setBalances] = useState<Record<string, number>>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!user) return;
    let cancelled = false;
    listProperties()
      .then((props) => {
        if (cancelled) return;
        setProperties(props);
        return Promise.all(
          props.map((p) =>
            getBalance(p.id, user.id)
              .then((b) => ({ propertyId: p.id, shares: b.shares }))
              .catch(() => ({ propertyId: p.id, shares: 0 }))
          )
        );
      })
      .then((results) => {
        if (cancelled) return;
        const map: Record<string, number> = {};
        results.forEach((r) => { map[r.propertyId] = r.shares; });
        setBalances(map);
        setLoading(false);
      })
      .catch((err) => setError(err.message));
    return () => { cancelled = true; };
  }, [user]);

  if (loading) return <div className="loading">Loading balances…</div>;
  if (error) return <div className="alert alert-error">{error}</div>;

  const entries = properties.map((p) => ({
    ...p,
    shares: balances[p.id] ?? 0,
  }));

  return (
    <div className="container">
      <div className="page-header">
        <div>
          <h1>My Balances</h1>
          <p className="page-subtitle">Your fractional share positions across properties.</p>
        </div>
      </div>
      {entries.length === 0 && <div className="empty">No properties found.</div>}
      <div className="card">
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Property</th>
                <th>Address</th>
                <th>Your Shares</th>
                <th>Total Issued</th>
                <th>Ownership %</th>
              </tr>
            </thead>
            <tbody>
              {entries.map((p) => {
                const pct = p.issued_supply > 0 ? ((p.shares / p.issued_supply) * 100).toFixed(2) : '0.00';
                return (
                  <tr key={p.id}>
                    <td>{p.name}</td>
                    <td>{p.address}</td>
                    <td className="money">{p.shares.toLocaleString()}</td>
                    <td>{p.issued_supply.toLocaleString()}</td>
                    <td>{pct}%</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
