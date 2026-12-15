import { useState } from 'react';
import { useAuth } from '../../auth';
import { createTransfer, listProperties } from '../../api';
import { transactionHash, signTransactionHash, decodePrivateKeyHex, bytesToHex } from '../../crypto';

export function Transfer() {
  const { user } = useAuth();
  const [properties, setProperties] = useState<any[]>([]);
  const [recipientId, setRecipientId] = useState('');
  const [quantity, setQuantity] = useState('');
  const [nonce, setNonce] = useState('0');
  const [propertyId, setPropertyId] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    listProperties().then(setProperties).catch(() => {});
  }, []);

  const maxNonce = properties.length ? Math.max(...properties.map((p) => p.issued_supply)) : 0;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    if (!user || !user.privateKey) {
      setError('Private key is required to sign transfers. Log in with your Ed25519 private key.');
      return;
    }
    const qty = parseInt(quantity, 10);
    const n = parseInt(nonce, 10);
    if (!propertyId || !recipientId || !qty || qty <= 0 || n < 0) {
      setError('Please fill in all fields with valid values.');
      return;
    }

    setLoading(true);
    try {
      const txId = 'tx-' + crypto.randomUUID();
      const timestamp = Math.floor(Date.now() / 1000);

      const txInput = {
        id: txId,
        type: 'transfer',
        property_id: propertyId,
        sender: user.id,
        recipient: recipientId,
        quantity: qty,
        nonce: n,
        timestamp,
        payload: null,
      };

      const hashHex = await transactionHash(txInput);
      const signatureHex = await signTransactionHash(hashHex, user.privateKey);

      await createTransfer({
        property_id: propertyId,
        sender_id: user.id,
        recipient_id: recipientId,
        quantity: qty,
        nonce: n,
        signature: signatureHex,
      });

      setSuccess(`Transfer of ${qty.toLocaleString()} shares submitted and signed (tx: ${txId}).`);
      setQuantity('');
    } catch (err: any) {
      setError(err.message || 'Transfer failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="container">
      <div className="page-header">
        <div>
          <h1>Transfer Shares</h1>
          <p className="page-subtitle">Request a cryptographically signed transfer of your fractional shares.</p>
        </div>
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      {success && <div className="alert alert-success">{success}</div>}

      <div className="card">
        <h2>New Transfer</h2>
        <p style={{ fontSize: '0.9rem', color: '#6b7280', marginBottom: '1rem' }}>
          The transaction is signed client-side with your Ed25519 private key before submission.
        </p>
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
            <label>Recipient Investor ID</label>
            <input required value={recipientId} onChange={(e) => setRecipientId(e.target.value)} placeholder="e.g. inv-2" />
          </div>
          <div className="form-field">
            <label>Quantity (shares)</label>
            <input required type="number" min="1" value={quantity} onChange={(e) => setQuantity(e.target.value)} />
          </div>
          <div className="form-field">
            <label>Nonce</label>
            <input required type="number" min="0" value={nonce} onChange={(e) => setNonce(e.target.value)} />
            <p style={{ fontSize: '0.8rem', color: '#6b7280', marginTop: '0.25rem' }}>
              Must be unique per transfer from your account (replay protection).
            </p>
          </div>
          <div className="form-actions" style={{ gridColumn: '1 / -1' }}>
            <button type="submit" className="btn btn-primary" disabled={loading || !user?.privateKey}>
              {loading ? 'Signing & Submitting…' : 'Sign & Submit Transfer'}
            </button>
          </div>
        </form>
      </div>

      {!user?.privateKey && (
        <div className="alert alert-info">
          <strong>Private key required:</strong> Log in again with your Ed25519 private key (hex, 128 chars) to sign transfers.
        </div>
      )}
    </div>
  );
}
