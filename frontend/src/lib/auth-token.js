// Bearer token in localStorage for now. The backend does not set an
// httpOnly cookie yet, so this is the interim store until it does.
const TOKEN_KEY = "token";

function hasStorage() {
  return typeof window !== "undefined" && typeof window.localStorage !== "undefined";
}

export function getAuthToken() {
  if (!hasStorage()) return null;
  try {
    return window.localStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

export function setAuthToken(token) {
  if (!hasStorage() || !token) return;
  try {
    window.localStorage.setItem(TOKEN_KEY, token);
  } catch {
    // Session just won't persist if storage is blocked.
  }
}

export function clearAuthToken() {
  if (!hasStorage()) return;
  try {
    window.localStorage.removeItem(TOKEN_KEY);
  } catch {
    // Nothing left to clear.
  }
}

export function authHeader() {
  const token = getAuthToken();
  return token ? { Authorization: `Bearer ${token}` } : {};
}
