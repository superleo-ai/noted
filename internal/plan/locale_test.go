package plan

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestParseLocale(t *testing.T) {
	for tag, want := range map[string]Locale{
		"zh": ZH, "zh-Hans": ZH, "zh-Hans-CN": ZH, "zh-Hant": ZH, "zh-TW": ZH, "zh-HK": ZH, "zh_CN": ZH,
		"en": EN, "en-GB": EN, "EN-us": EN, "de-DE": DE, "de": DE, "fr": FR, "fr-CA": FR, "it": IT, "it-IT": IT,
		"es-MX": ES, "es-419": ES, "ja": JA, "ja-JP": JA, "ko-KR": KO, " ko ": KO,
	} {
		if got, ok := ParseLocale(tag); !ok || got != want {
			t.Errorf("ParseLocale(%q) = %q, %v; want %q", tag, got, ok, want)
		}
	}
	for _, tag := range []string{"", "pt-BR", "ru", "nl-NL", "x", "english", "-de"} {
		if got, ok := ParseLocale(tag); ok {
			t.Errorf("ParseLocale(%q) = %q; want unsupported", tag, got)
		}
	}
}

func TestLocaleFromFallsBack(t *testing.T) {
	ctx := context.Background()
	if got := LocaleFrom(ctx, EN); got != EN {
		t.Errorf("no request locale: got %q, want the configured en", got)
	}
	if got := LocaleFrom(ctx, ""); got != ZH {
		t.Errorf("nothing configured: got %q, want zh", got)
	}
	if got := LocaleFrom(WithLocale(ctx, DE), EN); got != DE {
		t.Errorf("request locale: got %q, want de", got)
	}
	if got := LocaleFrom(WithLocale(ctx, "pt"), EN); got != EN {
		t.Errorf("unsupported request locale: got %q, want the configured en", got)
	}
	if _, ok := RequestedLocale(ctx); ok {
		t.Error("a request that named no language reports one")
	}
	if l, ok := RequestedLocale(WithLocale(ctx, KO)); !ok || l != KO {
		t.Errorf("RequestedLocale = %q, %v", l, ok)
	}
}

var verb = regexp.MustCompile(`%(\[\d+\])?[a-zA-Z]`)

// Every sentence exists in every language, and takes the same arguments in
// the same order as the English one.
func TestTextsCoverEveryLocale(t *testing.T) {
	if len(Locales) != 8 {
		t.Fatalf("want 8 locales, have %d", len(Locales))
	}
	kinds := func(s string) string {
		vs := verb.FindAllString(strings.ReplaceAll(s, "%%", ""), -1)
		for i, v := range vs {
			if v == "%q" {
				vs[i] = "%s" // a quoted title is still the title
			}
		}
		return strings.Join(vs, " ")
	}
	for key, m := range texts {
		for _, l := range Locales {
			s, ok := m[l]
			if !ok || strings.TrimSpace(s) == "" {
				t.Errorf("%s: no %s text", key, l)
				continue
			}
			if got, want := kinds(s), kinds(m[EN]); got != want {
				t.Errorf("%s: %s takes [%s], en takes [%s]", key, l, got, want)
			}
			if strings.Count(s, "{") != strings.Count(s, "}") || strings.Count(s, "{") != strings.Count(s, "|") {
				t.Errorf("%s: %s has a malformed {one|many}: %q", key, l, s)
			}
		}
		if len(m) != len(Locales) {
			t.Errorf("%s: %d texts for %d locales", key, len(m), len(Locales))
		}
	}
	for _, l := range Locales {
		if l.LanguageName() == "" || !l.supported() {
			t.Errorf("%s has no language name", l)
		}
		if _, ok := timesWord[l]; !ok {
			t.Errorf("%s has no word for times", l)
		}
	}
}

func TestTextsKeepChineseAndEnglish(t *testing.T) {
	if got := ZH.t("overdue.title", "交房租", 3); got != "「交房租」已逾期 3 天" {
		t.Error(got)
	}
	if got := EN.t("overdue.title", "Pay rent", 3); got != `"Pay rent" is 3 days overdue` {
		t.Error(got)
	}
	if got := Locale("xx").t("plan.start"); got != "Start date" {
		t.Errorf("an unknown locale reads as English, got %q", got)
	}
}

func TestTextsQuoteAndCountByLanguage(t *testing.T) {
	for _, c := range []struct {
		l         Locale
		title     string
		one, many string
	}{
		{DE, "Miete", "„Miete“ ist seit 1 Tag überfällig", "„Miete“ ist seit 3 Tagen überfällig"},
		{FR, "Loyer", "« Loyer » est en retard de 1 jour", "« Loyer » est en retard de 3 jours"},
		{IT, "Affitto", "«Affitto» è in ritardo di 1 giorno", "«Affitto» è in ritardo di 3 giorni"},
		{ES, "Alquiler", "«Alquiler» lleva 1 día de retraso", "«Alquiler» lleva 3 días de retraso"},
		{JA, "家賃", "「家賃」は期限を1日過ぎています", "「家賃」は期限を3日過ぎています"},
		{KO, "월세", "“월세” 기한이 1일 지났습니다", "“월세” 기한이 3일 지났습니다"},
	} {
		if got := c.l.t("overdue.title", c.title, 1); got != c.one {
			t.Errorf("%s: got %q, want %q", c.l, got, c.one)
		}
		if got := c.l.t("overdue.title", c.title, 3); got != c.many {
			t.Errorf("%s: got %q, want %q", c.l, got, c.many)
		}
	}
	if got := FR.t("plan.titleNP", 0); got != "Créer 0 tâche" {
		t.Errorf("French counts zero as one: %q", got)
	}
}

func TestWhenByLanguage(t *testing.T) {
	at := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC) // a Saturday
	for l, want := range map[Locale]string{
		ZH: "10月10日 周六 09:00", EN: "Oct 10 Sat 09:00", DE: "Sa. 10. Okt. 09:00", FR: "sam. 10 oct. 09:00",
		IT: "sab 10 ott 09:00", ES: "sáb 10 oct 09:00", JA: "10月10日(土) 09:00", KO: "10월 10일 (토) 09:00",
	} {
		if got := l.when(at); got != want {
			t.Errorf("%s: got %q, want %q", l, got, want)
		}
	}
	if got := DE.span(at, at.Add(90*time.Minute)); got != "Sa. 10. Okt. 09:00–10:30" {
		t.Error(got)
	}
	for l, want := range map[Locale]string{ZH: "2次", EN: "2times", DE: "2 Mal", FR: "2 fois", IT: "2 volte", ES: "2 veces", JA: "2回", KO: "2회"} {
		if got := l.amount(2, "times"); got != want {
			t.Errorf("%s: amount = %q, want %q", l, got, want)
		}
	}
	if got := DE.amount(20, "km"); got != "20 km" {
		t.Error(got)
	}
}
