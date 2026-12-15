import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useAuth } from '../auth';

export function Login() {
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<'investor' | 'administrator'>('investor');
  const [id, setId] = useState('');
  const [privateKey, setPrivateKey] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const navigate = useNavigate();
  const { login } = useAuth();

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const user = {
        id,
        email,
        role: role as any,
        investor_id: role === 'investor' ? id : undefined,
        privateKey: privateKey || undefined,
      };
      login(user);
      navigate(role === 'administrator' ? '/admin/properties' : '/investor/balances');
    } catch (err: any) {
      setError(err.message || 'Login failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="container">
      <div className="card" style={{ maxWidth: 420, margin: '4rem auto' }}>
        <h2>Login to FairRate</h2>
        <p className="page-subtitle">Prototype access — enter your credentials and optional private key for signing transfers.</p>
        {error && <div className="alert alert-error">{error}</div>}
        <form onSubmit={handleSubmit} className="form-grid">
          <div className="form-field">
            <label>User ID</label>
            <input
              required
              value={id}
              onChange={(e) => setId(e.target.value)}
              placeholder="e.g. inv-1 or admin-1"
            />
          </div>
          <div className="form-field">
            <label>Email</label>
            <input required type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
          </div>
          <div className="form-field">
            <label>Role</label>
            <select value={role} onChange={(e) => setRole(e.target.value as any)}>
              <option value="investor">Investor</option>
              <option value="administrator">Administrator</option>
            </select>
          </div>
          <div className="form-field" style={{ gridColumn: '1 / -1' }}>
            <label>Private Key (hex, 128 chars — prototype only)</label>
            <input
              type="text"
              value={privateKey}
              onChange={(e) => setPrivateKey(e.target.value)}
              placeholder="Ed25519 private key for signing transfers"
              style={{ fontFamily: 'monospace', fontSize: '0.85rem' }}
            />
            <p style={{ fontSize: '0.8rem', color: '#6b7280', marginTop: '0.25rem' }}>
              Leave blank if you only need to view data. Required to sign share transfers.
            </p>
          </div>
          <div className="form-actions" style={{ gridColumn: '1 / -1' }}>
            <button type="submit" className="btn btn-primary" disabled={loading}>
              {loading ? 'Signing in…' : 'Login'}
            </button>
          </div>
        </form>
        <p style={{ marginTop: '1rem', textAlign: 'center', fontSize: '0.9rem' }}>
          Don't have an account? <Link to="/register">Register</Link>
        </p>
      </div>
    </div>
  );
}
