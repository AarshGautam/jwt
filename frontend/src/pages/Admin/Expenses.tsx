import { useState, useEffect } from 'react';
import { useAuth } from '../../auth';
import { createExpense, listExpenses, listRentalPeriods } from '../../api';

export function Expenses() {
  const { user } = useAuth();
  const [periods, setPeriods] = useState<any[]>([]);
  [listRentalPeriods].forEach(() => {});
  const [expenses, setExpenses] = useState<any[]>([]);
  const [periodId, setPeriodId] = useState('');
  const [id, setId] = useState('');
  const [description, setDescription] = useState('');
  const [amount, setAmount] = useState('');
  const [submittedBy, setSubmittedBy] = useState(user?.id || '');
  const [receiptRef, setReceiptRef] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);
  const [viewPeriod, setViewPeriod] = useState<string | null>(null);

  useEffect(() => {
    listRentalPeriods().then(setPeriods).catch(() => {});
  }, []);

  const loadExpenses = (pid: string) => {
    setViewPeriod(pid);
    listExpenses(pid).then(setExpenses).catch(() => {});
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    if (!id || !periodId || !description || !submittedBy) {
      setError('All fields except receipt reference are required.');
      return;
    }
    setLoading(true);
    try {
      await createExpense({
        id,
        rental_period_id: periodId,
        description,
        amount: parseInt(amount, 10) || 0,
        submitted_by: submittedBy,
        receipt_ref: receiptRef || undefined,
      });
      setSuccess('Expense recorded.');
      setId(''); setDescription(''); setAmount(''); setReceiptRef('');
      loadExpenses(periodId);
    } catch (err: any) {
      setError(err.message || 'Failed to record expense');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="container">
      <div className="page-header">
        <div>
          <h1>Expenses</h1>
          <p className="page-subtitle">Record authorised expenses and maintenance costs against rental periods.</p>
        </div>
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      {success && <div className="alert alert-success">{success}</div>}

      <div className="card">
        <h2>Select Rental Period</h2>
        <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap' }}>
          {periods.map((p) => (
            <button
              key={p.id}
              type="button"
              className={`btn ${viewPeriod === p.id ? 'btn-primary' : 'btn-outline'} btn-sm`}
              onClick={() => loadExpenses(p.id)}
            >
              {p.id} — ${((p.gross_rent - p.expenses) / 100).toFixed(2)} net
            </button>
          ))}
        </div>
      </div>

      {viewPeriod && (
        <div className="card">
          <h2>Expenses — {viewPeriod}</h2>
          <form onSubmit={handleSubmit} className="form-grid">
            <div className="form-field" style={{ gridColumn: '1 / -1' }}>
              <label>Rental Period</label>
              <input disabled value={viewPeriod} />
            </div>
            <div className="form-field">
              <label>Expense ID</label>
              <input required value={id} onChange={(e) => setId(e.target.value)} />
            </div>
            <div className="form-field">
              <label>Description</label>
              <input required value={description} onChange={(e) => setDescription(e.target.value)} />
            </div>
            <div className="form-field">
              <label>Amount (cents)</label>
              <input required type="number" min="0" value={amount} onChange={(e) => setAmount(e.target.value)} />
            </div>
            <div className="form-field">
              <label>Submitted By</label>
              <input required value={submittedBy} onChange={(e) => setSubmittedBy(e.target.value)} />
            </div>
            <div className="form-field">
              <label>Receipt Ref (off-chain)</label>
              <input value={receiptRef} onChange={(e) => setReceiptRef(e.target.value)} />
            </div>
            <div className="form-actions" style={{ gridColumn: '1 / -1' }}>
              <button type="submit" className="btn btn-primary" disabled={loading || !user}>
                {loading ? 'Recording…' : 'Record Expense'}
              </button>
            </div>
          </form>

          <h3 style={{ marginTop: '1.5rem' }}>Recorded Expenses</h3>
          {expenses.length === 0 ? <div className="empty">No expenses recorded.</div> : (
            <div className="table-wrap">
              <table>
                <thead><tr><th>ID</th><th>Description</th><th>Amount</th><th>Submitted By</th><th>Receipt Ref</th><th>Created At</th></tr></thead>
                <tbody>
                  {expenses.map((e) => (
                    <tr key={e.id}>
                      <td>{e.id}</td>
                      <td>{e.description}</td>
                      <td className="money">${(e.amount / 100).toFixed(2)}</td>
                      <td>{e.submitted_by}</td>
                      <td>{e.receipt_ref || '—'}</td>
                      <td>{new Date(e.created_at).toLocaleDateString()}</td>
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
