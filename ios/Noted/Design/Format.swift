import Foundation

/// Date, time, duration and number text in the app's language.
/// Chinese is written as the prototype writes it; the other languages use Foundation's formatters.
/// Every function that depends on "now" takes it as a parameter (default `.now`) so it can be tested,
/// and every function that depends on the language takes a `locale` (default: the app's).
enum Fmt {
    /// The locale of dates, numbers and date pickers: zh_CN for the Chinese app, else the app's
    /// language with the device's region and clock settings.
    static var locale: Locale { AppLanguage.isChinese ? chinese : AppLanguage.locale }
    /// The old name of `locale`, kept for the date pickers that set it.
    static var zh: Locale { locale }

    private static let chinese = Locale(identifier: "zh_CN")
    private static func isChinese(_ l: Locale) -> Bool { AppLanguage.isChinese(l) }

    /// Gregorian, weeks start on Monday, the device's time zone.
    static var calendar: Calendar { calendar(chinese) }

    private static func calendar(_ locale: Locale) -> Calendar {
        var c = Calendar(identifier: .gregorian)
        c.locale = locale
        c.firstWeekday = 2
        c.timeZone = .current
        return c
    }

    /// Fields are added by the caller: `style(locale).month(.abbreviated).day()`.
    private static func style(_ locale: Locale) -> Date.FormatStyle {
        Date.FormatStyle(locale: locale, calendar: calendar(locale), timeZone: .current)
    }

    private static let weekdayChars = Array("日一二三四五六")

