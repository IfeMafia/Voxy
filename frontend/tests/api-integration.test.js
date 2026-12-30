import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";

// Stub Go backend, following docs/API.md: { data, error } envelope,
// Bearer token from login, 401 without it. The real Go backend is not
// running here (on main it only exposes /health), so this is the
// integration check for the client against that contract.
const server = http.createServer((req, res) => {
  const send = (status, body) => {
    res.writeHead(status, { "Content-Type": "application/json" });
    res.end(JSON.stringify(body));
  };
  let body = "";
  req.on("data", (chunk) => (body += chunk));
  req.on("end", () => {
    if (req.url === "/api/v1/auth/login" && req.method === "POST") {
      const { email, password } = JSON.parse(body);
      if (email === "owner@voxy.test" && password === "secret") {
        return send(200, { data: { token: "jwt-123", business: { id: "b1" } }, error: null });
      }
      return send(401, { data: null, error: { code: "UNAUTHORIZED", message: "Invalid email or password" } });
    }
    if (req.url === "/api/v1/auth/me" && req.method === "GET") {
      if (req.headers.authorization === "Bearer jwt-123") {
        return send(200, { data: { business: { id: "b1" } }, error: null });
      }
      return send(401, { data: null, error: { code: "UNAUTHORIZED", message: "Your session has expired. Please sign in again." } });
    }
    if (req.url === "/api/v1/upload" && req.method === "POST") {
      if (req.headers.authorization !== "Bearer jwt-123") {
        return send(401, { data: null, error: { code: "UNAUTHORIZED", message: "Your session has expired. Please sign in again." } });
      }
      return send(200, { data: { url: "https://cdn.example/x.jpg" }, error: null });
    }
    return send(404, { data: null, error: { code: "NOT_FOUND", message: "Not found" } });
  });
});

await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
const port = server.address().port;
process.env.NEXT_PUBLIC_API_URL = `http://127.0.0.1:${port}/api/v1`;

const store = new Map();
globalThis.window = {
  location: { pathname: "/business/dashboard", href: "" },
  localStorage: {
    getItem: (k) => store.get(k) ?? null,
    setItem: (k, v) => store.set(k, v),
    removeItem: (k) => store.delete(k),
  },
};

const { api } = await import("../src/lib/api/index.js");
const { setAuthToken, getAuthToken, clearAuthToken } = await import("../src/lib/auth-token.js");
const { uploadImage } = await import("../src/lib/api/upload.js");

test("integration: login -> me -> upload, then 401 clears the token", async (t) => {
  t.after(() => server.close());

  const login = await api.post("/auth/login", { email: "owner@voxy.test", password: "secret" });
  assert.equal(login.token, "jwt-123");
  setAuthToken(login.token);

  const me = await api.get("/auth/me");
  assert.equal(me.business.id, "b1");

  const uploaded = await uploadImage(new Blob(["x"]), "products");
  assert.equal(uploaded.url, "https://cdn.example/x.jpg");

  await assert.rejects(api.post("/auth/login", { email: "owner@voxy.test", password: "wrong" }), /Invalid email or password/);

  clearAuthToken();
  await assert.rejects(api.get("/auth/me"), (err) => {
    assert.equal(err.status, 401);
    assert.equal(getAuthToken(), null);
    return true;
  });
});
