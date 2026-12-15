import { useState } from 'react';
import { useAuth } from '../../auth';
import { createIssuance, listProperties, listInvestors } from '../../api';

export function Issuance() {
  const { user } = useAuth();
  const [properties, setProperties] = useState<any[]>([]);
  const [investors, setInvestors] = useState<any[]>([]);
  const [propertyId, setPropertyId] = useState('');
  const [investorId, setInvestorId] = useState('');
  const [quantity, setQuantity] = useState('');
  const [privateKey, setPrivateKey] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    Promise.all([listProperties(), listInvestors()])
      .then(([props, invs]) => { setProperties(props); setInvestors(invs); })
      .catch(() => {});
  }, []);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    const qty = parseInt(quantity, 10);
    if (!propertyId || !investorId || !qty || qty <= 0) {
      setError('Please select a property, investor, and enter a positive quantity.');
      return;
    }
    setLoading(true);
    try {
      await createIssuance({
        property_id: propertyId,
        investor_id: investorId,
        quantity: qty,
        owner_admin_id: user?.id || '',
        private_key: privateKey || undefined,
      });
      setSuccess(`Issued ${qty.toLocaleString()} shares to ${investorId}.`);
      setQuantity('');
    } catch (err: any) {
      setError(err.message || 'Issuance failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="container">
      <div className="page-header">
        <div>
          <h1>Authorise Share Issuance</h1>
          <p className="page-subtitle">Issue authorised fractional shares to an investor (on-chain).</p>
        </div>
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      {success && <div className="alert alert-success">{success}</div>}

      <div className="card">
        <h2>New Issuance</h2>
        <form onSubmit={handleSubmit} className="form-grid">
          <div className="form-field">
            <label>Property</label>
            <select required value={propertyId} onChange={(e) => setPropertyId(e.target.value)}>
              <option value="">Select a property</option>
              {properties.map((p) => (
                <option key={p.id} value={p.id}>{p.name}</option>
              ))}
            </select>
          </div>
          <div className="form-field">
            <label>Investor</label>
            <select required value={investorId} onChange={(e) => setInvestorId(e.target.value)}>
              <option value="">Select an investor</option>
              {investors.map((inv) => (
                <option key={inv.id} value={inv.id}>{inv.name} ({inv.id})</option>
              ))}
            </select>
          </div>
          <div className="form-field">
            <label>Quantity (shares)</label>
            <input required type="number" min="1" value={quantity} onChange={(e) => setQuantity(e.target.value)} />
          </div>
          <div className="form-field" style={{ gridColumn: '1 / -1' }}>
            <label>Admin Private Key (hex — prototype dev signing)</label>
            <input
              type="text"
              value={privateKey}
              onChange={(e) => setPrivateKey(e.target.value)}
              placeholder="Ed25519 private key to sign issuance transaction"
              style={{ fontFamily: 'monospace', fontSize: '0.85rem' }}
            />
            <p style={{ fontSize: '0.8rem', color: '#6b7280', marginTop: '0.25rem' }}>
              Leave blank to submit unsigned (issuance is authorised by owner-admin check).
            </p>
          </div>
          <div className="form-actions" style={{ gridColumn: '1 / -1' }}>
            <button type="submit" className="btn btn-primary" disabled={loading || !user}>
              {loading ? 'Issuing…' : 'Authorise Issuance'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
