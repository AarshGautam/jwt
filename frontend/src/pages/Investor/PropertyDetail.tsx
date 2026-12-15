import { useState, useEffect } from 'react';
import { useParams, Link } from 'react-router-dom';
import { getProperty, getBalance, listIssuances, listTransfers, listRentalPeriods } from '../../api';
import { useAuth } from '../../auth';

export function PropertyDetail() {
  const { id } = useParams();
  const { user, isInvestor } = useAuth();
  const [property, setProperty] = useState<any>(null);
  const [balance, setBalance] = useState<any>(null);
  const [issuances, setIssuances] = useState<any[]>([]);
  const [transfers, setTransfers] = useState<any[]>([]);
  const [periods, setPeriods] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!id) return;
    let cancelled = false;
    Promise.all([
      getProperty(id).catch(() => null),
      user ? getBalance(id, user.id).catch(() => null) : Promise.resolve(null),
      listIssuances(id).catch(() => [] as any[]),
      listTransfers(id).catch(() => [] as any[]),
      listRentalPeriods(id).catch(() => [] as any[]),
    ]).then(([p, b, iss, tr, per]) => {
      if (cancelled) return;
      setProperty(p);
      setBalance(b);
      setIssuances(iss);
      setTransfers(tr);
      setPeriods(per);
      setLoading(false);
    }).catch((err) => setError(err.message));
    return () => { cancelled = true; };
  }, [id, user]);

  if (loading) return <div className="loading">Loading property…</div>;
  if (error) return <div className="alert alert-error">{error}</div>;
  if (!property) return <div className="empty">Property not found.</div>;

  const myShares = balance?.shares ?? 0;

  return (
    <div className="container">
      <div className="page-header">
        <Link to="/" className="btn btn-outline btn-sm">← Back</Link>
        <div>
          <h1>{property.name}</h1>
          <p className="page-subtitle">{property.address}</p>
        </div>
      </div>

      <div className="card">
        <h2>Ownership</h2>
        <div className="form-grid">
          <div className="form-field">
            <label>Your Shares</label>
            <div className="money">{myShares.toLocaleString()}</div>
          </div>
          <div className="form-field">
            <label>Total Issued</label>
            <div>{property.issued_supply.toLocaleString()}</div>
          </div>
          <div className="form-field">
            <label>Authorized Supply</label>
            <div>{property.authorized_supply.toLocaleString()}</div>
          </div>
          <div className="form-field">
            <label>Status</label>
            <span className={`badge ${property.active ? 'badge-active' : 'badge-inactive'}`}>
              {property.active ? 'Active' : 'Inactive'}
            </span>
          </div>
        </div>
      </div>

      <div className="card">
        <h2>Share Issuances</h2>
        {issuances.length === 0 ? <div className="empty">No issuances.</div> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>Investor</th><th>Quantity</th><th>Tx ID</th><th>Issued At</th></tr></thead>
              <tbody>
                {issuances.map((i: any) => (
                  <tr key={i.id}>
                    <td>{i.investor_id}</td>
                    <td>{i.quantity.toLocaleString()}</td>
                    <td style={{ fontFamily: 'monospace', fontSize: '0.85rem' }}>{i.transaction_id}</td>
                    <td>{new Date(i.issued_at).toLocaleDateString()}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className="card">
        <h2>Transfers</h2>
        {transfers.length === 0 ? <div className="empty">No transfers.</div> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>From</th><th>To</th><th>Quantity</th><th>Tx ID</th><th>Transferred At</th></tr></thead>
              <tbody>
                {transfers.map((t: any) => (
                  <tr key={t.id}>
                    <td>{t.sender_id}</td>
                    <td>{t.recipient_id}</td>
                    <td>{t.quantity.toLocaleString()}</td>
                    <td style={{ fontFamily: 'monospace', fontSize: '0.85rem' }}>{t.transaction_id}</td>
                    <td>{new Date(t.transferred_at).toLocaleDateString()}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className="card">
        <h2>Rental Periods</h2>
        {periods.length === 0 ? <div className="empty">No rental periods.</div> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>Period</th><th>Net Rent</th><th>Status</th></tr></thead>
              <tbody>
                {periods.map((p: any) => (
                  <tr key={p.id}>
                    <td>{new Date(p.start_time * 1000).toLocaleDateString()} → {new Date(p.end_time * 1000).toLocaleDateString()}</td>
                    <td className="money money-positive">${(p.net_rent / 100).toFixed(2)}</td>
                    <td><span className={`badge badge-${p.status}`}>{p.status}</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {isInvestor && myShares > 0 && (
        <div className="form-actions">
          <Link to="/investor/transfer" className="btn btn-primary">Transfer Shares</Link>
        </div>
      )}
    </div>
  );
}
