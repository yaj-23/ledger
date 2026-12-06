import Foundation

let fixture = #"{"format":"ledger-phone-snapshot","version":1,"kdf":"PBKDF2-SHA256","iterations":310000,"cipher":"AES-256-GCM","salt":"AQEBAQEBAQEBAQEBAQEBAQ==","nonce":"AgICAgICAgICAgIC","ciphertext":"lT0rJVJh5hjj7YQw/bgKzidsg08mV03sXvu1XtGtf6vy8BlwumuVSSj4Y/bnaAEZfhUVEco/Wj6sVju2qYBz23270eEba2NcP+LlbVPA4rDQtj75mgu7yF5ELj7naZUvivYwmoqUpUZhSQnXi4Y4efS5IuvmJEDwGLx/FB/bAfo75PBx8KdcJs/zMqQzTCI4tiJ2sfR6LnTUax6hzvA7Tk1tQi9D4gkgjCN58g=="}"#
let data = Data(fixture.utf8)
do {
    let snapshot = try SnapshotReader.decrypt(data, passphrase: "test passphrase")
    precondition(snapshot.version == 1 && snapshot.transactions.isEmpty)
    do { _ = try SnapshotReader.decrypt(data, passphrase: "wrong passphrase"); fatalError("wrong passphrase accepted") } catch { }
    print("Synthetic snapshot decryption and wrong-passphrase checks passed")
} catch { fatalError("Snapshot compatibility failed: \(error)") }

let sample = #"{"date":"2026-12-01","name":"INTERAC e-Transfer From: EXAMPLE P PERSON","merchant":"","category":"transfer","amount":-50,"pending":false,"excluded":false,"matched":false,"isSpending":false,"currency":"CAD","bank":"Bank","account":"Checking","accountMask":"1234"}"#
let transfer = try JSONDecoder().decode(PhoneTransaction.self, from: Data(sample.utf8))
precondition(PhoneFilters.isIncomingETransfer(transfer, sender: "") == true)
precondition(PhoneFilters.isIncomingETransfer(transfer, sender: "Example P Person") == false)
let large = sample.replacingOccurrences(of: "\"amount\":-50", with: "\"amount\":-1200")
let largeTransfer = try JSONDecoder().decode(PhoneTransaction.self, from: Data(large.utf8))
precondition(!PhoneFilters.isIncomingETransfer(largeTransfer, sender: ""))
let formatter = DateFormatter(); formatter.dateFormat = "yyyy-MM-dd HH:mm"; formatter.timeZone = TimeZone(secondsFromGMT: 0)
var calendar = Calendar(identifier: .gregorian); calendar.timeZone = TimeZone(secondsFromGMT: 0)!
let now = formatter.date(from: "2026-12-04 12:00")!
precondition(PhoneFilters.matchesPeriod("2026-12-01", period: "This month", now: now, calendar: calendar))
precondition(!PhoneFilters.matchesPeriod("2026-11-30", period: "This month", now: now, calendar: calendar))
precondition(!PhoneFilters.matchesPeriod("2026-12-05", period: "All time", now: now, calendar: calendar))
print("Synthetic e-transfer and date-filter checks passed")

let minimalTransaction = sample.replacingOccurrences(of: "\"accountMask\":\"1234\"", with: "\"accountKey\":\"fictional-account-alias\"")
let minimalPayload = "{\"version\":2,\"createdAt\":\"2026-12-01T00:00:00Z\",\"ownTransferSender\":\"EXAMPLE P PERSON\",\"transactions\":[\(minimalTransaction)]}"
let minimal = try JSONDecoder().decode(PhoneSnapshot.self, from: Data(minimalPayload.utf8))
precondition(minimal.version == 2 && minimal.budgets == nil && minimal.dashboard == nil)
precondition(minimal.transactions[0].accountKey == "fictional-account-alias" && minimal.transactions[0].accountMask.isEmpty)
precondition(!PhoneFilters.isIncomingETransfer(minimal.transactions[0], sender: minimal.ownTransferSender ?? ""))
print("Minimized snapshot and sender compatibility checks passed")
