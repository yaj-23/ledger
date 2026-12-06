# Ledger

Self-hosted personal finance for macOS, with a private, read-only snapshot viewer for your phone. Your Mac connects to Plaid; the phone viewer does not connect to your banks.

Ledger is an early prototype, not an independently audited financial product. Protect your device and backups, read the [security boundaries](SECURITY.md), and verify important totals against your bank.

## Features

- **Overview:** money out and possible incoming e-transfers together; bank, period and currency filters; color-coded category charts, merchant totals and transaction drill-downs.
- **E-Transfers:** incoming transfers grouped by receiving bank/account, with search and exclusions for your own sender and amounts of exactly 1,200 or 3,000.
- **Transactions:** searchable records, category breakdowns, pagination, editable categories/exclusions, CSV export and a complete printable list.
- **Settings:** Sandbox/Production credentials, bank connections, sync status/recovery, categorization rules and encrypted snapshot export.
- Automatic local transaction synchronization while running, a light/dark Mac interface, and a responsive phone viewer.

Dashboard, Planning, a separate Banks page and transfer-reconciliation navigation are intentionally absent from the current interface. Earlier backend capabilities remain in the source; this is not a promise of a complete budgeting/net-worth product.

## Preview with fictional data

All screenshots below use the included **fictional documentation snapshot**, not a connected bank or the maintainer's finances. They show the static viewer at desktop/narrow widths, not the live Mac server or a native iPhone screenshot.

![Overview: category colors and money-in/money-out totals](docs/images/viewer-overview.jpg)

![Category drill-down: merchants and transactions](docs/images/viewer-category.jpg)

![E-transfers grouped by receiving account](docs/images/viewer-etransfers.jpg)

![Narrow-screen snapshot viewer](docs/images/viewer-mobile.jpg)

Try it without Plaid or a database:

```sh
git clone https://github.com/yaj-23/ledger.git
cd ledger
npm ci --ignore-scripts
npm run check:viewer
npm run preview:viewer
```

Open <http://127.0.0.1:8788>, choose `viewer/tests/demo-encrypted.json`, and enter the **public demo passphrase**:

```text
ledger demo only - not a real secret
```

For **All time / All banks / CAD**, the demo shows CAD 1,210.30 spending and CAD 185 incoming e-transfers. Dates are in December 2026; records later than your device's current date are excluded. Never use this passphrase for real exports. [Screenshot provenance and fixture regeneration](docs/images/README.md).

## Architecture and responsibilities

```text
Bank ↔ Plaid Transactions ↔ Ledger on your Mac (127.0.0.1:8787)
                              ├─ SQLite: financial records
                              ├─ macOS Keychain: credentials/access tokens
                              └─ encrypted snapshot → manual phone import

Static HTTPS viewer → browser decryption → read-only views
                     (no financial upload API or Plaid credentials)
```

Each user installs their own Mac instance and supplies their own Plaid developer credentials. There is no shared developer bank connection or central financial database. Bank authentication happens in Plaid Link, not a Ledger password form. Plaid is an external financial-data provider: “local-first” does not mean data never passes through Plaid.

The Mac is the source of truth. A snapshot is a point-in-time copy, not live synchronization, and phone changes do not write back. **Automatic phone snapshot sync, QR download, Tailscale pairing and Google login are not implemented.** Current operation is manual export/import only.

## Requirements

For the full Mac app:

- macOS with access to the login Keychain.
- Go **1.26.1+** (see `go.mod`).
- Node.js **22.14+** and npm; versions are pinned in `package-lock.json`.
- Apple's command-line developer tools/a C compiler for the Keychain bridge: `xcode-select --install` if missing. Full Xcode is only needed for the optional native prototype.
- A Plaid developer account entitled to **Transactions** for the desired institutions and environment.

The standalone viewer needs Node/npm to build, then a modern browser with Web Crypto and HTTPS (localhost works for development). The full backend currently depends on macOS Keychain and is not a supported Linux/Windows server.

## Install and run on your Mac

From a fresh clone:

```sh
npm ci --ignore-scripts
npm run build
go build -o ledger ./cmd/ledger
./ledger
```

Open <http://127.0.0.1:8787>. Leave the process running for sync; stop it with Control-C. It binds only to localhost. Your phone cannot reach this address on the Mac; do not open router ports or publish the backend.

Build the frontend **before** Go: it generates the embedded UI. After changes, repeat `npm run build`, stop the old process, rebuild the same `ledger` executable and run it again. Do not delete the database or reconnect banks to update the interface.

### Start with Sandbox

