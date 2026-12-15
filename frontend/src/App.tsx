import { useState, useEffect } from 'react';
import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom';
import { AuthProvider, useAuth } from './auth';
import { Navbar } from './components/Navbar';
import { Login } from './pages/Login';
import { Register } from './pages/Register';
import { Properties } from './pages/Investor/Properties';
import { PropertyDetail } from './pages/Investor/PropertyDetail';
import { Balances } from './pages/Investor/Balances';
import { Transfer } from './pages/Investor/Transfer';
import { Distributions as InvestorDistributions } from './pages/Investor/Distributions';
import { Profile as InvestorProfile } from './pages/Investor/Profile';
import { PropertyRegister } from './pages/Admin/PropertyRegister';
import { Issuance } from './pages/Admin/Issuance';
import { RentalPeriods } from './pages/Admin/RentalPeriods';
import { Expenses } from './pages/Admin/Expenses';
import { Distributions as AdminDistributions } from './pages/Admin/Distributions';
import { health } from './api';

function RequireAuth({ children, roles }: { children: JSX.Element; roles: ('investor' | 'administrator')[] }) {
  const { user, isAuthenticated } = useAuth();
  if (!isAuthenticated || !user) return <Navigate to="/login" replace />;
  if (!roles.includes(user.role as any)) return <Navigate to="/" replace />;
  return <>{children}</>;
}

function App() {
  const [apiReady, setApiReady] = useState(false);

  useEffect(() => {
    health()
      .then(() => setApiReady(true))
      .catch(() => setApiReady(true)); // allow UI to show even if API is down
  }, []);

  if (!apiReady) {
    return <div className="loading">Connecting to FairRate API…</div>;
  }

  return (
    <BrowserRouter>
      <Navbar />
      <div className="app-container">
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route path="/register" element={<Register />} />
          <Route path="/" element={<Properties />} />
          <Route path="/properties/:id" element={<PropertyDetail />} />
          <Route
            path="/investor/*"
            element={
              <RequireAuth roles={['investor']}>
                <Routes>
                  <Route path="balances" element={<Balances />} />
                  <Route path="transfer" element={<Transfer />} />
                  <Route path="distributions" element={<InvestorDistributions />} />
                  <Route path="profile" element={<InvestorProfile />} />
                </Routes>
              </RequireAuth>
            }
          />
          <Route
            path="/admin/*"
            element={
              <RequireAuth roles={['administrator']}>
                <Routes>
                  <Route path="properties" element={<PropertyRegister />} />
                  <Route path="issuance" element={<Issuance />} />
                  <Route path="rental-periods" element={<RentalPeriods />} />
                  <Route path="expenses" element={<Expenses />} />
                  <Route path="distributions" element={<AdminDistributions />} />
                </Routes>
              </RequireAuth>
            }
          />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </div>
    </BrowserRouter>
  );
}

export default App;
