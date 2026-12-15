import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { createInvestor, createAdministrator } from '../api';

export function Register() {
  const [role, setRole] = useState<'investor' | 'administrator'>('investor');
  const [id, setId] = useState('');
  const [email, setEmail] = useState('');
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const navigate = useNavigate();

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      if (role === 'investor') {
        await createInvestor({ id, email, name });
        navigate('/login');
      } else {
        await createAdministrator({ id, email, name });
        navigate('/login');
      }
    } catch (err: any) {
      setError(err.message || 'Registration failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="container">
      <div className="card" style={{ maxWidth: 460, margin: '2rem auto' }}>
        <h2>Register</h2>
        <p className="page-subtitle">Create a new investor or administrator profile.</p>
        {error && <div className="alert alert-error">{error}</div>}
        <form onSubmit={handleSubmit} className="form-grid">
          <div className="form-field">
            <label>Role</label>
            <select value={role} onChange={(e) => setRole(e.target.value as any)}>
              <option value="investor">Investor</option>
              <option value="administrator">Administrator</option>
            </select>
          </div>
          <div className="form-field">
            <label>ID</label>
            <input required value={id} onChange={(e) => setId(e.target.value)} placeholder="e.g. inv-1" />
          </div>
          <div className="form-field">
            <label>Email</label>
            <input required type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
          </div>
          <div className="form-field">
            <label>Name</label>
            <input required value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="form-actions" style={{ gridColumn: '1 / -1' }}>
            <button type="submit" className="btn btn-primary" disabled={loading}>
              {loading ? 'Creating…' : 'Create Account'}
            </button>
            <button type="button" className="btn btn-outline" onClick={() => navigate('/login')}>
              Back to Login
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
