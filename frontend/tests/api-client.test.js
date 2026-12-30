import test from "node:test";
import assert from "node:assert/strict";

process.env.NEXT_PUBLIC_API_URL = "http://localhost:8080/api/v1/";

const { api, apiFetch, ApiError, buildApiUrl } = await import("../src/lib/api/index.js");
const { setAuthToken, getAuthToken } = await import("../src/lib/auth-token.js");

const store = new Map();
globalThis.window = {
  location: { pathname: "/business/dashboard", href: "" },
  localStorage: {
    getItem: (k) => store.get(k) ?? null,
    setItem: (k, v) => store.set(k, v),
    removeItem: (k) => store.delete(k),
  },
};

function jsonResponse(status, body) {
  return {
    status,
    ok: status >= 200 && status < 300,
    statusText: status === 200 ? "OK" : "Error",
    headers: { get: () => "application/json" },
    json: async () => body,
  };
}

test("base URL: trailing slash stripped, path joined once", () => {
  assert.equal(buildApiUrl("/auth/me"), "http://localhost:8080/api/v1/auth/me");
  assert.equal(buildApiUrl("auth/me"), "http://localhost:8080/api/v1/auth/me");
});

test("success: Go envelope returns data", async () => {
  globalThis.fetch = async () => jsonResponse(200, { data: { id: "1" }, error: null });
  assert.deepEqual(await api.get("/businesses/1"), { id: "1" });
});

test("POST: object body is sent as JSON", async () => {
  let sent;
  globalThis.fetch = async (_url, opts) => {
    sent = opts;
    return jsonResponse(200, { data: { token: "t", business: { id: "b" } }, error: null });
  };
  await api.post("/auth/login", { email: "a@b.co", password: "secret" });
  assert.equal(sent.headers["Content-Type"], "application/json");
  assert.equal(sent.body, JSON.stringify({ email: "a@b.co", password: "secret" }));
});

test("error: server message surfaces, not a bare status", async () => {
  globalThis.fetch = async () =>
    jsonResponse(422, { data: null, error: { code: "VALIDATION_ERROR", message: "Email is required" } });
  await assert.rejects(api.get("/x"), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 422);
    assert.equal(err.code, "VALIDATION_ERROR");
    assert.equal(err.message, "Email is required");
    return true;
  });
});

test("error: legacy success:false shape is rejected", async () => {
  globalThis.fetch = async () => jsonResponse(200, { success: false, error: "Login failed" });
  await assert.rejects(api.get("/x"), /Login failed/);
});

test("401: token is cleared and ApiError is thrown", async () => {
  setAuthToken("old-token");
  assert.equal(getAuthToken(), "old-token");
  globalThis.fetch = async () =>
    jsonResponse(401, { data: null, error: { code: "UNAUTHORIZED", message: "Your session has expired. Please sign in again." } });
  await assert.rejects(api.get("/auth/me"), (err) => err.status === 401 && err.code === "UNAUTHORIZED");
  assert.equal(getAuthToken(), null);
});

test("network failure: clear message, never raw Failed to fetch", async () => {
  globalThis.fetch = async () => {
    throw new Error("Failed to fetch");
  };
  await assert.rejects(api.get("/x"), (err) => {
    assert.equal(err.code, "NETWORK_ERROR");
    assert.match(err.message, /check your internet connection/);
    return true;
  });
});

test("upload: FormData is sent without a JSON content type", async () => {
  let sent;
  globalThis.fetch = async (_url, opts) => {
    sent = opts;
    return jsonResponse(200, { data: { url: "https://cdn.example/x.jpg" }, error: null });
  };
  const { uploadImage } = await import("../src/lib/api/upload.js");
  const data = await uploadImage(new Blob(["x"]), "products");
  assert.equal(data.url, "https://cdn.example/x.jpg");
  assert.equal(sent.headers["Content-Type"], undefined);
  assert.ok(sent.body instanceof FormData);
});
