# Ledger private snapshot viewer (prototype)

New exports use snapshot payload version 3: transactions, export time, and receiving-account/currency e-transfer exclusion rules. New accounts have no exclusions; amounts and senders are optional personal settings. Budgets, balance/net-worth summaries and account-number masks are omitted. Random aliases distinguish accounts within each export; aliases change on the next export. Bank/account display names and transaction descriptions remain sensitive and can include personal information. The cryptographic envelope remains version 1. The updated viewer accepts older payloads and discards legacy balance/budget/mask fields from its decrypted view; old encrypted files themselves are not rewritten. Older viewers and native installations need an updated build to import payload version 3. Older v1/v2 files are accepted with their saved sender mapped to account rules; no hardcoded amount exclusions are added.

This is a separate static, read-only viewer, not the Plaid-connected Ledger server. It opens a Ledger v1 encrypted snapshot in the browser. It does not need Plaid credentials or bank access. A snapshot's ciphertext may be saved in browser local storage; the passphrase and decrypted records are kept in memory only. Locking drops the viewer's references to the decrypted data, but JavaScript cannot guarantee immediate secure memory erasure. Browser storage may be cleared by the operating system or user; the Mac remains the source of truth.

The viewer's restrictive content security policy disallows `connect-src` requests, external scripts, inline scripts and form submission. The hosting configurations also prevent embedding and suppress referrers. Inline CSS attributes are permitted for chart sizing and category colors. Its service worker caches only the built app shell, never snapshots or API responses. An unlocked viewer locks when the page is hidden or after five idle minutes. Unlocks run in a worker with a timeout; locking also cancels pending work.

These are defense-in-depth measures, not a security audit: anyone who can change the served application or its dependencies could change those protections or exfiltrate data. Protect the hosting and source-control accounts, review deployments and dependencies, and verify the deployed site's security headers and offline behavior before using sensitive data. An initial secure HTTPS connection is needed on an iPhone; offline behavior must be tested on the intended iPhone and browser. The project viewer is deployed at https://ledgerviewer.netlify.app/; intended-device offline and update behavior still need testing. See [security boundaries](../SECURITY.md).

From the project root, after dependencies are installed:

```sh
npm ci --ignore-scripts
npm run check:viewer
npm run preview:viewer
```

The preview listens on `127.0.0.1:8788`, separately from the Mac Ledger app. Test with `viewer/tests/synthetic-encrypted.json` and the fictional passphrase `a synthetic test passphrase`. The resulting `viewer-dist/` contains static files only. Do not include real snapshots, databases, credentials, access tokens, build caches, signing data, or personal details in any repository or deployment.

The release check rejects unexpected files, source maps, symlinks and known Plaid token patterns in `viewer-dist`. Limits are 20 MB per import, 50,000 transactions, 1,000 accounts, 256 categories and 200 banks. Oversized or unsupported imports are rejected without replacing the saved snapshot.

## Hosting preparation

The root `netlify.toml` and `vercel.json` both run `npm run check:viewer` and publish only `viewer-dist`. Netlify uses its generated `_headers`; Vercel uses matching response headers checked during the build. The Vercel CLI source allowlist excludes the backend, local tools, credentials and native signing files. Do not enable injected analytics, session replay, preview toolbars or external scripts on this origin. The host may still process ordinary website access metadata; imported financial data must not be transmitted.

Before publishing changes, review staged files and Git history for secrets and personal data. Personal Xcode team settings are blank in the shared project; local signing files and real snapshots must remain untracked. These configurations prepare a deployment; they do not prove the hosting account is secure or verify the provider's live headers. The project viewer is available at https://ledgerviewer.netlify.app/; users may also deploy their own instance. After deploying, test with fictional data on the intended iPhone before importing personal records.
