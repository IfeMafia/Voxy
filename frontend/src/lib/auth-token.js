/**
 * Voxy — central auth-token handling (IFE-59).
 *
 * Every part of the frontend that needs the auth token goes through here.
 * Previously the token was read/written with raw `localStorage` calls
 * scattered across useAuth, the API client, the upload helper, the
 * notifications popover and the settings page.
 *
 * KEEPING Bearer-in-localStorage for now, deliberately — and only as
 * the interim. Abraham's call is that the token belongs in an httpOnly
 * cookie instead: page JavaScript cannot read an httpOnly cookie, so
 * XSS cannot steal it the way it can steal a localStorage token. He is
 * right in principle.
 *
 * Why this ticket cannot finish that switch: a frontend cannot set an
 * httpOnly cookie itself — only the server can, on login/signup. And
 * the Go backend does NOT set one: on main, and on Tobi's open PR #70
 * (Sprint 1 auth, branch tobi/voxy-sprint-1-business-setup), login and
 * signup return `{ token, user, business }` in JSON and protected
 * endpoints read `Authorization: Bearer` — verified by grep, no
 * Set-Cookie / HttpOnly anywhere in backend/ on either branch.
 *
 * So the follow-up, owned by Tobi's auth work, is: on login/signup the
 * Go backend must `Set-Cookie: token=<jwt>; HttpOnly; Secure (in
 * production); SameSite=None (frontend and backend are different
 * origins, so Lax would not send the cookie cross-site); Path=/`, and
 * CORS must allow credentials from the frontend origin. The frontend
 * side of that switch is exactly one place — this file: `setAuthToken`
 * becomes a no-op (the browser stores the cookie), `getAuthToken`
 * returns null, and `authHeader()` sends nothing, while the client in
 * `./api/index.js` already sends `credentials: "include"`, so the
 * cookie is attached automatically. Until then, Bearer-in-localStorage
 * stays because the backend still returns a token in JSON — faking a
 * cookie flow in the frontend alone would not make the token httpOnly.
 */

const TOKEN_KEY = "token";

function storageAvailable() {
  return typeof window !== "undefined" && typeof window.localStorage !== "undefined";
}

/** Read the stored auth token, or null when signed out / on the server. */
export function getAuthToken() {
  if (!storageAvailable()) return null;
  try {
    return window.localStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

/** Persist the auth token returned by login / signup / Google OAuth. */
export function setAuthToken(token) {
  if (!storageAvailable() || !token) return;
  try {
    window.localStorage.setItem(TOKEN_KEY, token);
  } catch {
    // Storage full / blocked: the session just won't persist.
  }
}

/** Drop the stored auth token (logout, or after a 401). */
export function clearAuthToken() {
  if (!storageAvailable()) return;
  try {
    window.localStorage.removeItem(TOKEN_KEY);
  } catch {
    // Ignore — nothing left to clear.
  }
}

/** Authorization header for the stored token, or an empty object. */
export function authHeader() {
  const token = getAuthToken();
  return token ? { Authorization: `Bearer ${token}` } : {};
}
