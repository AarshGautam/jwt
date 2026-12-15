import { useState, useEffect } from 'react';
import { Link } from 'react-router-dom';
import { listProperties, type Property } from '../../api';

export function Properties() {
  const [properties, setProperties] = useState<Property[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    listProperties()
      .then(setProperties)
      .catch((err) => setError(err.message))
      .finally(() => setLoading(false));
  }, []);

  if (loading) return <div className="loading">Loading properties…</div>;
  if (error) return <div className="alert alert-error">{error}</div>;

  return (
    <div className="container">
      <div className="page-header">
        <div>
          <h1>Properties</h1>
          <p className="page-subtitle">Browse available fractional real estate investments.</p>
        </div>
      </div>
      {properties.length === 0 && <div className="empty">No properties found.</div>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Property</th>
              <th>Address</th>
              <th>Authorized Supply</th>
              <th>Issued</th>
              <th>Status</th>
              <th>Action</th>
            </tr>
          </thead>
          <tbody>
            {properties.map((p) => (
              <tr key={p.id}>
                <td>
                  <Link to={`/properties/${p.id}`}>{p.name}</Link>
                </td>
                <td>{p.address}</td>
                <td>{p.authorized_supply.toLocaleString()}</td>
                <td>{p.issued_supply.toLocaleString()}</td>
                <td>
                  <span className={`badge ${p.active ? 'badge-active' : 'badge-inactive'}`}>
                    {p.active ? 'Active' : 'Inactive'}
                  </span>
                </td>
                <td>
                  <Link to={`/properties/${p.id}`} className="btn btn-primary btn-sm">
                    View
                  </Link>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