1. Open **Settings**, select **Sandbox**, and save your Plaid client ID and Sandbox secret in the local form. Never paste them into chat, issues, terminal commands or source files.
2. If macOS asks, authorize only the Ledger executable you recognize. **Always Allow** remembers access to that Keychain item for the executable; another item or rebuilt executable may prompt again. Do not grant access to all applications.
3. Choose **Connect Sandbox bank**. Use Plaid's [Sandbox test credentials](https://plaid.com/docs/sandbox/test-credentials/), not a real bank password. Creating an optional Plaid Passport is unnecessary.
4. Finish Link and verify accounts, transactions and successful sync status. These are simulated records even when the institution has a real bank's name.

Credentials and persistent tokens are stored under the Keychain service `Ledger Local`, not `.env` or SQLite. Successfully read secrets are cached in process memory until exit. Ledger does not store bank passwords.

### Connect a real bank deliberately

1. Check Transactions access and costs in your Plaid Dashboard. In Ledger Settings select **Production** and save Production credentials locally.
2. Choose **Connect real bank**, review the warning and authenticate in Plaid Link yourself.
3. Wait for initial synchronization; history can arrive incrementally. Check sync status instead of repeatedly creating connections.

PC Financial, TD Canada Trust, CIBC and Tangerine were the original target institutions, **not guaranteed integrations**. Availability, authentication, supported accounts, refresh timing and historical depth depend on Plaid, the institution and your entitlement. Ledger requests up to **730 days** of Transactions history where available; missing records cannot be manufactured.

When a Production connection exists, financial views select Production data only. Sandbox connections remain in Settings. Saving Production credentials does not convert a Sandbox connection into a real one.

