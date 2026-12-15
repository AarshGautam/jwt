import { useState, useEffect } from 'react';
import { useAuth } from '../../auth';
import {
  createRentalPeriod,
  listRentalPeriods,
  updateRentalPeriodRent,
  setRentalPeriodStatus,
  listProperties,
} from '../../api';

export function RentalPeriods() {
  const { user } = useAuth();
  const [properties, setProperties] = useState<any[]>([]);
  const [periods, setPeriods] = useState<any[]>([]);
  const [id, setId] = useState('');
  const [propertyId, setPropertyId] = useState('');
  const [startTime, setStartTime] = useState('');
  const [endTime, setEndTime] = useState('');
  const [grossRent, setGrossRent] = useState('');
  const [expenses, setExpenses] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    listProperties().then(setProperties).catch(() => {});
  }, []);

  const loadPeriods = () => {
    listRentalPeriods().then(setPeriods).catch(() => {});
  };

  useEffect(() => { loadPeriods(); }, []);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (!id || !propertyId || !startTime || !endTime) {
      setError('All fields are required.');
      return;
    }
    setLoading(true);
    try {
      await createRentalPeriod({
        id,
        property_id: propertyId,
        start_time: parseInt(startTime, 10),
        end_time: parseInt(endTime, 10),
        gross_rent: parseInt(grossRent, 10) || 0,
        expenses: parseInt(expenses, 10) || 0,
      });
      setSuccess('Rental period created.');
      setId(''); setPropertyId(''); setStartTime(''); setEndTime(''); setGrossRent(''); setExpenses('');
      loadPeriods();
    } catch (err: any) {
      setError(err.message || 'Failed to create rental period');
    } finally {
      setLoading(false);
    }
  };

  const handleSetRent = async (pid: string, currentGross: number, currentExp: number) => {
    const g = prompt('Gross rent (cents):', String(currentGross));
    if (g === null) return;
    const e = prompt('Expenses (cents):', String(currentExp));
    if (e === null) return;
    try {
      await updateRentalPeriodRent(pid, parseInt(g, 10), parseInt(e, 10));
      setSuccess('Rent and expenses updated.');
      loadPeriods();
    } catch (err: any) {
      setError(err.message || 'Failed to update rent');
    }
  };

  const handleSetStatus = async (pid: string, status: string) => {
    try {
      await setRentalPeriodStatus(pid, status);
      setSuccess(`Period marked as ${status}.`);
      loadPeriods();
    } catch (err: any) {
      setError(err.message || 'Failed to update status');
    }
  };

  return (
    <div className="container">
      <div className="page-header">
        <div>
          <h1>Rental Periods</h1>
          <p className="page-subtitle">Define tenancy windows and net distributable rent per property.</p>
        </div>
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      {success && <div className="alert alert-success">{success}</div>}

      <div className="card">
        <h2>New Rental Period</h2>
        <form onSubmit={handleCreate} className="form-grid">
          <div className="form-field">
            <label>Period ID</label>
            <input required value={id} onChange={(e) => setId(e.target.value)} />
          </div>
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
            <label>Start Time (unix seconds)</label>
            <input required type="number" value={startTime} onChange={(e) => setStartTime(e.target.value)} />
          </div>
          <div className="form-field">
            <label>End Time (unix seconds)</label>
            <input required type="number" value={endTime} onChange={(e) => setEndTime(e.target.value)} />
          </div>
          <div className="form-field">
            <label>Gross Rent (cents)</label>
            <input type="number" min="0" value={grossRent} onChange={(e) => setGrossRent(e.target.value)} />
          </div>
          <div className="form-field">
            <label>Expenses (cents)</label>
            <input type="number" min="0" value={expenses} onChange={(e) => setExpenses(e.target.value)} />
          </div>
          <div className="form-actions" style={{ gridColumn: '1 / -1' }}>
            <button type="submit" className="btn btn-primary" disabled={loading || !user}>
              {loading ? 'Creating…' : 'Create Rental Period'}
            </button>
          </div>
        </form>
      </div>

      <div className="card">
        <h2>Existing Rental Periods</h2>
        {periods.length === 0 ? <div className="empty">No rental periods.</div> : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>ID</th><th>Property</th><th>Start</th><th>End</th><th>Gross Rent</th><th>Expenses</th><th>Net Rent</th><th>Status</th><th>Actions</th>
                </tr>
              </thead>
              <tbody>
                {periods.map((p) => (
                  <tr key={p.id}>
                    <td>{p.id}</td>
                    <td>{p.property_id}</td>
                    <td>{new Date(p.start_time * 1000).toLocaleDateString()}</td>
                    <td>{new Date(p.end_time * 1000).toLocaleDateString()}</td>
                    <td className="money">${(p.gross_rent / 100).toFixed(2)}</td>
                    <td className="money">${(p.expenses / 100).toFixed(2)}</td>
                    <td className="money money-positive">${(p.net_rent / 100).toFixed(2)}</td>
                    <td><span className={`badge badge-${p.status}`}>{p.status}</span></td>
                    <td>
                      <button className="btn btn-primary btn-sm" onClick={() => handleSetRent(p.id, p.gross_rent, p.expenses)}>
                        Set Rent
                      </button>
                      <button
                        className="btn btn-outline btn-sm"
                        onClick={() => handleSetStatus(p.id, p.status === 'open' ? 'distributed' : 'open')}
                      >
                        {p.status === 'open' ? 'Mark Distributed' : 'Reopen'}
                      </button>
                    </td>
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
