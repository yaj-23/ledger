# Ledger

Self-hosted personal finance for macOS, with an encrypted snapshot viewer for your phone.
Your Mac connects to Plaid; you control the local records and credentials.

![Ledger viewer with fictional transactions](docs/images/viewer-overview.jpg)

<details>
<summary>More screenshots — fictional data only</summary>

![Category merchants and transactions](docs/images/viewer-category.jpg)
![Incoming e-transfers by account](docs/images/viewer-etransfers.jpg)
![Phone layout](docs/images/viewer-mobile.jpg)

[Screenshot provenance](docs/images/README.md)
</details>

## 1. Install and open Ledger

Install [Node.js 22.14+](https://nodejs.org/en/download) and [Go 1.26.1+](https://go.dev/dl/).
On your Mac, run `xcode-select --install` if Apple's command-line tools are missing.
Full Xcode is **not required** for the web viewer.

Then run:

```sh
git clone https://github.com/yaj-23/ledger.git
cd ledger
./scripts/start.sh
```

The launcher installs dependencies, builds Ledger and opens **http://127.0.0.1:8787**.
Keep its terminal open; **Control-C** stops Ledger. For later starts, double-click
**Start Ledger.command** in the project folder or run `./scripts/start.sh` again.
To update: stop Ledger, run `git pull`, then start it again. Bank connections are retained.

## 2. Connect your banks

1. Create your own [Plaid developer account](https://dashboard.plaid.com/signup).
2. In Ledger **Settings**, select **Sandbox**, enter your client ID/Sandbox secret and save to Keychain.
3. Choose **Connect Sandbox bank** and use [Plaid's test credentials](https://plaid.com/docs/sandbox/test-credentials/).
4. Once tested, check your Plaid Transactions entitlement/costs, save **Production** credentials and choose **Connect real bank**.

Ledger requests **Transactions only** and up to **730 days** of history where supported.
Bank availability and history vary. It checks for updates every 15 minutes while awake/running;
Plaid and banks control when new activity arrives. If connection setup fails, use
**Settings → Connection recovery** before reconnecting: Trial slots are limited.
[$0/month is a target, not a guarantee; review Plaid's terms and costs.](https://plaid.com/docs/account/billing/)

## 3. Explore and personalize

- **Overview:** spending, incoming e-transfers, category breakdowns and top merchants; filter by bank/period/currency.
- **E-Transfers:** incoming transfers by receiving account, with search. Set optional **amount and sender exclusions for each receiving account and currency**. New accounts have none.
- **Transactions:** search, categories, exclusions, pagination, CSV and print/PDF.
- **Settings:** connections/sync, categorization rules, account exclusions and encrypted exports.

E-transfers are detected from descriptions and are not necessarily income.
Money in is shown separately; it is not automatically subtracted from spending.
For sender exclusions, use the exact name after `From:`; enter amounts separated by commas.
Your saved account rules travel inside the encrypted snapshot. [Upgrading existing exclusions](docs/development.md#account-exclusions-and-compatibility).

## 4. Use it on your phone

1. On your Mac, **Sync now**, then **Settings → Download encrypted snapshot** with a strong, unique passphrase.
2. Transfer the encrypted JSON privately so it is available in your phone's Files picker.
3. Open a deployed viewer in Safari, select the file and unlock locally. Use **Share → Add to Home Screen** for app-like access.

The [project's viewer](https://ledgerviewer.netlify.app/) serves the viewer code; importing reads the file in your browser.
Snapshots are **manual, point-in-time copies**. Export/import again for new data. Keep the passphrase; there is no recovery.

To host your own viewer on **Netlify or Vercel**, import this repository from its root, use Node 22,
build command `npm run check:viewer`, and publish directory **`viewer-dist`**. The supplied configs
set security headers. Add **no Plaid credentials** to hosting. Disable injected badges, toolbars,
analytics and third-party scripts. [Hosting and privacy details](viewer/README.md).

## Try a demo without Plaid

```sh
npm ci --ignore-scripts
npm run check:viewer
npm run preview:viewer
```

At **http://127.0.0.1:8788**, choose `viewer/tests/demo-encrypted.json` and use
`ledger demo only - not a real secret`. The fictional demo shows CAD 1,210.30 spending
and CAD 185 incoming e-transfers with its saved account rules. Never reuse its public passphrase.

## Privacy and technical details

Records: `~/Library/Application Support/Ledger/ledger.db`. Secrets: macOS Keychain, service `Ledger Local`.
The database is **not application-encrypted**; protect your Mac and backups. Snapshots omit Plaid
credentials/IDs/tokens, balances, budgets and account masks, but still contain sensitive transaction descriptions.
The viewer saves only encrypted snapshots; passphrases/decrypted records stay in memory, with automatic locking.
Hosting/source account compromise can still replace viewer code. Ledger is a prototype without an independent security audit.

[Security boundaries](SECURITY.md) · [Builds, tests, upgrades and troubleshooting](docs/development.md) · [MIT license](LICENSE)
