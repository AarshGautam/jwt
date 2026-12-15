import { useState } from 'react';
import { useAuth } from '../../auth';
import { createProperty, listProperties, createAdministrator } from '../../api';

export function PropertyRegister() {
  const { user } = useAuth();
  const [name, setName] = useState('');
  const [address, setAddress] = useState('');
  const [authorizedSupply, setAuthorizedSupply] = useState('');
  const [active, setActive] = useState(true);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);
  const [properties, setProperties] = useState<any[]>([]);

  useEffect(() => {
    listProperties().then(setProperties).catch(() => {});
  }, []);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    const qty = parseInt(authorizedSupply, 10);
    if (!name || !address || !qty || qty <= 0) {
      setError('Please provide a valid name, address, and positive authorized supply.');
      return;
    }
    setLoading(true);
    try {
      await createProperty({
        name,
        address,
        authorized_supply: qty,
        owner_admin_id: user?.id || '',
        active,
      });
      setSuccess(`Property "${name}" registered.`);
      setName('');
      setAddress('');
      setAuthorizedSupply('');
      listProperties().then(setProperties);
    } catch (err: any) {
      setError(err.message || 'Registration failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="container">
      <div className="page-header">
        <div>
          <h1>Register Property</h1>
          <p className="page-subtitle">Register a new property and its authorised fractional share supply.</p>
        </div>
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      {success && <div className="alert alert-success">{success}</div>}

      <div className="card">
        <h2>New Property</h2>
        <form onSubmit={handleSubmit} className="form-grid">
          <div className="form-field">
            <label>Property Name</label>
            <input required value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="form-field">
            <label>Address</label>
            <input required value={address} onChange={(e) => setAddress(e.target.value)} />
          </div>
          <div className="form-field">
            <label>Authorized Share Supply</label>
            <input required type="number" min="1" value={authorizedSupply} onChange={(e) => setAuthorizedSupply(e.target.value)} />
          </div>
          <div className="form-field">
            <label>Active</label>
            <select value={active ? 'true' : 'false'} onChange={(e) => setActive(e.target.value === 'true')}>
              <option value="true">Yes</option>
              <option value="false">No</option>
            </select>
          </div>
          <div className="form-actions" style={{ gridColumn: '1 / -1' }}>
            <button type="submit" className="btn btn-primary" disabled={loading || !user}>
              {loading ? 'Registering…' : 'Register Property'}
            </button>
          </div>
        </form>
      </div>

      <div className="card">
        <h2>Registered Properties</h2>
        {properties.length === 0 ? <div className="empty">No properties registered.</div> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>Name</th><th>Address</th><th>Authorized Supply</th><th>Issued</th><th>Status</th><th>Admin</th></tr></thead>
              <tbody>
                {properties.map((p) => (
                  <tr key={p.id}>
                    <td>{p.name}</td>
                    <td>{p.address}</td>
                    <td>{p.authorized_supply.toLocaleString()}</td>
                    <td>{p.issued_supply.toLocaleString()}</td>
                    <td><span className={`badge ${p.active ? 'badge-active' : 'badge-inactive'}`}>{p.active ? 'Active' : 'Inactive'}</span></td>
                    <td>{p.owner_admin_id}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}
