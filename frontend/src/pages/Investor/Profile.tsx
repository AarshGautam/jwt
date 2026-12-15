import { useState } from 'react';
import { useAuth } from '../../auth';
import { registerInvestorKey, getInvestor } from '../../api';
import { decodePublicKeyHex, bytesToHex } from '../../crypto';

export function Profile() {
  const { user } = useAuth();
  const [publicKey, setPublicKey] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);
  const [investor, setInvestor] = useState<any>(null);

  useEffect(() => {
    if (!user) return;
    getInvestor(user.id)
      .then(setInvestor)
      .catch(() => {});
  }, [user]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    if (!user) return;
    try {
      // Validate it's a valid 32-byte public key
      decodePublicKeyHex(publicKey);
      await registerInvestorKey(user.id, publicKey);
      setSuccess('Public key registered successfully.');
      if (investor) investor.public_key = publicKey;
    } catch (err: any) {
      setError(err.message || 'Failed to register public key');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="container">
      <div className="page-header">
        <div>
          <h1>Profile</h1>
          <p className="page-subtitle">Manage your investor profile and cryptographic keys.</p>
        </div>
      </div>

      <div className="card">
        <h2>Investor Details</h2>
        {investor ? (
          <div className="form-grid">
            <div className="form-field">
              <label>ID</label>
              <div>{investor.id}</div>
            </div>
            <div className="form-field">
              <label>Name</label>
              <div>{investor.name}</div>
            </div>
            <div className="form-field">
              <label>Email</label>
              <div>{investor.email}</div>
            </div>
            <div className="form-field">
              <label>Public Key</label>
              <div style={{ fontFamily: 'monospace', fontSize: '0.85rem', wordBreak: 'break-all' }}>
                {investor.public_key || '<not registered>'}
              </div>
            </div>
          </div>
        ) : (
          <div className="empty">Loading profile…</div>
        )}
      </div>

      <div className="card">
        <h2>Register Ed25519 Public Key</h2>
        <p style={{ fontSize: '0.9rem', color: '#6b7280', marginBottom: '1rem' }}>
          Your public key is used by validators to verify your signed share transfers.
        </p>
        {error && <div className="alert alert-error">{error}</div>}
        {success && <div className="alert alert-success">{success}</div>}
        <form onSubmit={handleSubmit} className="form-grid">
          <div className="form-field" style={{ gridColumn: '1 / -1' }}>
            <label>Public Key (hex, 64 chars)</label>
            <input
              required
              value={publicKey}
              onChange={(e) => setPublicKey(e.target.value)}
              placeholder="64-character hex ed25519 public key"
              style={{ fontFamily: 'monospace', fontSize: '0.85rem' }}
            />
            <p style={{ fontSize: '0.8rem', color: '#6b7280', marginTop: '0.25rem' }}>
              Generate a key pair off-chain and paste the public key here. Keep your private key secret.
            </p>
          </div>
          <div className="form-actions" style={{ gridColumn: '1 / -1' }}>
            <button type="submit" className="btn btn-primary" disabled={loading || publicKey.length !== 64}>
              {loading ? 'Registering…' : 'Register Public Key'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
