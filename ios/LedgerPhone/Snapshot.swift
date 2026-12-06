import Foundation
import CryptoKit
import CommonCrypto

struct PhoneTransaction: Codable, Identifiable {
    let date: String, name: String, merchant: String, category: String
    let amount: Double
    let pending: Bool, excluded: Bool, matched: Bool, isSpending: Bool
    let currency: String, bank: String, account: String
    let accountKey: String?
    private let legacyAccountMask: String?
    var accountMask: String { legacyAccountMask ?? "" }
    var id: UUID = UUID()
    enum CodingKeys: String, CodingKey { case date, name, merchant, category, amount, pending, excluded, matched, isSpending, currency, bank, account, accountKey; case legacyAccountMask = "accountMask" }
}
struct PhoneBudget: Codable { let category: String; let limit: Double }
struct PhoneDashboard: Codable { let netWorth: Double, assets: Double, debt: Double; let balancesAvailable: Bool; let omittedAccounts: Int }
struct TransferExclusion: Codable { let accountKey: String; let currency: String; let amounts: [Double]; let senders: [String] }
struct PhoneSnapshot: Codable { let version: Int; let createdAt: String; let transactions: [PhoneTransaction]; let budgets: [PhoneBudget]?; let dashboard: PhoneDashboard?; let ownTransferSender: String?; let eTransferExclusions: [TransferExclusion]? }

