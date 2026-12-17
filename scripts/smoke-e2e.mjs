// Automated end-to-end smoke test against a running DraftKuy server (mock publisher mode).
// Usage: BASE_URL=http://127.0.0.1:18080 node scripts/smoke-e2e.mjs

import assert from "node:assert/strict";

const base = (process.env.BASE_URL || "http://127.0.0.1:8080").replace(/\/+$/, "");

// Valid 1x1 transparent PNG
const TINY_PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=",
  "base64"
);

let sessionCookie = "";

function extractCookie(res) {
  const list = typeof res.headers.getSetCookie === "function" ? res.headers.getSetCookie() : [];
  for (const raw of list) {
    if (raw.startsWith("draftkuy_session=")) {
      sessionCookie = raw.split(";")[0];
    }
  }
}

async function reqJSON(method, path, body) {
  const headers = {};
  if (sessionCookie) headers.Cookie = sessionCookie;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const res = await fetch(base + path, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined
  });
  extractCookie(res);
  const text = await res.text();
  let json = {};
  try {
    json = text ? JSON.parse(text) : {};
  } catch {
    json = { raw: text };
  }
  return { res, json, text };
}

async function main() {
  // 1. Health check + security headers
  const hRes = await fetch(base + "/healthz");
  assert.equal(hRes.status, 200, "GET /healthz should return 200");
  assert.ok(hRes.headers.get("content-security-policy"), "CSP header required");
  assert.equal(hRes.headers.get("x-frame-options"), "DENY", "X-Frame-Options should be DENY");

  // 2. Setup status & initial setup
  const st = await reqJSON("GET", "/api/v1/setup/status");
  assert.equal(st.res.status, 200);
  assert.equal(st.json.needs_setup, true, "Fresh instance should require initial setup");

  const setup = await reqJSON("POST", "/api/v1/setup", {
    workspace_name: "SmokeWorkspace",
    timezone: "Asia/Jakarta",
    locale: "id",
    name: "Smoke Owner",
    email: "smoke@draftkuy.local",
    password: "SmokeStrongPassword123!"
  });
  assert.equal(setup.res.status, 201, `Setup failed: ${setup.text}`);
  assert.ok(sessionCookie.startsWith("draftkuy_session="), "Expected session cookie after setup");

  // 3. Create mock accounts
  const xAcc = await reqJSON("POST", "/api/v1/accounts/mock", {
    platform: "x",
    username: "@smoke_x",
    display_name: "Smoke X"
  });
  assert.equal(xAcc.res.status, 201, `Create mock X failed: ${xAcc.text}`);
  const igAcc = await reqJSON("POST", "/api/v1/accounts/mock", {
    platform: "instagram",
    username: "@smoke.ig",
    display_name: "Smoke IG"
  });
  assert.equal(igAcc.res.status, 201, `Create mock IG failed: ${igAcc.text}`);

  // 4. Upload PNG via multipart FormData
  const fd = new FormData();
  fd.append("purpose", "library");
  fd.append("file", new Blob([TINY_PNG], { type: "image/png" }), "smoke.png");
  const upRes = await fetch(base + "/api/v1/media/upload", {
    method: "POST",
    headers: { Cookie: sessionCookie },
    body: fd
  });
  const asset = await upRes.json();
  assert.equal(upRes.status, 201, `Upload failed: ${JSON.stringify(asset)}`);
  assert.ok(asset.id, "Expected media asset id");

  // 5. Create post & publish now
  const created = await reqJSON("POST", "/api/v1/posts", {
    title: "Smoke Post",
    base_caption: "End-to-end Docker smoke verification!",
    media_ids: [asset.id],
    targets: [
      { social_account_id: xAcc.json.id },
      { social_account_id: igAcc.json.id }
    ]
  });
  assert.equal(created.res.status, 201, `Create post failed: ${created.text}`);

  const pub = await reqJSON("POST", `/api/v1/posts/${created.json.id}/publish-now`, {
    expected_updated_at: created.json.updated_at
  });
  assert.equal(pub.res.status, 200, `Publish-now failed: ${pub.text}`);

  // 6. Poll until scheduler finishes publishing to mock X & IG
  let finalPost = null;
  const deadline = Date.now() + 20_000;
  while (Date.now() < deadline) {
    const got = await reqJSON("GET", `/api/v1/posts/${created.json.id}`);
    assert.equal(got.res.status, 200);
    if (got.json.status === "posted") {
      finalPost = got.json;
      break;
    }
    await new Promise((r) => setTimeout(r, 400));
  }
  assert.ok(finalPost && finalPost.status === "posted", "Post should reach status=posted via background worker");
  assert.equal(finalPost.targets.length, 2);
  assert.ok(finalPost.targets.every((t) => t.status === "posted" && t.remote_post_url));

  // 7. Workspace portable JSON export (no secrets leaked)
  const exp = await reqJSON("GET", "/api/v1/workspace/export");
  assert.equal(exp.res.status, 200);
  assert.equal(exp.json.schema_version, 1);
  assert.ok(!exp.text.includes("password_hash") && !exp.text.includes("argon2id"), "Export must not leak password hashes");
  assert.ok(exp.json.posts.some((p) => p.id === created.json.id), "Export must contain created post");

  // 8. Unknown /api route must return JSON 404
  const nf = await reqJSON("GET", "/api/v1/nonexistent");
  assert.equal(nf.res.status, 404);
  assert.equal(nf.json?.error?.code, "NOT_FOUND");

  console.log(`SMOKE E2E PASSED against ${base} (post=${created.json.id}, targets=posted)`);
}

main().catch((err) => {
  console.error("SMOKE E2E FAILED:", err);
  process.exit(1);
});
