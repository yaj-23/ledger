import SwiftUI
import UniformTypeIdentifiers

@main
struct LedgerPhoneApp: App {
    var body: some Scene { WindowGroup { ContentView() } }
}

private let palette: [Color] = [.cyan, .purple, .mint, .orange, .pink, .indigo, .teal, .brown]
private func money(_ value: Double, _ currency: String) -> String {
    value.formatted(.currency(code: currency == "Unknown" ? "CAD" : currency)) + (currency == "Unknown" ? " (unknown currency)" : "")
}
private struct CategoryTotal: Identifiable {
    let name: String
    let amount: Double
    let count: Int
    var id: String { name }
}

struct ContentView: View {
    @State private var snapshot: PhoneSnapshot? = try? SnapshotReader.load()
    @State private var passphrase = ""
    @State private var importing = false
    @State private var message = ""
    @State private var query = ""
    @State private var bank = "All banks"
    @State private var currency = "CAD"
    @State private var activityKind = "All"
    @State private var period = "All time"
    @State private var incomingAccount = "All accounts"
    @State private var transferQuery = ""
    @AppStorage("ownTransferSender") private var ownTransferSender = ""

    private var banks: [String] { Array(Set((snapshot?.transactions ?? []).map(\.bank).filter { !$0.isEmpty })).sorted() }
    private var currencies: [String] { Array(Set((snapshot?.transactions ?? []).map(\.currency))).sorted() }
    private var scoped: [PhoneTransaction] {
        let bounds = PhoneFilters.periodBounds(period)
        return (snapshot?.transactions ?? []).filter { (bank == "All banks" || $0.bank == bank) && $0.currency == currency && $0.date >= bounds.start && $0.date <= bounds.end }
    }
    private var categories: [CategoryTotal] {
        let grouped = Dictionary(grouping: scoped.filter(\.isSpending), by: \.category)
        return grouped.map { CategoryTotal(name: $0.key, amount: $0.value.reduce(0) { $0 + $1.amount }, count: $0.value.count) }.sorted { $0.amount > $1.amount }
    }
    private var spending: Double { categories.reduce(0) { $0 + $1.amount } }
    private var incoming: [PhoneTransaction] { scoped.filter { PhoneFilters.isIncomingETransfer($0, sender: snapshot?.version == 3 ? "" : ownTransferSender, rules: snapshot?.eTransferExclusions ?? []) }.sorted { $0.date > $1.date } }
    private func accountLabel(_ t: PhoneTransaction) -> String {
        let name = "\(t.bank) · \(t.account)"
        guard let key = t.accountKey else { return name + (t.accountMask.isEmpty ? "" : " · ••••\(t.accountMask)") }
        var keys: [String] = []
        for tx in snapshot?.transactions ?? [] where tx.bank == t.bank && tx.account == t.account {
            if let id = tx.accountKey, !keys.contains(id) { keys.append(id) }
        }
        return keys.count > 1 ? "\(name) · Account \((keys.firstIndex(of: key) ?? 0) + 1)" : name
    }
    private var incomingAccounts: [String] { Array(Set(incoming.map(accountLabel))).sorted() }
    private var displayedIncoming: [PhoneTransaction] { incoming.filter { (incomingAccount == "All accounts" || accountLabel($0) == incomingAccount) && (transferQuery.isEmpty || "\($0.name) \($0.merchant) \($0.account) \($0.bank)".localizedCaseInsensitiveContains(transferQuery)) } }
    private var activity: [PhoneTransaction] {
        scoped.filter { t in
            (activityKind == "All" || (activityKind == "Money in" ? t.amount < 0 : t.isSpending)) &&
            (query.isEmpty || "\(t.name) \(t.merchant) \(t.category) \(t.account) \(t.bank)".localizedCaseInsensitiveContains(query))
        }.sorted { $0.date > $1.date }
    }
    private var filters: some View {
        VStack(spacing: 12) { HStack {
            Menu { Picker("Bank", selection: $bank) { Text("All banks").tag("All banks"); ForEach(banks, id: \.self) { Text($0).tag($0) } } } label: { Label(bank, systemImage: "building.columns").lineLimit(1) }
            Spacer()
            Menu { Picker("Currency", selection: $currency) { ForEach(currencies, id: \.self) { Text($0).tag($0) } } } label: { Label(currency, systemImage: "chevron.down") }
        }; HStack { Menu { Picker("Period", selection: $period) { ForEach(["All time", "This month", "Last 30 days", "This year"], id: \.self) { Text($0).tag($0) } } } label: { Label(period, systemImage: "calendar") }; Spacer() } }.font(.subheadline.weight(.medium)).padding(14).background(.thinMaterial, in: RoundedRectangle(cornerRadius: 16))
    }
    var body: some View {
        TabView {
            NavigationStack {
                ScrollView {
                    VStack(alignment: .leading, spacing: 18) {
                        if let s = snapshot {
                            HStack { Label("PRIVATE OFFLINE COPY", systemImage: "lock.shield").font(.caption2.weight(.bold)).tracking(1); Spacer(); Text("Snapshot").font(.caption) }.foregroundStyle(.secondary)
                            Text("Your money,\nin perspective.").font(.largeTitle.bold()).fixedSize(horizontal: false, vertical: true)
                            Text("Exported \(s.createdAt.prefix(10)) · Refresh by importing a new snapshot").font(.caption).foregroundStyle(.secondary)
                            filters
                            VStack(alignment: .leading, spacing: 8) {
                                Text("SPENDING · MONEY OUT").font(.caption.weight(.semibold)).tracking(1).foregroundStyle(.secondary)
                                Text(money(spending, currency)).font(.system(size: 35, weight: .bold, design: .rounded)).minimumScaleFactor(0.6).lineLimit(1)
                                Text("\(scoped.filter(\.isSpending).count) posted transactions · \(bank)").font(.caption).foregroundStyle(.secondary)
                            }.frame(maxWidth: .infinity, alignment: .leading).ledgerCard()
                            VStack(alignment: .leading, spacing: 8) { Text("POSSIBLE E-TRANSFERS · MONEY IN").font(.caption.weight(.semibold)).tracking(1).foregroundStyle(.secondary); Text(money(incoming.reduce(0) { $0 - $1.amount }, currency)).font(.system(size: 30, weight: .bold, design: .rounded)).minimumScaleFactor(0.6).lineLimit(1); Text("\(incoming.count) posted transactions · not automatically subtracted from spending").font(.caption).foregroundStyle(.secondary) }.frame(maxWidth: .infinity, alignment: .leading).ledgerCard()
                            if snapshot?.version != 3 && ownTransferSender.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { Text("Own e-transfer sender is not set on this phone. Set it in Settings to exclude your transfers.").font(.caption).foregroundStyle(.orange) }
                            HStack(alignment: .firstTextBaseline) { Text("Spending breakdown").font(.title3.bold()); Spacer(); Text(currency).font(.caption).foregroundStyle(.secondary) }
                            if categories.isEmpty { Text("No posted spending in this selection.").foregroundStyle(.secondary).frame(maxWidth: .infinity, alignment: .leading).ledgerCard() }
                            else {
                                VStack(spacing: 14) {
                                    GeometryReader { geo in HStack(spacing: 0) { ForEach(Array(categories.enumerated()), id: \.element.id) { index, c in palette[index % palette.count].frame(width: max(0, geo.size.width * CGFloat(c.amount / max(spending, 1)))) } }.clipShape(Capsule()) }.frame(height: 8).accessibilityHidden(true)
                                    ForEach(Array(categories.enumerated()), id: \.element.id) { index, c in NavigationLink { CategoryDetail(name: c.name, currency: currency, transactions: scoped.filter { $0.isSpending && $0.category == c.name }) } label: { HStack(alignment: .top, spacing: 10) { Circle().fill(palette[index % palette.count]).frame(width: 9, height: 9).padding(.top, 5); VStack(alignment: .leading, spacing: 3) { Text(c.name).font(.subheadline.weight(.semibold)); Text("\(c.count) \(c.count == 1 ? "transaction" : "transactions") · \(Int((c.amount / max(spending, 1) * 100).rounded()))%").font(.caption).foregroundStyle(.secondary) }; Spacer(); Text(money(c.amount, currency)).font(.subheadline.weight(.semibold)); Image(systemName: "chevron.right").font(.caption).foregroundStyle(.secondary) }.foregroundStyle(.primary) }.buttonStyle(.plain) }
                                }.ledgerCard()
                            }
                            Text("Spending excludes transfers, credits, pending items and confirmed offsets. Values reflect the snapshot, not live balances.").font(.caption).foregroundStyle(.secondary)
                        } else {
                            Image(systemName: "lock.doc").font(.largeTitle).foregroundStyle(.tint); Text("Your finances, privately.").font(.title.bold()); Text("Import an encrypted snapshot from your Mac to get started.").foregroundStyle(.secondary)
                        }
                    }.padding(20)
                }.background(Color(uiColor: .systemGroupedBackground)).navigationTitle("Ledger").navigationBarTitleDisplayMode(.inline)
            }.tabItem { Label("Overview", systemImage: "chart.pie") }
            NavigationStack {
                VStack(spacing: 12) {
                    if snapshot != nil { filters.padding(.horizontal); HStack { Menu { Picker("Receiving account", selection: $incomingAccount) { Text("All accounts").tag("All accounts"); ForEach(incomingAccounts, id: \.self) { Text($0).tag($0) } } } label: { Label(incomingAccount, systemImage: "tray.and.arrow.down").lineLimit(1) }; Spacer() }.font(.subheadline).padding(.horizontal); VStack(alignment: .leading, spacing: 5) { Text("POSSIBLE E-TRANSFERS RECEIVED").font(.caption.weight(.semibold)).foregroundStyle(.secondary); Text(money(displayedIncoming.reduce(0) { $0 - $1.amount }, currency)).font(.title.bold()); Text("\(displayedIncoming.count) posted transactions · \(period)").font(.caption).foregroundStyle(.secondary); if snapshot?.version != 3 && ownTransferSender.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { Text("Own sender not set; configure it in Settings.").font(.caption).foregroundStyle(.orange) } }.frame(maxWidth: .infinity, alignment: .leading).ledgerCard().padding(.horizontal) }
                    if displayedIncoming.isEmpty { Spacer(); Text(snapshot == nil ? "Import a snapshot to see e-transfers." : "No incoming e-transfers for these filters.").foregroundStyle(.secondary); Spacer() }
                    else { List { Section { ForEach(displayedIncoming) { TransactionRow(t: $0) } } header: { Text("Incoming e-transfers") } footer: { Text("Identified from descriptions and may be missed or misidentified. Only exclusions saved for the receiving account and currency apply. Not necessarily income; not subtracted from spending.") } }.listStyle(.insetGrouped) }
                }.background(Color(uiColor: .systemGroupedBackground)).searchable(text: $transferQuery, prompt: "Search e-transfers").onChange(of: bank) { _ in incomingAccount = "All accounts" }.onChange(of: currency) { _ in incomingAccount = "All accounts" }.onChange(of: period) { _ in incomingAccount = "All accounts" }.navigationTitle("E-Transfers")
            }.tabItem { Label("E-Transfers", systemImage: "arrow.down.circle") }
            NavigationStack {
                VStack(spacing: 12) {
                    if snapshot != nil { filters.padding(.horizontal); Picker("Activity type", selection: $activityKind) { Text("All").tag("All"); Text("Spending").tag("Spending"); Text("Money in").tag("Money in") }.pickerStyle(.segmented).padding(.horizontal) }
                    if activity.isEmpty { Spacer(); Text(snapshot == nil ? "Import a snapshot to see transactions." : "No transactions match these filters.").foregroundStyle(.secondary); Spacer() }
                    else {
                        List { Section { ForEach(activity) { t in
                            VStack(alignment: .leading, spacing: 6) {
                                HStack(alignment: .top) { Text(t.merchant.isEmpty ? t.name : t.merchant).font(.subheadline.weight(.semibold)); Spacer(); Text((t.amount > 0 ? "−" : "+") + money(abs(t.amount), t.currency)).font(.subheadline.weight(.semibold)).foregroundStyle(t.amount < 0 ? Color.green : Color.primary) }
                                Text("\(t.date) · \(t.bank) · \(t.account)\(t.accountMask.isEmpty ? "" : " · ••••\(t.accountMask)")").font(.caption).foregroundStyle(.secondary)
                                Text("\(t.category)\(t.pending ? " · pending" : "")\(t.excluded ? " · excluded" : "")\(t.matched ? " · matched" : "")").font(.caption2).foregroundStyle(.secondary)
                            }.padding(.vertical, 4)
                        } } header: { Text("\(activity.count) transactions") } footer: { if activityKind == "Money in" { Text("Money in includes transfers between your own accounts, refunds and repayments; it is not income.") } } }.listStyle(.insetGrouped)
                    }
                }.background(Color(uiColor: .systemGroupedBackground)).searchable(text: $query, prompt: "Search transactions").navigationTitle("Transactions")
            }.tabItem { Label("Transactions", systemImage: "list.bullet") }
            NavigationStack {
                Form {
                    Section("Private offline copy") { Label("Your data stays on this device", systemImage: "lock.shield"); Text("The Mac connects to Plaid. This app does not connect to banks or update itself. Import a fresh encrypted snapshot when needed.").font(.footnote); Text("Snapshots contain sensitive financial data. Use a strong passphrase, transfer privately, and remove temporary copies when no longer needed.").font(.footnote) }
                    if let s = snapshot, s.version == 3 {
                        Section("E-transfer exclusions by account") {
                            ForEach(Array((s.eTransferExclusions ?? []).enumerated()), id: \.offset) { entry in
                                let rule = entry.element
                                VStack(alignment: .leading, spacing: 4) {
                                    Text(s.transactions.first(where: { $0.accountKey == rule.accountKey }).map(accountLabel) ?? "Account").font(.headline)
                                    Text("Amounts: " + (rule.amounts.isEmpty ? "None" : rule.amounts.map { money($0, rule.currency) }.joined(separator: ", "))).font(.caption)
                                    Text("Senders: " + (rule.senders.isEmpty ? "None" : rule.senders.joined(separator: "; "))).font(.caption)
                                }
                            }
                            Text("Edit account exclusions on your Mac and import a fresh snapshot. New accounts have no exclusions.").font(.footnote)
                        }
                    } else {
                        Section("Legacy own e-transfer sender") { TextField("Exact sender name after From:", text: $ownTransferSender).textInputAutocapitalization(.words).autocorrectionDisabled(); Text("Import a fresh snapshot for account-specific exclusions.").font(.footnote) }
                    }
                    Section("Import") { SecureField("Snapshot passphrase", text: $passphrase).textInputAutocapitalization(.never).autocorrectionDisabled(); Button("Choose encrypted snapshot") { importing = true }.disabled(passphrase.isEmpty); if !message.isEmpty { Text(message).font(.footnote) } }
                    Section("Diagnostics") { Button("Run synthetic snapshot test") { do { let fixture = #"{"format":"ledger-phone-snapshot","version":1,"kdf":"PBKDF2-SHA256","iterations":310000,"cipher":"AES-256-GCM","salt":"AQEBAQEBAQEBAQEBAQEBAQ==","nonce":"AgICAgICAgICAgIC","ciphertext":"lT0rJVJh5hjj7YQw/bgKzidsg08mV03sXvu1XtGtf6vy8BlwumuVSSj4Y/bnaAEZfhUVEco/Wj6sVju2qYBz23270eEba2NcP+LlbVPA4rDQtj75mgu7yF5ELj7naZUvivYwmoqUpUZhSQnXi4Y4efS5IuvmJEDwGLx/FB/bAfo75PBx8KdcJs/zMqQzTCI4tiJ2sfR6LnTUax6hzvA7Tk1tQi9D4gkgjCN58g=="}"#; _ = try SnapshotReader.decrypt(Data(fixture.utf8), passphrase: "test passphrase"); message = "Synthetic decryption test passed." } catch { message = "Synthetic decryption test failed: \(error.localizedDescription)" } }; Text("Uses built-in test data only; no financial data is accessed.").font(.footnote) }
                }.navigationTitle("Settings")
                .fileImporter(isPresented: $importing, allowedContentTypes: [.json, .data]) { result in
                    do {
                        let url = try result.get(); let scoped = url.startAccessingSecurityScopedResource(); defer { if scoped { url.stopAccessingSecurityScopedResource() } }
                        let fileSize = try url.resourceValues(forKeys: [.fileSizeKey]).fileSize ?? 0
                        guard fileSize > 0 && fileSize <= 50_000_000 else { throw SnapshotError.invalid }
                        let imported = try SnapshotReader.decrypt(Data(contentsOf: url), passphrase: passphrase)
                        try SnapshotReader.save(imported); snapshot = imported; if let sender = imported.ownTransferSender { ownTransferSender = sender }; passphrase = ""; bank = "All banks"; currency = imported.transactions.contains { $0.currency == "CAD" } ? "CAD" : (imported.transactions.first?.currency ?? "CAD"); message = "Snapshot imported."
                    } catch { message = error.localizedDescription }
                }
            }.tabItem { Label("Settings", systemImage: "gearshape") }
        }.tint(.cyan)
    }
}

private struct TransactionRow: View {
    let t: PhoneTransaction
    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .top) { Text(t.merchant.isEmpty ? t.name : t.merchant).font(.subheadline.weight(.semibold)); Spacer(); Text((t.amount > 0 ? "−" : "+") + money(abs(t.amount), t.currency)).font(.subheadline.weight(.semibold)).foregroundStyle(t.amount < 0 ? Color.green : Color.primary) }
            Text("\(t.date) · \(t.bank) · \(t.account)\(t.accountMask.isEmpty ? "" : " · ••••\(t.accountMask)")").font(.caption).foregroundStyle(.secondary)
            if !t.merchant.isEmpty && t.merchant != t.name { Text(t.name).font(.caption).foregroundStyle(.secondary) }
            Text("\(t.category)\(t.pending ? " · pending" : "")\(t.excluded ? " · excluded" : "")\(t.matched ? " · matched" : "")").font(.caption2).foregroundStyle(.secondary)
        }.padding(.vertical, 4)
    }
}

