# Screenshot provenance

Screenshots in this directory show `viewer/tests/demo-encrypted.json`, generated
entirely from fictional records by `scripts/make-demo-snapshot.ts`. They do not
show the maintainer's financial data. Device-sized screenshots are browser
viewport previews, not a claim of verification on a physical iPhone.

Demo passphrase: `ledger demo only - not a real secret`.

Regenerate the encrypted fixture with Node 22.14 or newer:

```sh
node --experimental-strip-types scripts/make-demo-snapshot.ts
```

Open it in the viewer, select **All time**, and capture Overview, a category
drill-down, E-Transfers and a narrow mobile viewport. Because the viewer locks when hidden,
keep the test tab visible or unlock it again between captures. Capture only this
fictional fixture when updating documentation.
