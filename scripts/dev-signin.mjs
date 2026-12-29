#!/usr/bin/env node
// Signs a local development account in, creating it the first time.
//
// Verification codes are stored only as HMAC digests, so the plaintext code a
// caller would need cannot be read back from the database. The helper asks the
// backend for a code, stamps a digest it knows on the newest live row for the
// flow it needs, then redeems that code with a password. An address that
// already has an account goes through password reset, which is also how an
// account created before passwords existed gets one.
//
//   node scripts/dev-signin.mjs
//   → {"token":"...","user":{...}}
//
// Needs the API base URL, DATABASE_URL, MULTICA_DEV_PASSWORD, and the same
// JWT_SECRET (or MULTICA_VERIFICATION_CODE_SECRET) the backend runs with.
// Everything it touches is a local development database.

import { createHmac, hkdfSync } from "node:crypto";
import { pathToFileURL } from "node:url";
import pg from "pg";

const DEFAULT_DEV_JWT_SECRET = "multica-dev-secret-change-in-production";
const VERIFICATION_CODE_HKDF_INFO = "multica:verification-code-hmac:v1";
// Only ever compared against a digest this process wrote a moment ago.
const KNOWN_CODE = "123456";

/** Mirrors auth.verificationCodeHMACKey: a dedicated secret when set, else a
 *  domain-separated key derived from the JWT secret. */
export function verificationCodeRootSecret(env = process.env) {
  return (
    env.MULTICA_VERIFICATION_CODE_SECRET?.trim() ||
    env.JWT_SECRET?.trim() ||
    DEFAULT_DEV_JWT_SECRET
  );
}

function codeDigest(email, code, rootSecret) {
  const key = Buffer.from(
    hkdfSync(
      "sha256",
      Buffer.from(rootSecret, "utf8"),
      Buffer.alloc(0),
      Buffer.from(VERIFICATION_CODE_HKDF_INFO, "utf8"),
      32,
    ),
  );
  return createHmac("sha256", key)
    .update(email.trim().toLowerCase(), "utf8")
    .update(Buffer.from([0]))
    .update(code.trim(), "utf8")
    .digest("hex");
}

async function post(apiUrl, path, body) {
  return fetch(`${apiUrl}${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

/**
 * Returns the session the backend issued: `{ token, user }`.
 *
 * `password` becomes the account's password, whether the account is created by
 * this call or already existed.
 */
export async function devSignIn({
  apiUrl,
  databaseUrl,
  email,
  password,
  name,
  env = process.env,
}) {
  const client = new pg.Client(databaseUrl);
  await client.connect();
  try {
    // Start clean so an earlier run cannot trip the per-email code cooldown or
    // either lockout. The backend normalizes addresses, so match the way it
    // stores them rather than trusting the caller's casing.
    await client.query("DELETE FROM verification_code WHERE lower(email) = lower($1)", [email]);
    await client.query("DELETE FROM verification_code_lockout WHERE lower(email) = lower($1)", [email]);
    await client.query("DELETE FROM password_login_lockout WHERE lower(email) = lower($1)", [email]);

    const existing = await client.query('SELECT 1 FROM "user" WHERE lower(email) = lower($1)', [email]);
    const flow = existing.rows.length > 0 ? "password-reset" : "signup";
    const purpose = flow === "signup" ? "signup" : "password_reset";

    const sent = await post(apiUrl, `/auth/${flow}/send-code`, { email });
    if (!sent.ok) {
      throw new Error(`${flow} send-code → ${sent.status} ${(await sent.text()).slice(0, 300)}`);
    }

    const live = await client.query(
      "SELECT id FROM verification_code WHERE lower(email) = lower($1) AND purpose = $2 AND used = FALSE AND expires_at > now() ORDER BY created_at DESC LIMIT 1",
      [email, purpose],
    );
    if (live.rows.length === 0) throw new Error(`no live ${purpose} code for ${email}`);
    await client.query("UPDATE verification_code SET code_hash = $1 WHERE id = $2", [
      codeDigest(email, KNOWN_CODE, verificationCodeRootSecret(env)),
      live.rows[0].id,
    ]);

    const session = await post(apiUrl, `/auth/${flow}`, {
      email,
      code: KNOWN_CODE,
      password,
      name,
    });
    if (!session.ok) {
      throw new Error(`${flow} → ${session.status} ${(await session.text()).slice(0, 300)}`);
    }
    return await session.json();
  } finally {
    await client.end();
  }
}

async function main() {
  const databaseUrl = process.env.DATABASE_URL;
  if (!databaseUrl) {
    throw new Error("DATABASE_URL is not set; run this through `make env-exec`.");
  }
  const password = process.env.MULTICA_DEV_PASSWORD;
  if (!password) {
    throw new Error("MULTICA_DEV_PASSWORD is not set; `make up` writes one into the env file.");
  }
  const session = await devSignIn({
    apiUrl: process.env.API_URL || `http://localhost:${process.env.PORT || "8080"}`,
    databaseUrl,
    email: process.env.MULTICA_DEV_EMAIL || "dev@localhost",
    password,
    name: process.env.MULTICA_DEV_NAME,
  });
  process.stdout.write(JSON.stringify(session));
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch((error) => {
    console.error(`[dev-signin] ${error.message}`);
    process.exit(1);
  });
}