Setup creates a recovery record and reserves Keychain storage before exchanging a Link token. If setup fails after an Item may have been created, use **Settings → Connection recovery** and inspect your Plaid Dashboard before reconnecting. Some failures cannot be recovered locally. Trial limits matter: removing an Item does not restore its slot. Review [Plaid billing/Trial documentation](https://plaid.com/docs/account/billing/) before adding connections.

Ledger requests Transactions, not money movement, and does not intentionally enable additional paid products. **$0/month is a target, not a guarantee**: Plaid eligibility, Trial limits, hosting plans and pricing can change. Review charges before upgrading or enabling other products.

### Sync and interpretation of totals

The Mac polls connected Items at startup and every **15 minutes** while running, saving sync cursors and changes locally. Plaid/banks refresh independently; this does not guarantee new records every 15 minutes. No public webhook server is needed. The Mac must be awake and online to fetch updates.

- Spending uses posted records classified as spending. Pending entries, refunds, transfers and loan/card payments are not simply added as expenses. Review classification and categorization rules on the Mac.
- Incoming e-transfers are a description-based heuristic, **not all deposits or all income**. Payroll and ordinary large transfers are not the intended money-in metric.
- Incoming e-transfer totals exclude pending records, amounts of exactly **1,200 or 3,000**, and a sender following the bank's `From:` label matching **Own e-transfer sender**. Matching ignores case/repeated whitespace but requires the full sender. Different wording may not match.
- Money in is displayed beside money out. It is **not automatically subtracted from spending** or matched to shared expenses/reimbursements, and is not necessarily earned income.
- Set your own sender on the Mac before exporting. It travels inside the encrypted snapshot, so the viewer need not ask again. A viewer-only sender edit lasts for the session; update the Mac and re-export for persistence.
- Compare Mac/phone using the same export time, period, bank, currency and sender. Currencies remain separate; there is no exchange-rate conversion.

## Manual snapshots on your phone

1. On the Mac, wait for successful sync and check the sender exclusion.
2. Export a phone snapshot in **Settings**, using a strong, unique passphrase of at least 12 characters. Confirm it. Encryption happens locally in the browser.
3. Transfer the encrypted JSON using a method you trust so it is available in your phone's Files picker. iCloud is not required, but **manual file transfer is currently required**; automatic download is not implemented.
4. Open your own HTTPS-hosted static viewer in Safari, choose the file and enter the passphrase locally. Optionally **Add to Home Screen**.
5. Export/import a fresh file for updated data; an old snapshot never updates itself.

Only ciphertext may persist in browser local storage; passphrases/decrypted records stay in memory. The viewer locks on backgrounding/navigation and after five idle minutes. Browser storage can be cleared, so keep the Mac authoritative. Use **Forget saved snapshot** to remove saved browser ciphertext and remove temporary exports when no longer needed. Other copies are not revoked.

Envelope v1 uses AES-256-GCM with random salt/nonce and PBKDF2-SHA256 (310,000 iterations). Payload v2 minimizes fields:

| Included inside encryption | Omitted from new snapshots |
| --- | --- |
| Dates, descriptions/merchants, amounts, currencies, categories and display flags | Credentials, access/public/link tokens, Plaid Item/account IDs and sync cursors |
| Bank/account **display names**, per-export random account aliases | Account-number masks, balances, net-worth summaries and budgets |
| Export timestamp and own-transfer sender | Raw Plaid responses, rules, bank passwords and database-management settings |

**Financial descriptions and names remain sensitive.** Encryption does not make a snapshot anonymous or safe to publish. Older files may include additional fields; the viewer discards unused legacy fields after decrypting but cannot rewrite copies. Read [viewer details](viewer/README.md) and [security limits](SECURITY.md).

## Host only the static viewer

This repository supplies configuration, **not a deployed site or hosted financial service**. Publishing source on GitHub does not itself make the viewer available on your phone.

For your Netlify or Vercel project, use the repository root, Node 22.14+ and the supplied configuration. Both run `npm run check:viewer` and publish **only `viewer-dist/`**. Netlify uses generated `_headers`; Vercel uses matching headers in `vercel.json`. `.vercelignore` limits CLI uploads to viewer inputs. Protect hosting/GitHub with MFA/passkeys and verify actual HTTPS response headers after deployment.

Do not publish the full working folder as static files, expose the Go server, add Plaid secrets as hosting variables, or inject analytics, session replay, remote scripts or preview toolbars. The host serves code and may see ordinary request metadata, but there is no financial upload endpoint. Selecting a snapshot reads it in the browser.

The service worker caches only the app shell. Offline use needs an initial HTTPS visit; test it on the intended phone/browser. Close existing viewer tabs/Home Screen sessions to allow app-shell updates. An attacker controlling the host/dependencies can replace code and capture unlocked data: encryption/CSP do not eliminate that risk.

## Data, backups and publication boundaries

- SQLite: `~/Library/Application Support/Ledger/ledger.db` and SQLite sidecars.
- Credentials/access tokens: macOS login Keychain, service `Ledger Local`.
- Sender preference: Mac browser storage; included in encrypted exports.
- Viewer: encrypted snapshot in that browser/origin's local storage; no shared cloud database.

The Mac database is **not application-encrypted**. Protect the computer, account and backups; FileVault/device controls are outside Ledger. Back up SQLite consistently while stopped and protect Keychain separately. A source clone does not restore connections, and phone exports are not full backups.

Shared: source, pinned dependencies, fictional tests, hosting configuration, generic Xcode project, documentation/screenshots and MIT license. Not shared: real databases/exports, credentials/tokens, local binaries/tools, installed dependencies, build output, personal signing team, provisioning profiles, signing keys or Xcode user workspace state. `.gitignore` is a safeguard, not a comprehensive secret scanner. Inspect staged files and history before every push; never attach real records to public issues.

After staging intended changes, run `node scripts/check-publication.mjs` to check the index for prohibited paths, common token/signing patterns and missing README assets. This supplements, not replaces, manual review and a dedicated secret scanner.

## Development and tests

```sh
npm ci --ignore-scripts
npm test
npm run check:viewer
npm run build
go test ./...
npm audit
```

Go tests normally use isolated temporary databases and mocks. The separate opt-in Sandbox test makes actual Sandbox API calls and tests Keychain storage:

```sh
LEDGER_TEST_SANDBOX=1 go test ./internal/app -run TestSandboxIntegration -count=1
```

Run it only with saved Sandbox credentials; never run automated tests using Production credentials.

| Path | Purpose |
| --- | --- |
| `cmd/ledger`, `internal/app` | Go server, SQLite, sync, Keychain and handlers |
| `web/src` | Mac interface and shared snapshot/e-transfer logic |
| `viewer/src`, `viewer/public` | Static read-only viewer and manifest |
| `deployment`, `scripts/check-viewer-build.*` | Hosting policy/static-output checks |
| `scripts/make-demo-snapshot.ts` | Fictional fixture generator; never reads financial data |
| `ios` | Optional earlier native companion; not required for the web viewer |

The shared native project has no development team selected. Use your own local signing settings if experimenting. The web viewer is the preferred manual-snapshot route and requires neither Xcode nor native signing. [Native prototype notes](ios/README.md).

### Troubleshooting

- **Blank page:** rebuild the appropriate target (`npm run build` for Mac, `npm run check:viewer` for viewer), restart/reload, and check port 8787 versus 8788. Do not reset bank connections.
- **Incorrect passphrase/altered snapshot:** choose the exact encrypted JSON and matching passphrase, not CSV, a printout or another export. There is no recovery. Try the fictional fixture to isolate browser/build problems.
- **Phone cannot open localhost:** that is the phone itself, not your Mac. Host the static viewer over HTTPS and manually import; keep the bank-connected backend private.
- **Repeated Keychain prompts:** verify the executable/item. Rebuilding can change macOS trust; never work around this by storing tokens in plaintext.
- **Different totals:** compare export time, environment, period/currency/bank and sender exclusion. Imports are not live sync and description-based classification can be imperfect.

## License

[MIT](LICENSE). Dependencies retain their own licenses. No bank/Plaid affiliation or endorsement is implied.
