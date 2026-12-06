# Ledger security boundaries

The manual snapshot viewer is a static application. It has no accounts, upload
API, Plaid connection or financial database on its hosting server. Importing a
file reads it into the browser. Only the encrypted snapshot is persisted by the
viewer; the passphrase and decrypted records are not written to browser storage.
Importing data does not make it anonymous: transaction descriptions, account
display names and account-specific sender/amount exclusions remain sensitive.

## Implemented protections

- Authenticated AES-GCM snapshot encryption; exports explicitly select fields.
- Legacy snapshots are accepted and unused fields discarded from the decrypted
  view. Existing encrypted files are not rewritten or remotely revocable.
- Imports are capped at 20 MB, 50,000 transactions, 1,000 accounts, 256 categories,
  200 banks and bounded text lengths. Unsupported files fail closed.
- Unlocking and payload validation run in a worker with a 30-second timeout.
  Workers terminate after completion, cancellation or error. Backgrounding or
  locking cancels pending unlocks so late results cannot reopen the viewer.
- The viewer locks on page hiding/navigation and after five idle minutes. This
  reduces casual exposure but cannot guarantee OS app-switcher screenshots or
  immediate erasure of JavaScript/browser memory.
- Network requests, external scripts, form submission and embedding are
  restricted by CSP/security headers. Inline CSS attributes are permitted for
  React/Recharts sizing and category colors; inline scripts are prohibited.
- The service worker caches only exact, same-origin app-shell URLs. It does not
  cache imported snapshots. Updates wait for existing tabs to close.
- A release check rejects unexpected output files, source maps, symlinks, known
  Plaid token patterns and inconsistent hosting headers. It also checks the
  viewer's module graph for backend/test/native code. This is not a comprehensive
  secret scanner and does not replace inspection of source and Git history.
- Dependency versions and the lockfile are pinned. Install with `npm ci
  --ignore-scripts`; audit advisories regularly and review update diffs.

## Limits and operational responsibilities

Whoever controls the hosting, domain, source repository or dependencies can
replace the application and capture data when it is unlocked. CSP and encryption
cannot defend against an attacker who can replace both the code and policy.
Use MFA/passkeys on hosting and GitHub accounts, restrict deployment access,
protect release branches and review changes before promoting production builds.
Do not inject analytics, session replay, support widgets, ads, remote fonts or
preview toolbars into the viewer origin. Use a dedicated HTTPS origin.

A strong snapshot passphrase remains necessary: stolen ciphertext permits offline
password guessing. Site login alone does not protect copied files. Device malware,
privileged browser extensions and company device management remain outside the
viewer's protections. Removing a saved file cannot revoke copies already made.

The Mac SQLite database is separate from the snapshot and is not encrypted by
this work. Protect the device and its backups. This application has not received
an independent security audit.

## Release checks

Run `npm test`, `npm run check:viewer`, and `npm audit`. Publish only `viewer-dist`,
using the supplied Netlify or Vercel configuration. Do not upload the project
directory as a static site. The Vercel CLI source allowlist excludes the backend
and local signing files, but Git publication requires its own full privacy review.

After a deployment, verify actual HTTPS response headers, test imports using
fictional data, test wrong passphrases/tampering, and confirm that the snapshot and
passphrase never appear in network traffic. Test on the intended iPhone in Safari
and Home Screen mode, including offline use, auto-lock and update behavior. A local
preview passing does not verify a hosting provider's configuration or an iPhone.

Report suspected vulnerabilities privately to the repository maintainer. Do not
include real snapshots, passphrases, account information or tokens in public issues.
