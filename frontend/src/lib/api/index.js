import { clearAuthToken, authHeader } from "../auth-token.js";

function normalizeBase(raw) {
  const value = String(raw || "").trim().replace(/\/+$/, "");
  if (!value) return null;
  return value.endsWith("/api/v1") ? value : `${value}/api/v1`;
}

// Single source of truth for the Go backend URL. Set NEXT_PUBLIC_API_URL
// in frontend/.env.local (dev: http://localhost:8080/api/v1).
const API_BASE = normalizeBase(process.env.NEXT_PUBLIC_API_URL) || "/api/v1";

export function buildApiUrl(path) {
  return `${API_BASE}/${String(path || "").replace(/^\/+/, "")}`;
}

export class ApiError extends Error {
  constructor(status, code, message) {
    super(message || `Request failed (${status})`);
    this.name = "ApiError";
    this.status = status;
    this.code = code || null;
  }
}

function redirectToLogin() {
  if (typeof window === "undefined") return;
  const path = window.location.pathname || "";
  if (path.startsWith("/business") || path.startsWith("/lighthouse")) {
    window.location.href = "/login";
  }
}

function errorMessage(json, res) {
  if (typeof json?.error === "string") return json.error;
  return json?.error?.message || `Server returned ${res.status}: ${res.statusText}`;
}

export async function apiFetch(path, opts = {}) {
  const { skipAuthRedirect = false, headers: extraHeaders, body, ...fetchOpts } = opts;
  const isFormData = typeof FormData !== "undefined" && body instanceof FormData;

  let res;
  try {
    res = await fetch(buildApiUrl(path), {
      ...fetchOpts,
      headers: {
        ...(isFormData ? {} : { "Content-Type": "application/json" }),
        ...authHeader(),
        ...(extraHeaders || {}),
      },
      body: isFormData || body == null ? body : JSON.stringify(body),
      credentials: "include",
    });
  } catch {
    throw new ApiError(0, "NETWORK_ERROR", "Network error. Please check your internet connection and try again.");
  }

  let json = null;
  if (res.headers.get("content-type")?.includes("application/json")) {
    try {
      json = await res.json();
    } catch {
      throw new ApiError(res.status, "INVALID_RESPONSE", "Invalid JSON response from server");
    }
  }

  if (!res.ok || json?.error || json?.success === false) {
    if (res.status === 401) {
      clearAuthToken();
      if (!skipAuthRedirect) redirectToLogin();
    }
    throw new ApiError(res.status, json?.error?.code || null, errorMessage(json, res));
  }

  if (!json) {
    throw new ApiError(res.status, "INVALID_RESPONSE", `Server returned ${res.status}: ${res.statusText}`);
  }

  return json.data;
}

export const api = {
  get: (path, opts) => apiFetch(path, { method: "GET", ...opts }),
  post: (path, body, opts) => apiFetch(path, { method: "POST", body, ...opts }),
  patch: (path, body, opts) => apiFetch(path, { method: "PATCH", body, ...opts }),
  del: (path, opts) => apiFetch(path, { method: "DELETE", ...opts }),
};
