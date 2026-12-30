/**
 * Voxy — the single API client (IFE-59).
 *
 * All API calls go through this file. The base URL comes from
 * `NEXT_PUBLIC_API_URL` (see frontend/.env.example and docs/API.md).
 * There is no hardcoded host in this file: the dev value lives in
 * `frontend/.env.local` / Vercel env, and when the variable is unset
 * the client falls back to the relative `/api/v1`.
 *
 * Normalisation: a value ending in `/api/v1` is used as-is, a bare origin
 * gets `/api/v1` appended, and trailing slashes are stripped. There is
 * no second client any more — the old `lib/axios.js` (baseURL "/api",
 * unused) was deleted by this ticket.
 *
 * Auth: the token is read from the central helper in `./auth-token`.
 * Bearer auth is kept for now ONLY because the Go backend returns the
 * token in JSON and does not set an httpOnly cookie yet — on main, and
 * on Tobi's open PR #70 (Sprint 1 auth), the backend returns
 * `{ token, user, business }` and reads `Authorization: Bearer`.
 * Abraham's call is that the token belongs in an httpOnly cookie, and
 * he is right (page JS cannot read it, so XSS cannot steal it). A
 * frontend cannot set an httpOnly cookie itself — only the server can,
 * on login/signup — so that switch is a backend follow-up (see
 * auth-token.js), not something this ticket can finish alone. When it
 * lands, this client needs no change: it already sends
 * `credentials: "include"`, and `authHeader()` simply sends nothing
 * once no token is stored.
 *
 * Errors: every failure throws an `ApiError` carrying the HTTP status and
 * the API's error code/message, instead of a bare "Something went wrong".
 * A 401 clears the stored token; on protected pages
 * (/business/*, /lighthouse/*) it also sends the user to /login.
 * Background session checks should pass `{ skipAuthRedirect: true }`
 * so a signed-out visitor on a public page is not bounced to /login.
 */

import { clearAuthToken, authHeader } from "../auth-token";

// The API base comes from exactly one variable, NEXT_PUBLIC_API_URL
// (see frontend/.env.example and docs/API.md). It is intentionally NOT
// hardcoded here: NEXT_PUBLIC_ values are exposed to the browser, which
// is fine for a base URL but never for secrets, and the dev value
// (http://localhost:8080/api/v1) lives in frontend/.env.local / Vercel
// env, not in source. When the variable is unset we fall back to the
// relative /api/v1 (same-origin / reverse-proxy setups).
const FALLBACK_RELATIVE_BASE = "/api/v1";

function normaliseBase(raw) {
  const value = String(raw || "").trim().replace(/\/+$/, "");
  if (!value) return null;
  if (value.endsWith("/api/v1")) return value;
  return `${value}/api/v1`;
}

/**
 * The resolved API base URL, e.g. `http://localhost:8080/api/v1` in dev
 * when NEXT_PUBLIC_API_URL is set to it (see frontend/.env.example).
 * Exported so multipart callers (upload) can build URLs off the same base.
 */
export function getApiBase() {
  const fromEnv = normaliseBase(process.env.NEXT_PUBLIC_API_URL);
  if (fromEnv) return fromEnv;
  if (typeof window !== "undefined" && !getApiBase._warned) {
    getApiBase._warned = true;
    console.warn(
      "NEXT_PUBLIC_API_URL is not set — API calls use the relative /api/v1. " +
        "Copy frontend/.env.example to frontend/.env.local and set it to the Go backend (e.g. http://localhost:8080/api/v1 in dev)."
    );
  }
  return FALLBACK_RELATIVE_BASE;
}

/** Join the API base with a path such as `/auth/me`. */
export function buildApiUrl(path) {
  const clean = String(path || "").replace(/^\/+/, "");
  return `${getApiBase()}/${clean}`;
}

export class ApiError extends Error {
  constructor(status, code, message) {
    super(message || `Request failed (${status})`);
    this.name = "ApiError";
    this.status = status;
    this.code = code || null;
  }
}

function isProtectedPage() {
  if (typeof window === "undefined") return false;
  const path = window.location.pathname || "";
  return path.startsWith("/business") || path.startsWith("/lighthouse");
}

function handleUnauthorised(skipAuthRedirect) {
  clearAuthToken();
  if (!skipAuthRedirect && isProtectedPage()) {
    window.location.href = "/login";
  }
}

/**
 * Core fetch wrapper. All domain helpers call this.
 * @param {string} path   — path after /api/v1, e.g. '/auth/me'
 * @param {object} opts   — standard fetch options, plus `skipAuthRedirect`
 * @returns {Promise<any>} — parsed JSON `data` field, throws ApiError on error
 */
export async function apiFetch(path, opts = {}) {
  const { skipAuthRedirect = false, headers: extraHeaders, ...fetchOpts } = opts;

  let res;
  try {
    res = await fetch(buildApiUrl(path), {
      ...fetchOpts,
      headers: {
        "Content-Type": "application/json",
        ...authHeader(),
        ...(extraHeaders || {}),
      },
      credentials: "include", // send httpOnly auth cookie once the backend sets one
    });
  } catch {
    throw new ApiError(0, "NETWORK_ERROR", "Network error. Please check your internet connection and try again.");
  }

  const contentType = res.headers.get("content-type");
  let json = null;
  if (contentType && contentType.includes("application/json")) {
    try {
      json = await res.json();
    } catch {
      throw new ApiError(res.status, "INVALID_RESPONSE", "Invalid JSON response from server");
    }
  }

  if (res.status === 401) {
    handleUnauthorised(skipAuthRedirect);
    const msg = json?.error?.message || json?.error || "Your session has expired. Please sign in again.";
    throw new ApiError(401, json?.error?.code || "UNAUTHORIZED", msg);
  }

  if (!res.ok) {
    const msg =
      json?.error?.message ||
      json?.error ||
      `Server returned ${res.status}: ${res.statusText}`;
    throw new ApiError(res.status, json?.error?.code || null, msg);
  }

  if (!json) {
    throw new ApiError(res.status, "INVALID_RESPONSE", `Server returned ${res.status}: ${res.statusText}`);
  }

  if (json.success === false || json.error) {
    // The Go contract (docs/API.md) signals failure with an `error`
    // object: { data: null, error: { code, message, details } }. The
    // legacy Next.js backend used a `success: false` flag instead;
    // accept both so the client works against either shape.
    const msg = json.error?.message || json.error || "Something went wrong";
    throw new ApiError(res.status, json.error?.code || null, msg);
  }

  return json.data;
}

export const api = {
  get: (path, opts) => apiFetch(path, { method: "GET", ...opts }),
  post: (path, body, opts) =>
    apiFetch(path, { method: "POST", body: JSON.stringify(body), ...opts }),
  patch: (path, body, opts) =>
    apiFetch(path, { method: "PATCH", body: JSON.stringify(body), ...opts }),
  del: (path, opts) => apiFetch(path, { method: "DELETE", ...opts }),
};
