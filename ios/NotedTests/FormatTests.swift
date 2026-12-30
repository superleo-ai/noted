import XCTest
@testable import Noted

final class FormatTests: XCTestCase {
    /// Saturday 2026-10-10 11:00 local.
    private let now: Date = {
        var c = DateComponents(); c.year = 2026; c.month = 10; c.day = 10; c.hour = 11
        return Fmt.calendar.date(from: c)!
    }()

    func testRelativeDays() {
        XCTAssertEqual(Fmt.day(now, now: now), "今天")
        XCTAssertEqual(Fmt.day(now.adding(days: 1), now: now), "明天")
        XCTAssertEqual(Fmt.day(now.adding(days: -1), now: now), "昨天")
        XCTAssertEqual(Fmt.day(now.adding(days: 2), now: now), "后天")
        XCTAssertEqual(Fmt.day(now.adding(days: 8), now: now), "10月18日")
        XCTAssertEqual(Fmt.mdw(now), "10月10日 周六")
    }

    func testLaterThisWeekIsAWeekday() {
        let monday = now.adding(days: -5)   // 10月5日 周一
        XCTAssertEqual(Fmt.day(monday.adding(days: 3), now: monday), "周四")
    }

    func testStamps() {
        XCTAssertEqual(Fmt.stamp(now.at(hour: 9, minute: 5), now: now), "09:05")
        XCTAssertEqual(Fmt.stamp(now.adding(days: -1), now: now), "昨天")
        XCTAssertEqual(Fmt.stamp(now.adding(days: -3), now: now), "周三")
        XCTAssertEqual(Fmt.stamp(now.adding(days: -9), now: now), "10月1日")
    }

    func testDurationsAndMoney() {
        XCTAssertEqual(Fmt.duration(minutes: 30), "30 分钟")
        XCTAssertEqual(Fmt.duration(minutes: 60), "1 小时")
        XCTAssertEqual(Fmt.duration(minutes: 90), "1 小时 30 分")
        XCTAssertEqual(Fmt.money(2877.5), "$2,877.50")
        XCTAssertEqual(Fmt.money(-12, signed: true), "−$12.00")
        XCTAssertEqual(Fmt.money(12, signed: true), "+$12.00")
        XCTAssertEqual(Fmt.percent(7.8, signed: true), "+7.80%")
        XCTAssertEqual(Fmt.daysLeft(41), "还剩 41 天")
        XCTAssertEqual(Fmt.daysLeft(-3), "已过期 3 天")
    }

    func testRepeatRuleRoundTrip() {
        let r = RepeatRule(rrule: "FREQ=WEEKLY;BYDAY=MO,WE")
        XCTAssertEqual(r.frequency, .weekly)
        XCTAssertEqual(r.weekdays, [2, 4])
        XCTAssertEqual(r.label, "每周一、三")
        XCTAssertEqual(r.rrule, "FREQ=WEEKLY;BYDAY=MO,WE")
        XCTAssertEqual(RepeatRule(rrule: "").label, "永不")
        XCTAssertEqual(RepeatRule(rrule: "FREQ=MONTHLY").rrule, "FREQ=MONTHLY")
    }

    func testReminderLeadOfATask() {
        var t = Noted_V1_Task()
        t.dueTime = .init(date: now)
        XCTAssertEqual(t.reminderLead, .none)
        t.setReminder(.min30)
        XCTAssertEqual(t.reminderLead, .min30)
        XCTAssertTrue(t.hasClockTime)
        t.dueTime = .init(date: now.startOfDay)
        XCTAssertFalse(t.hasClockTime, "midnight means a date-only task")
    }

    func testOverdue() {
        var t = Noted_V1_Task()
        t.dueTime = .init(date: now.adding(days: -1).startOfDay)
        XCTAssertTrue(t.isOverdue(now: now))
        t.dueTime = .init(date: now.startOfDay)
        XCTAssertFalse(t.isOverdue(now: now), "a date-only task due today is not late yet")
        t.dueTime = .init(date: now.at(hour: 10))
        XCTAssertTrue(t.isOverdue(now: now))
        t.completed = true
        XCTAssertFalse(t.isOverdue(now: now))
    }

    func testInitials() {
        XCTAssertEqual(Avatar.initials("Liang Li"), "LL")
        XCTAssertEqual(Avatar.initials("李亮"), "李")
        XCTAssertEqual(Avatar.initials(""), "N")
    }

    // MARK: other languages

    /// ICU separates "9:05" from "AM" with a narrow no-break space; the tests read it as a space.
    private func plain(_ s: String) -> String {
        s.replacingOccurrences(of: "\u{202F}", with: " ").replacingOccurrences(of: "\u{2009}", with: " ").replacingOccurrences(of: "\u{00A0}", with: " ")
    }

