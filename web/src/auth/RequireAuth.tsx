import { Navigate, useLocation } from "react-router-dom";
import { isAuthenticated } from "./token";

/** Redirect to /login when no token is stored. */
export function RequireAuth({ children }: { children: React.ReactNode }) {
  const location = useLocation();

  if (!isAuthenticated()) {
    return <Navigate to="/login" state={{ from: location }} replace />;
  }

  return <>{children}</>;
}
