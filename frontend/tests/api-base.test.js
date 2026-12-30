import test from "node:test";
import assert from "node:assert/strict";

// Bare origin (no /api/v1 suffix) gets /api/v1 appended.
process.env.NEXT_PUBLIC_API_URL = "http://localhost:8080";

const { buildApiUrl } = await import("../src/lib/api/index.js");

test("base URL: bare origin gets /api/v1 appended", () => {
  assert.equal(buildApiUrl("/auth/me"), "http://localhost:8080/api/v1/auth/me");
});
