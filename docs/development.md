# Development and advanced setup

## Manual build

If you prefer individual commands over `scripts/start.sh`:

```sh
npm ci --ignore-scripts
npm run build
go build -o ledger ./cmd/ledger
./ledger
```

Build the frontend before Go: the backend embeds its output. Reuse the same
executable path for macOS Keychain authorization. The launcher installs pinned
dependencies when needed, rebuilds changed source and opens the local app. It
does not install Node, Go or Apple's developer tools for you. If port 8787 is in
use, it opens the existing app and asks you to stop that process before updating.

## Verification

```sh
npm test
npm run check:viewer
npm run build
go test ./...
npm audit
```

Go tests normally use isolated temporary databases and mock services. The opt-in
Sandbox check uses saved Sandbox credentials, actual Sandbox API calls and
Keychain storage; do not run it with Production credentials:

```sh
LEDGER_TEST_SANDBOX=1 go test ./internal/app -run TestSandboxIntegration -count=1
```

## Account exclusions and compatibility

Amount and sender exclusions apply only to the selected **receiving account and
currency**. There are no built-in amount exclusions. Saving blank fields removes
that account/currency rule. The Mac stores preferences in its browser's local
storage, so use the same browser and origin (`http://127.0.0.1:8787`).

On upgrade, a previously saved global sender is copied once into separate rules
for the accounts already present; edit each rule as needed. The old hardcoded
1,200/3,000 amount exclusions are removed. If you still need them, select the
receiving account(s) and save those amounts explicitly. New accounts inherit no
rules. These settings affect e-transfer views and Overview's money-in metric;
records remain in Transactions and spending is not automatically offset.

New snapshots use **payload v3**, carrying account/currency rules inside the same
authenticated encrypted envelope v1. Every export generates fresh random account
aliases, remapping both records and rules together. API IDs/tokens, balances,
budgets, account masks and categorization rules are omitted. Bank/account display
names, descriptions and exclusion sender names remain sensitive.

The updated viewer accepts payloads v1/v2, converting an explicitly saved legacy
sender to account rules. Older files never stored the hardcoded amount rule, so
the updated viewer does not invent one. For consistent Mac/phone totals, export
a fresh v3 snapshot after configuring accounts. Older viewers/native builds must
be updated before opening v3; unsupported versions fail rather than silently
dropping the account rules.

## Project layout

| Path | Purpose |
| --- | --- |
| `cmd/ledger`, `internal/app` | Go server, SQLite, sync and Keychain |
| `web/src` | Mac UI and shared snapshot/e-transfer logic |
| `viewer/src`, `viewer/public` | Static viewer and app manifest |
| `deployment`, `scripts/check-viewer-build.*` | Hosting policy/output checks |
| `scripts/make-demo-snapshot.ts` | Fictional documentation fixture generator |
| `ios` | Optional native companion prototype; [build notes](../ios/README.md) |

Dashboard, Planning and separate Banks/Transfers navigation are absent from the
current interface; earlier backend capabilities remain in the source.

## Publication

After staging intended files, run `node scripts/check-publication.mjs`. Review
the diff, screenshot provenance and Git history before pushing. The guard checks
common private paths/token/signing patterns; it is not a complete secret scanner.
Do not publish databases, real exports, credentials, local tools, binaries,
installed dependencies, build output or personal Xcode signing/workspace files.

## Troubleshooting

- **Blank/stale UI:** stop the old process and run the launcher again. Mac uses
  port 8787, viewer preview 8788. On phone, close all viewer tabs/Home Screen
  windows, reopen and unlock to allow a new app-shell version to activate.
- **Keychain prompts:** authorize only Ledger's recognized executable/item.
  Rebuilding can change macOS trust. Never put tokens in plaintext files.
- **Different totals:** compare snapshot export time, bank, period, currency and
  receiving-account exclusions. Imports do not sync automatically.
- **Passphrase error:** use the exact exported encrypted JSON and its passphrase.
  Try the fictional fixture to isolate a browser/build issue. There is no recovery.
