import test from "node:test";
import assert from "node:assert/strict";

const store = new Map();
globalThis.window = {
  localStorage: {
    getItem: (k) => store.get(k) ?? null,
    setItem: (k, v) => store.set(k, v),
    removeItem: (k) => store.delete(k),
  },
};

const { getAuthToken, setAuthToken, clearAuthToken, authHeader } = await import("../src/lib/auth-token.js");

test("token: set, read, header, clear", () => {
  assert.equal(getAuthToken(), null);
  assert.deepEqual(authHeader(), {});
  setAuthToken("abc");
  assert.equal(getAuthToken(), "abc");
  assert.deepEqual(authHeader(), { Authorization: "Bearer abc" });
  clearAuthToken();
  assert.equal(getAuthToken(), null);
  assert.deepEqual(authHeader(), {});
});
