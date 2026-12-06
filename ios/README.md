# Ledger Offline for iPhone (prototype)

This is a read-only, offline companion in development. The Mac remains responsible for Plaid and is the source of truth. The phone does not receive Plaid secrets, access tokens, or connection identifiers, and makes no bank API calls. It reads a passphrase-encrypted snapshot that the user deliberately exports and transfers.

The snapshot envelope uses PBKDF2-HMAC-SHA256 (310,000 iterations, random 16-byte salt) and AES-256-GCM (random 12-byte nonce). Only explicitly allowlisted financial fields are included. The iPhone imports a decrypted copy into its app container with complete file protection and excludes the folder from iCloud/device backup. An unlocked device or compromised app may still access its local copy; this is a prototype, not an audited security product. Do not lose the passphrase: there is no recovery.

The prototype has Overview, E-Transfers, Transactions and Settings, with category/merchant drill-downs. It is not fully feature-equivalent to the Mac, does not edit budgets or rules, and does not synchronize changes back. Snapshot payloads v1/v2 and account-rule v3 are supported; new exports omit balances, budgets and account masks. Display names/descriptions remain sensitive. The static [web viewer](../viewer/README.md) is the preferred manual-import route and does not need Xcode or native signing. Simulator builds and synthetic tests are not a full physical-device security verification.

Open `LedgerPhone.xcodeproj` with Xcode, select a personal development team and a unique bundle identifier, and build for a connected device only after the setup and security review are complete. Do not commit signing settings, credentials, exported snapshots, or real test data.

The shared project deliberately leaves `DEVELOPMENT_TEAM` blank. Keep your own team selection and provisioning material local; never commit Xcode `xcuserdata`, signing certificates or profiles. This is optional experimental source, not an App Store release.

From the repository root, check the snapshot reader without a connected phone:

```sh
xcrun swiftc ios/LedgerPhone/Snapshot.swift ios/Tests/main.swift -o /tmp/ledger-snapshot-tests
/tmp/ledger-snapshot-tests
```

For an unsigned simulator build (full Xcode and an installed iOS simulator SDK required):

```sh
xcodebuild -project ios/LedgerPhone.xcodeproj -scheme LedgerPhone \
  -sdk iphonesimulator -configuration Debug \
  -destination 'generic/platform=iOS Simulator' \
  -derivedDataPath /tmp/ledger-simulator-build CODE_SIGNING_ALLOWED=NO build
```
