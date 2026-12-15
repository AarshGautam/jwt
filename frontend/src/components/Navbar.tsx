import { useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { useAuth } from '../auth';

export function Navbar() {
  const { user, logout, isInvestor, isAdmin } = useAuth();
  const location = useLocation();
  const [menuOpen, setMenuOpen] = useState(false);

  const navItems = [
    { path: '/', label: 'Properties' },
    ...(isInvestor ? [
      { path: '/investor/balances', label: 'My Balances' },
      { path: '/investor/transfer', label: 'Transfer Shares' },
      { path: '/investor/distributions', label: 'Distributions' },
      { path: '/investor/profile', label: 'Profile' },
    ] : []),
    ...(isAdmin ? [
      { path: '/admin/properties', label: 'Register Property' },
      { path: '/admin/issuance', label: 'Share Issuance' },
      { path: '/admin/rental-periods', label: 'Rental Periods' },
      { path: '/admin/expenses', label: 'Expenses' },
      { path: '/admin/distributions', label: 'Distributions' },
    ] : []),
  ];

  if (!user) {
    return (
      <nav className="navbar">
        <div className="navbar-brand">FairRate</div>
        <div className="navbar-actions">
          <Link to="/login" className="btn btn-outline">Login</Link>
          <Link to="/register" className="btn btn-primary">Register</Link>
        </div>
      </nav>
    );
  }

  return (
    <nav className="navbar">
      <div className="navbar-brand">FairRate</div>
      <div className={`navbar-menu ${menuOpen ? 'open' : ''}`}>
        {navItems.map((item) => (
          <Link
            key={item.path}
            to={item.path}
            className={`nav-link ${location.pathname === item.path ? 'active' : ''}`}
            onClick={() => setMenuOpen(false)}
          >
            {item.label}
          </Link>
        ))}
        <div className="navbar-user">
          <span>{user.name} ({user.role})</span>
          <button className="btn btn-outline" onClick={logout}>Logout</button>
        </div>
      </div>
      <button className="navbar-toggle" onClick={() => setMenuOpen(!menuOpen)}>☰</button>
    </nav>
  );
}
