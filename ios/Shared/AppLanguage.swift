import Foundation
import os

/// The language the app is shown in, and the locale its dates and numbers follow.
/// Lives in Shared so the app, the widgets and the watch agree.
enum AppLanguage {
    /// BCP-47 tag of the localization in use: "zh-Hans", "en", "de", …
    static var tag: String { Bundle.main.preferredLocalizations.first ?? "zh-Hans" }

    static var isChinese: Bool { isChinese(locale) }
    static func isChinese(_ locale: Locale) -> Bool { locale.language.languageCode == .chinese }

    private static let cached = OSAllocatedUnfairLock<(device: Locale, app: Locale)?>(initialState: nil)

    /// The app's language with the device's region and clock settings (12 or 24 hours).
    static var locale: Locale {
        let device = Locale.current
        return cached.withLock { c in
            if let c, c.device == device { return c.app }
            var parts = Locale.Components(locale: device)
            parts.languageComponents = Locale.Language.Components(identifier: tag)
            let app = Locale(components: parts)
            c = (device, app)
            return app
        }
    }
}