    func testEnglish() {
        let en = Locale(identifier: "en_US")
        XCTAssertEqual(Fmt.md(now, locale: en), "Oct 10")
        XCTAssertEqual(Fmt.mdw(now, locale: en), "Sat, Oct 10")
        XCTAssertEqual(Fmt.weekday(now, locale: en), "Sat")
        XCTAssertEqual(Fmt.weekdayShort(now, locale: en), "S")
        XCTAssertEqual(Fmt.weekdayChar(2, locale: en), "M")
        XCTAssertEqual(Fmt.weekdayName(2, locale: en), "Mon")
        XCTAssertEqual(Fmt.weekdayList([2, 4], locale: en), "Mon, Wed")
        XCTAssertEqual(Fmt.ym(now, locale: en), "October 2026")
        XCTAssertEqual(Fmt.month(now, locale: en), "October")
        XCTAssertEqual(plain(Fmt.hm(now.at(hour: 9, minute: 5), locale: en)), "9:05 AM")
        XCTAssertEqual(plain(Fmt.hmRange(now.at(hour: 9, minute: 5), now.at(hour: 10, minute: 35), locale: en)), "9:05 – 10:35 AM")
        XCTAssertEqual(plain(Fmt.mdRange(now, now.adding(days: 3), locale: en)), "Oct 10 – 13")
        XCTAssertEqual(Fmt.day(now.adding(days: 8), now: now, locale: en), "Oct 18")
        let monday = now.adding(days: -5)
        XCTAssertEqual(Fmt.day(monday.adding(days: 3), now: monday, locale: en), "Thu")
        XCTAssertEqual(Fmt.stamp(now.adding(days: -3), now: now, locale: en), "Wed")
        XCTAssertEqual(Fmt.stamp(now.adding(days: -9), now: now, locale: en), "Oct 1")
        XCTAssertEqual(Fmt.duration(minutes: 30, locale: en), "30 min")
        XCTAssertEqual(Fmt.duration(minutes: 60, locale: en), "1 hr")
        XCTAssertEqual(Fmt.duration(minutes: 90, locale: en), "1 hr, 30 min")
        XCTAssertEqual(Fmt.number(3, locale: en), "3")
        XCTAssertEqual(Fmt.number(2.5, locale: en), "2.5")
        XCTAssertEqual(Fmt.number(1400, locale: en), "1400")
    }

    func testGerman() {
        let de = Locale(identifier: "de_DE")
        XCTAssertEqual(Fmt.md(now, locale: de), "10. Okt.")
        XCTAssertEqual(Fmt.mdw(now, locale: de), "Sa. 10. Okt.")
        XCTAssertEqual(Fmt.weekday(now, locale: de), "Sa.")
        XCTAssertEqual(Fmt.weekdayChar(2, locale: de), "M")
        XCTAssertEqual(Fmt.weekdayList([2, 4], locale: de), "Mo. und Mi.")
        XCTAssertEqual(Fmt.ym(now, locale: de), "Oktober 2026")
        XCTAssertEqual(Fmt.month(now, locale: de), "Oktober")
        XCTAssertEqual(Fmt.hm(now.at(hour: 9, minute: 5), locale: de), "09:05")
        XCTAssertEqual(Fmt.stamp(now.adding(days: -9), now: now, locale: de), "1. Okt.")
        XCTAssertEqual(Fmt.duration(minutes: 30, locale: de), "30 Min.")
        XCTAssertEqual(Fmt.duration(minutes: 90, locale: de), "1 Std., 30 Min.")
        XCTAssertEqual(Fmt.number(2.5, locale: de), "2,5")
    }

    func testJapanese() {
        let ja = Locale(identifier: "ja_JP")
        XCTAssertEqual(Fmt.md(now, locale: ja), "10月10日")
        XCTAssertEqual(Fmt.mdw(now, locale: ja), "10月10日(土)")
        XCTAssertEqual(Fmt.weekday(now, locale: ja), "土")
        XCTAssertEqual(Fmt.weekdayShort(now, locale: ja), "土")
        XCTAssertEqual(Fmt.ym(now, locale: ja), "2026年10月")
        XCTAssertEqual(Fmt.month(now, locale: ja), "10月")
        XCTAssertEqual(Fmt.hm(now.at(hour: 9, minute: 5), locale: ja), "9:05")
        XCTAssertEqual(plain(Fmt.duration(minutes: 90, locale: ja)), "1時間 30分")
        XCTAssertEqual(Fmt.number(2.5, locale: ja), "2.5")
    }

    func testChineseIsTheDefaultAndUnchanged() {
        let zh = Locale(identifier: "zh_CN")
        XCTAssertEqual(Fmt.hm(now.at(hour: 9, minute: 5), locale: zh), "09:05")
        XCTAssertEqual(Fmt.hmRange(now.at(hour: 9), now.at(hour: 10, minute: 30), locale: zh), "09:00–10:30")
        XCTAssertEqual(Fmt.mdRange(now, now.adding(days: 3), locale: zh), "10月10日–13日")
        XCTAssertEqual(Fmt.mdRange(now, now.adding(days: 25), locale: zh), "10月10日–11月4日")
        XCTAssertEqual(Fmt.weekdayName(1, locale: zh), "周日")
        XCTAssertEqual(Fmt.weekdayList([2, 4], locale: zh), "一、三")
        XCTAssertEqual(Fmt.ym(now, locale: zh), "2026年10月")
        XCTAssertEqual(Fmt.month(now, locale: zh), "10月")
        XCTAssertEqual(Fmt.number(2.5, locale: zh), "2.5")
    }
}