private struct CategoryDetail: View {
    let name: String
    let currency: String
    let transactions: [PhoneTransaction]
    private var merchants: [CategoryTotal] {
        let grouped = Dictionary(grouping: transactions) { $0.merchant.isEmpty ? $0.name : $0.merchant }
        return grouped.map { CategoryTotal(name: $0.key, amount: $0.value.reduce(0) { $0 + $1.amount }, count: $0.value.count) }.sorted { $0.amount > $1.amount }
    }
    var body: some View {
        List {
            Section("Category total") { HStack { Text("Spending"); Spacer(); Text(money(transactions.reduce(0) { $0 + $1.amount }, currency)).fontWeight(.semibold) } }
            Section("Merchants") { ForEach(merchants) { merchant in HStack { VStack(alignment: .leading) { Text(merchant.name); Text("\(merchant.count) transactions").font(.caption).foregroundStyle(.secondary) }; Spacer(); Text(money(merchant.amount, currency)).fontWeight(.semibold) } } }
            Section("Transactions") { ForEach(transactions.sorted { $0.date > $1.date }) { TransactionRow(t: $0) } }
        }.listStyle(.insetGrouped).navigationTitle(name).navigationBarTitleDisplayMode(.inline)
    }
}

private extension View {
    func ledgerCard() -> some View { padding(17).background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 20, style: .continuous)) }
}