    private static let hmFormatter: DateFormatter = {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "HH:mm"
        return f
    }()
    private static let ymdFormatter: DateFormatter = {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    // MARK: dates

    /// "2026-10-08" in every language: identifiers and the server use it.
    static func ymd(_ d: Date) -> String { ymdFormatter.string(from: d) }
    /// "09:00"; elsewhere the locale's clock: "9:00 AM", "09:00".
    static func hm(_ d: Date, locale: Locale = Fmt.locale) -> String {
        if isChinese(locale) { return hmFormatter.string(from: d) }
        return d.formatted(style(locale).hour().minute())
    }
    /// "09:00–10:30"; elsewhere "9:00 – 10:30 AM".
    static func hmRange(_ a: Date, _ b: Date, locale: Locale = Fmt.locale) -> String {
        if isChinese(locale) { return "\(hm(a, locale: locale))–\(hm(b, locale: locale))" }
        return (a..<b).formatted(interval(locale).hour().minute())
    }
    /// "10月18日"; "Oct 18", "18. Okt."
    static func md(_ d: Date, locale: Locale = Fmt.locale) -> String {
        if isChinese(locale) {
            let c = calendar.dateComponents([.month, .day], from: d)
            return "\(c.month ?? 0)月\(c.day ?? 0)日"
        }
        return d.formatted(style(locale).month(.abbreviated).day())
    }
    /// "10月5日–11日", "10月28日–11月3日"; "Oct 5 – 11".
    static func mdRange(_ a: Date, _ b: Date, locale: Locale = Fmt.locale) -> String {
        if isChinese(locale) {
            let sameMonth = calendar.isDate(a, equalTo: b, toGranularity: .month)
            return sameMonth ? "\(md(a, locale: locale))–\(calendar.component(.day, from: b))日" : "\(md(a, locale: locale))–\(md(b, locale: locale))"
        }
        return (a..<b).formatted(interval(locale).month(.abbreviated).day())
    }
    /// "周六"; "Sat", "Sa."
    static func weekday(_ d: Date, locale: Locale = Fmt.locale) -> String {
        weekdayName(calendar.component(.weekday, from: d), locale: locale)
    }
    /// "六": the single character, for week strips and month grids; "S".
    static func weekdayShort(_ d: Date, locale: Locale = Fmt.locale) -> String {
        weekdayChar(calendar.component(.weekday, from: d), locale: locale)
    }
    /// Calendar weekday number (1 = Sunday … 7 = Saturday) to "一".."日"; "M".."S".
    static func weekdayChar(_ weekday: Int, locale: Locale = Fmt.locale) -> String {
        let i = ((weekday - 1) % 7 + 7) % 7
        return isChinese(locale) ? String(weekdayChars[i]) : calendar(locale).veryShortStandaloneWeekdaySymbols[i]
    }
    /// Calendar weekday number to "周一".."周日"; "Mon".."Sun".
    static func weekdayName(_ weekday: Int, locale: Locale = Fmt.locale) -> String {
        let i = ((weekday - 1) % 7 + 7) % 7
        return isChinese(locale) ? "周" + String(weekdayChars[i]) : calendar(locale).shortWeekdaySymbols[i]
    }
    /// Several weekdays in one phrase: "一、三"; "Mon, Wed".
    static func weekdayList(_ weekdays: [Int], locale: Locale = Fmt.locale) -> String {
        if isChinese(locale) { return weekdays.map { weekdayChar($0, locale: locale) }.joined(separator: "、") }
        return weekdays.map { weekdayName($0, locale: locale) }.formatted(.list(type: .and, width: .narrow).locale(locale))
    }
    /// "10月10日 周六"; "Sat, Oct 10".
    static func mdw(_ d: Date, locale: Locale = Fmt.locale) -> String {
        if isChinese(locale) { return "\(md(d, locale: locale)) \(weekday(d, locale: locale))" }
        return d.formatted(style(locale).month(.abbreviated).day().weekday(.abbreviated))
    }
    /// "2026年10月"; "October 2026".
    static func ym(_ d: Date, locale: Locale = Fmt.locale) -> String {
        if isChinese(locale) {
            let c = calendar.dateComponents([.year, .month], from: d)
            return "\(c.year ?? 0)年\(c.month ?? 0)月"
        }
        return d.formatted(style(locale).year().month(.wide))
    }
    /// "10月"; "October".
    static func month(_ d: Date, locale: Locale = Fmt.locale) -> String {
        let m = calendar.component(.month, from: d)
        return isChinese(locale) ? "\(m)月" : calendar(locale).standaloneMonthSymbols[m - 1]
    }

    private static func interval(_ locale: Locale) -> Date.IntervalFormatStyle {
        Date.IntervalFormatStyle(locale: locale, calendar: calendar(locale), timeZone: .current)
    }

    /// Whole days from `now`'s day to `d`'s day (negative in the past).
    static func dayDiff(_ d: Date, from now: Date = .now) -> Int {
        let c = calendar
        return c.dateComponents([.day], from: c.startOfDay(for: now), to: c.startOfDay(for: d)).day ?? 0
    }

    /// 今天 / 明天 / 昨天 / 后天 / 周X (later this week) / 10月18日.
    static func day(_ d: Date, now: Date = .now, locale: Locale = Fmt.locale) -> String {
        let n = dayDiff(d, from: now)
        switch n {
        case 0: return String(localized: "今天")
        case 1: return String(localized: "明天")
        case -1: return String(localized: "昨天")
        case 2: return String(localized: "后天")
        default:
            if n > 2, let week = calendar.dateInterval(of: .weekOfYear, for: now), d < week.end { return weekday(d, locale: locale) }
            return md(d, locale: locale)
        }
    }

    /// "明天 09:30", or just the day when there is no time.
    static func dayTime(_ d: Date, hasTime: Bool = true, now: Date = .now, locale: Locale = Fmt.locale) -> String {
        hasTime ? "\(day(d, now: now, locale: locale)) \(hm(d, locale: locale))" : day(d, now: now, locale: locale)
    }

    /// When something was last edited: today "10:42", yesterday "昨天", this past week "周三", else "10月3日".
    static func stamp(_ d: Date, now: Date = .now, locale: Locale = Fmt.locale) -> String {
        let n = -dayDiff(d, from: now)
        if n <= 0 { return hm(d, locale: locale) }
        if n == 1 { return String(localized: "昨天") }
        if n < 7 { return weekday(d, locale: locale) }
        return md(d, locale: locale)
    }

    /// "还剩 41 天" / "今天截止" / "已过期 3 天".
    static func daysLeft(_ n: Int) -> String {
        if n > 0 { return String(localized: "还剩 \(n) 天") }
        if n == 0 { return String(localized: "今天截止") }
        return String(localized: "已过期 \(-n) 天")
    }

    // MARK: durations

    /// "45 分钟", "1 小时", "1 小时 30 分"; "45 min", "1 hr", "1 hr, 30 min".
    static func duration(minutes m: Int, locale: Locale = Fmt.locale) -> String {
        if isChinese(locale) {
            let h = m / 60, r = m % 60
            if h == 0 { return "\(r) 分钟" }
            return r == 0 ? "\(h) 小时" : "\(h) 小时 \(r) 分"
        }
        return Duration.seconds(m * 60).formatted(.units(allowed: [.hours, .minutes], width: .abbreviated).locale(locale))
    }

    /// The length of a span, or nil when it is not positive.
    static func duration(from a: Date, to b: Date, locale: Locale = Fmt.locale) -> String? {
        let m = Int(b.timeIntervalSince(a) / 60)
        return m > 0 ? duration(minutes: m, locale: locale) : nil
    }

    // MARK: numbers

    /// 3 → "3", 2.5 → "2.5"; the locale's decimal mark elsewhere ("2,5"), never grouped.
    static func number(_ v: Double, locale: Locale = Fmt.locale) -> String {
        if isChinese(locale) { return v == v.rounded() ? String(Int(v)) : String(format: "%.1f", v) }
        return v.formatted(.number.precision(.fractionLength(0...1)).grouping(.never).locale(locale))
    }

    /// Shares with up to four decimals and no trailing zeros.
    static func shares(_ v: Double) -> String {
        let s = String(format: "%.4f", v)
        return s.replacingOccurrences(of: "0+$", with: "", options: .regularExpression)
            .replacingOccurrences(of: "\\.$", with: "", options: .regularExpression)
    }

    /// "$1,234.56"; `signed` adds "+" to gains. Losses use the minus sign "−".
    static func money(_ v: Double, currency: String = "USD", signed: Bool = false, cents: Bool = true) -> String {
        let f = NumberFormatter()
        f.locale = Locale(identifier: "en_US")
        f.numberStyle = .decimal
        f.minimumFractionDigits = cents ? 2 : 0
        f.maximumFractionDigits = cents ? 2 : 0
        let body = f.string(from: NSNumber(value: abs(v))) ?? String(abs(v))
        let symbol: String
        switch currency.uppercased() {
        case "USD", "": symbol = "$"
        case "CNY", "RMB": symbol = "¥"
        case "EUR": symbol = "€"
        case "HKD": symbol = "HK$"
        default: symbol = currency.uppercased() + " "
        }
        let sign = v < 0 ? "−" : (signed && v > 0 ? "+" : "")
        return sign + symbol + body
    }

    /// A percentage given in percent units: 7.8 → "7.80%", signed "+7.80%", "−3.10%".
    static func percent(_ v: Double, signed: Bool = false, digits: Int = 2) -> String {
        let sign = v < 0 ? "−" : (signed && v > 0 ? "+" : "")
        return sign + String(format: "%.\(digits)f", abs(v)) + "%"
    }
}

extension Date {
    /// Midnight at the start of this date's day.
    var startOfDay: Date { Fmt.calendar.startOfDay(for: self) }
    /// The same time `n` days later.
    func adding(days n: Int) -> Date { Fmt.calendar.date(byAdding: .day, value: n, to: self) ?? self }
    /// Monday of this date's week, at midnight.
    var startOfWeek: Date { Fmt.calendar.dateInterval(of: .weekOfYear, for: self)?.start ?? startOfDay }
    /// The 1st of this date's month, at midnight.
    var startOfMonth: Date { Fmt.calendar.dateInterval(of: .month, for: self)?.start ?? startOfDay }
    func isSameDay(as other: Date) -> Bool { Fmt.calendar.isDate(self, inSameDayAs: other) }
    /// Minutes since midnight.
    var minuteOfDay: Int {
        let c = Fmt.calendar.dateComponents([.hour, .minute], from: self)
        return (c.hour ?? 0) * 60 + (c.minute ?? 0)
    }
    /// This day at hour:minute.
    func at(hour: Int, minute: Int = 0) -> Date {
        Fmt.calendar.date(bySettingHour: hour, minute: minute, second: 0, of: self) ?? self
    }
    /// Next Monday at midnight (the 下周一 chip).
    var nextMonday: Date { startOfWeek.adding(days: 7) }
}