enum PhoneFilters {
    static func isIncomingETransfer(_ t: PhoneTransaction, sender: String = "", rules: [TransferExclusion] = []) -> Bool {
        guard t.amount < 0, !t.pending else { return false }
        let description = "\(t.name) \(t.merchant)".lowercased().replacingOccurrences(of: "[‐‑‒–—−]", with: "-", options: .regularExpression)
        guard description.range(of: #"\be[\s-]*transfer\b|\binterac\b.{0,20}\btransfer\b|\bemail money transfer\b"#, options: .regularExpression) != nil else { return false }
        let rule = rules.first { $0.accountKey == t.accountKey && $0.currency == t.currency }
        if rule?.amounts.contains(where: { ($0 * 100).rounded() == (-t.amount * 100).rounded() }) == true { return false }
        for excludedSender in (rule?.senders ?? []) + (sender.isEmpty ? [] : [sender]) {
            let expected = excludedSender.trimmingCharacters(in: .whitespacesAndNewlines).replacingOccurrences(of: #"\s+"#, with: " ", options: .regularExpression).lowercased()
            if !expected.isEmpty, let range = t.name.range(of: #"\bfrom:\s*"#, options: [.regularExpression, .caseInsensitive]) {
                let actual = String(t.name[range.upperBound...]).trimmingCharacters(in: .whitespacesAndNewlines).replacingOccurrences(of: #"\s+"#, with: " ", options: .regularExpression).lowercased()
                if actual == expected { return false }
            }
        }
        return true
    }
    static func periodBounds(_ period: String, now: Date = Date(), calendar: Calendar = .current) -> (start: String, end: String) {
        let formatter = DateFormatter(); formatter.calendar = calendar; formatter.locale = Locale(identifier: "en_US_POSIX"); formatter.timeZone = calendar.timeZone; formatter.dateFormat = "yyyy-MM-dd"
        let end = formatter.string(from: now)
        let start: String
        switch period {
        case "This month": start = formatter.string(from: calendar.date(from: calendar.dateComponents([.year, .month], from: now)) ?? now)
        case "This year": start = formatter.string(from: calendar.date(from: calendar.dateComponents([.year], from: now)) ?? now)
        case "Last 30 days": start = formatter.string(from: calendar.date(byAdding: .day, value: -29, to: now) ?? now)
        default: start = ""
        }
        return (start, end)
    }
    static func matchesPeriod(_ date: String, period: String, now: Date = Date(), calendar: Calendar = .current) -> Bool {
        let bounds = periodBounds(period, now: now, calendar: calendar)
        return date >= bounds.start && date <= bounds.end
    }
}
private struct Envelope: Decodable { let format: String; let version: Int; let kdf: String; let iterations: Int; let cipher: String; let salt: Data; let nonce: Data; let ciphertext: Data }
enum SnapshotError: LocalizedError {
    case invalid, decryption, storage
    var errorDescription: String? { switch self { case .invalid: return "This is not a supported Ledger snapshot."; case .decryption: return "The passphrase is incorrect or the snapshot was altered."; case .storage: return "The snapshot could not be stored securely." } }
}

enum SnapshotReader {
    static func decrypt(_ data: Data, passphrase: String) throws -> PhoneSnapshot {
        guard data.count <= 50_000_000, let box = try? JSONDecoder().decode(Envelope.self, from: data), box.format == "ledger-phone-snapshot", box.version == 1, box.kdf == "PBKDF2-SHA256", box.iterations == 310_000, box.cipher == "AES-256-GCM", box.salt.count == 16, box.nonce.count == 12, box.ciphertext.count >= 16 else { throw SnapshotError.invalid }
        let pass = Array(passphrase.utf8)
        var derived = [UInt8](repeating: 0, count: 32)
        let status = pass.withUnsafeBytes { passBytes in box.salt.withUnsafeBytes { saltBytes in
            CCKeyDerivationPBKDF(CCPBKDFAlgorithm(kCCPBKDF2), passBytes.bindMemory(to: Int8.self).baseAddress, pass.count, saltBytes.bindMemory(to: UInt8.self).baseAddress, box.salt.count, CCPseudoRandomAlgorithm(kCCPRFHmacAlgSHA256), UInt32(box.iterations), &derived, 32)
        } }
        guard status == kCCSuccess else { throw SnapshotError.decryption }
        defer { for i in derived.indices { derived[i] = 0 } }
        let nonce = try AES.GCM.Nonce(data: box.nonce)
        let encrypted = box.ciphertext.dropLast(16)
        let tag = box.ciphertext.suffix(16)
        guard let sealed = try? AES.GCM.SealedBox(nonce: nonce, ciphertext: encrypted, tag: tag), let plaintext = try? AES.GCM.open(sealed, using: SymmetricKey(data: derived)), let snapshot = try? JSONDecoder().decode(PhoneSnapshot.self, from: plaintext), (1...3).contains(snapshot.version), snapshot.transactions.count <= 100_000 else { throw SnapshotError.decryption }
        if snapshot.version >= 2 && snapshot.transactions.contains(where: { $0.accountKey?.isEmpty != false || !$0.accountMask.isEmpty }) { throw SnapshotError.invalid }
        if snapshot.version == 3 {
            guard let rules = snapshot.eTransferExclusions, rules.count <= 2000 else { throw SnapshotError.invalid }
            let accounts = Set(snapshot.transactions.compactMap(\.accountKey))
            var keys = Set<String>()
            for rule in rules {
                guard accounts.contains(rule.accountKey), rule.currency.range(of: #"^[A-Z]{3}$|^$"#, options: .regularExpression) != nil, rule.amounts.count <= 50, rule.senders.count <= 20, rule.amounts.allSatisfy({ $0.isFinite && $0 > 0 && $0 <= 1e12 && abs($0 * 100 - ($0 * 100).rounded()) <= 0.001 }), rule.senders.allSatisfy({ !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && $0.count <= 300 }), keys.insert(rule.accountKey + "\u{0}" + rule.currency).inserted else { throw SnapshotError.invalid }
            }
        }
        return snapshot
    }
    static func save(_ snapshot: PhoneSnapshot) throws {
        let dir = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
        var folder = dir.appendingPathComponent("Ledger", isDirectory: true)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true, attributes: [.protectionKey: FileProtectionType.complete])
        var values = URLResourceValues(); values.isExcludedFromBackup = true; try folder.setResourceValues(values)
        let data = try JSONEncoder().encode(snapshot)
        try data.write(to: folder.appendingPathComponent("snapshot.json"), options: [.atomic, .completeFileProtection])
    }
    static func load() throws -> PhoneSnapshot {
        let dir = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: false)
        return try JSONDecoder().decode(PhoneSnapshot.self, from: Data(contentsOf: dir.appendingPathComponent("Ledger/snapshot.json")))
    }
}
