import SwiftUI

/// The hosted service's policy pages (internal/portal/legal).
@MainActor
enum PolicyLinks {
    static let base = "https://\(Session.hostedHost)"
    static let privacy = URL(string: "\(base)/privacy")!
    static let terms = URL(string: "\(base)/terms")!
    static let support = URL(string: "\(base)/support")!
}

/// 设置 → 关于: 隐私政策, 用户协议, 支持, opened in Safari.
struct AboutSection: View {
    var body: some View {
        Section {
            row(String(localized: "隐私政策"), icon: "hand.raised.fill", tile: .blue, PolicyLinks.privacy, id: "settings-privacy")
            row(String(localized: "用户协议"), icon: "doc.text.fill", tile: .graphite, PolicyLinks.terms, id: "settings-terms")
            row(String(localized: "支持"), icon: "questionmark.circle.fill", tile: .green, PolicyLinks.support, id: "settings-support")
        } header: { SectionLabel(String(localized: "关于")) }
    }

    private func row(_ title: String, icon: String, tile: TileColor, _ url: URL, id: String) -> some View {
        Link(destination: url) {
            HStack {
                FieldLabel(title, icon: icon, tile: tile)
                Image(systemName: "arrow.up.right").font(.system(size: 13, weight: .semibold)).foregroundStyle(.tertiaryText)
            }
            .contentShape(Rectangle())
        }
        .foregroundStyle(.primary)
        .accessibilityIdentifier(id)
    }
}

/// "注册即表示同意《用户协议》和《隐私政策》", both titles linked.
struct LegalAgreementLine: View {
    /// What the person is about to do: it leads the sentence.
    enum Lead { case signUp, signIn, either }
    var lead = Lead.signUp

    /// The whole sentence as Markdown, one string per lead so a translation can reorder it.
    private var markdown: String {
        let terms = PolicyLinks.terms.absoluteString, privacy = PolicyLinks.privacy.absoluteString
        switch lead {
        case .signUp: return String(localized: "注册即表示同意[《用户协议》](\(terms))和[《隐私政策》](\(privacy))")
        case .signIn: return String(localized: "登录即表示同意[《用户协议》](\(terms))和[《隐私政策》](\(privacy))")
        case .either: return String(localized: "登录或注册即表示同意[《用户协议》](\(terms))和[《隐私政策》](\(privacy))")
        }
    }

    var body: some View {
        let md = markdown
        Text((try? AttributedString(markdown: md)) ?? AttributedString(md))
            .font(.footnote)
            .foregroundStyle(.secondaryText)
            .multilineTextAlignment(.center)
            .frame(maxWidth: .infinity)
            .accessibilityIdentifier("legal-agreement")
    }
}
