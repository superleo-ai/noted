package plan

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Locale chooses the language of the sentences the server writes itself:
// proposals, the labels on what the assistant stages, messages for the user.
type Locale string

const (
	ZH Locale = "zh" // Simplified Chinese
	EN Locale = "en"
	DE Locale = "de"
	FR Locale = "fr"
	IT Locale = "it"
	ES Locale = "es"
	JA Locale = "ja"
	KO Locale = "ko"
)

// Locales are the languages every text exists in.
var Locales = []Locale{ZH, EN, DE, FR, IT, ES, JA, KO}

// LangHeader is the request metadata a client names its language in, as a
// BCP 47 tag such as "de-DE" or "zh-Hans-CN".
const LangHeader = "x-noted-lang"

// ParseLocale maps a BCP 47 language tag ("de", "en-GB", "zh-Hans-CN",
// "pt_BR") to a supported locale by its primary language subtag. Every kind
// of Chinese, Traditional included, is zh for now.
func ParseLocale(tag string) (Locale, bool) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(tag, "-_"); i >= 0 {
		tag = tag[:i]
	}
	for _, l := range Locales {
		if string(l) == tag {
			return l, true
		}
	}
	return "", false
}

func (l Locale) supported() bool {
	_, ok := languageNames[l]
	return ok
}

var languageNames = map[Locale]string{
	ZH: "Simplified Chinese", EN: "English", DE: "German", FR: "French",
	IT: "Italian", ES: "Spanish", JA: "Japanese", KO: "Korean",
}

// LanguageName is the locale's language in English, for prompts: "German".
func (l Locale) LanguageName() string {
	if n, ok := languageNames[l]; ok {
		return n
	}
	return languageNames[ZH]
}

type localeKey struct{}

// WithLocale records the language one request asked for.
func WithLocale(ctx context.Context, l Locale) context.Context {
	return context.WithValue(ctx, localeKey{}, l)
}

// RequestedLocale is the language this request asked for, if it named one
// the server has.
func RequestedLocale(ctx context.Context) (Locale, bool) {
	l, ok := ctx.Value(localeKey{}).(Locale)
	return l, ok && l.supported()
}

// LocaleFrom is the language of this request: the one it asked for, else
// fallback (the server's configured language), else Chinese.
func LocaleFrom(ctx context.Context, fallback Locale) Locale {
	if l, ok := RequestedLocale(ctx); ok {
		return l
	}
	if fallback.supported() {
		return fallback
	}
	return ZH
}

// texts holds every sentence in every locale. "{one|many}" in a sentence is
// chosen by the first whole number among its arguments.
var texts = map[string]map[Locale]string{
	"goal.title": {
		ZH: "%s还差 %s,%s 有空档",
		EN: "%s is %s short; %s is free",
		DE: "%s: noch %s offen – %s ist frei",
		FR: "%s : il manque %s ; %s est libre",
		IT: "%s: mancano %s; %s è libero",
		ES: "%s: faltan %s; %s está libre",
		JA: "%sはあと%s、%sが空いています",
		KO: "%s: %s 남음, %s 비어 있음",
	},
	"goal.reason": {
		ZH: "这个周期已过去一部分,进度落在节奏后面。",
		EN: "This period is partly gone and progress is behind pace.",
		DE: "Der Zeitraum läuft schon und der Fortschritt liegt hinter dem Plan.",
		FR: "La période est déjà entamée et la progression est en retard.",
		IT: "Il periodo è già in corso e i progressi sono in ritardo.",
		ES: "El periodo ya va avanzado y el progreso va con retraso.",
		JA: "期間の一部が過ぎ、進み具合がペースより遅れています。",
		KO: "기간이 일부 지났고 진행이 계획보다 늦어지고 있습니다.",
	},
	"goal.op": {
		ZH: "加入日历:%s %s",
		EN: "Add to calendar: %s %s",
		DE: "Im Kalender eintragen: %s %s",
		FR: "Ajouter au calendrier : %s %s",
		IT: "Aggiungi al calendario: %s %s",
		ES: "Añadir al calendario: %s %s",
		JA: "カレンダーに追加：%s %s",
		KO: "캘린더에 추가: %s %s",
	},
	"dates.title": {
		ZH: "「%s」有 %d 项待办没有日期",
		EN: "%q has %d tasks with no due date",
		DE: "„%s“ hat %d {Aufgabe|Aufgaben} ohne Fälligkeitsdatum",
		FR: "« %s » a %d {tâche|tâches} sans échéance",
		IT: "«%s» ha %d attività senza scadenza",
		ES: "«%s» tiene %d {tarea|tareas} sin fecha",
		JA: "「%s」に期限のないタスクが%d件あります",
		KO: "“%s”에 기한 없는 할 일이 %d개 있습니다",
	},
	"dates.reason": {
		ZH: "项目还有 %d 天;建议提前完成,留出余量。",
		EN: "The project has %d days left; finishing early leaves slack.",
		DE: "Das Projekt hat noch %d {Tag|Tage}; früh fertig zu sein lässt Puffer.",
		FR: "Il reste %d {jour|jours} au projet ; finir en avance laisse de la marge.",
		IT: "Al progetto {manca|mancano} %d {giorno|giorni}; finire prima lascia margine.",
		ES: "Al proyecto le {queda|quedan} %d {día|días}; terminar antes deja margen.",
		JA: "プロジェクトの残りは%d日です。早めに終えると余裕ができます。",
		KO: "프로젝트가 %d일 남았습니다. 일찍 끝내면 여유가 생깁니다.",
	},
	"dates.op": {
		ZH: "「%s」设为 %s",
		EN: "Set %q to %s",
		DE: "„%s“ auf %s legen",
		FR: "Fixer « %s » : %s",
		IT: "Imposta «%s»: %s",
		ES: "Fijar «%s»: %s",
		JA: "「%s」を%sに設定",
		KO: "“%s” 기한: %s",
	},
	"conflict.title": {
		ZH: "「%s」和「%s」时间重叠",
		EN: "%q overlaps %q",
		DE: "„%s“ überschneidet sich mit „%s“",
		FR: "« %s » chevauche « %s »",
		IT: "«%s» si sovrappone a «%s»",
		ES: "«%s» se solapa con «%s»",
		JA: "「%s」と「%s」の時間が重なっています",
		KO: "“%s”, “%s” 일정이 겹칩니다",
	},
	"conflict.op": {
		ZH: "把「%s」移到 %s",
		EN: "Move %q to %s",
		DE: "„%s“ auf %s verschieben",
		FR: "Déplacer « %s » : %s",
		IT: "Sposta «%s»: %s",
		ES: "Mover «%s»: %s",
		JA: "「%s」を%sに移動",
		KO: "“%s” 이동: %s",
	},
	"overdue.title": {
		ZH: "「%s」已逾期 %d 天",
		EN: "%q is %d days overdue",
		DE: "„%s“ ist seit %d {Tag|Tagen} überfällig",
		FR: "« %s » est en retard de %d {jour|jours}",
		IT: "«%s» è in ritardo di %d {giorno|giorni}",
		ES: "«%s» lleva %d {día|días} de retraso",
		JA: "「%s」は期限を%d日過ぎています",
		KO: "“%s” 기한이 %d일 지났습니다",
	},
	"overdue.op": {
		ZH: "改到 %s",
		EN: "Move to %s",
		DE: "Verschieben auf %s",
		FR: "Reporter : %s",
		IT: "Sposta: %s",
		ES: "Mover: %s",
		JA: "%sに変更",
		KO: "변경: %s",
	},
	"sched.title": {
		ZH: "把 %d 项待办排进空档",
		EN: "Schedule %d tasks into free time",
		DE: "%d {Aufgabe|Aufgaben} in freie Zeiten einplanen",
		FR: "Planifier %d {tâche|tâches} sur du temps libre",
		IT: "Pianifica %d attività nel tempo libero",
		ES: "Programar %d {tarea|tareas} en huecos libres",
		JA: "%d件のタスクを空き時間に入れる",
		KO: "할 일 %d개를 빈 시간에 배치",
	},
	"sched.op": {
		ZH: "「%s」%s",
		EN: "%q %s",
		DE: "„%s“ %s",
		FR: "« %s » %s",
		IT: "«%s» %s",
		ES: "«%s» %s",
		JA: "「%s」%s",
		KO: "“%s” %s",
	},
	"sched.none": {
		ZH: "接下来几天没有足够的空档",
		EN: "There is not enough free time in the next few days",
		DE: "In den nächsten Tagen ist nicht genug freie Zeit",
		FR: "Pas assez de temps libre dans les prochains jours",
		IT: "Non c'è abbastanza tempo libero nei prossimi giorni",
		ES: "No hay suficiente tiempo libre en los próximos días",
		JA: "今後数日は十分な空き時間がありません",
		KO: "앞으로 며칠간 빈 시간이 충분하지 않습니다",
	},
	"week.title": {
		ZH: "下周建议",
		EN: "Next week",
		DE: "Nächste Woche",
		FR: "Semaine prochaine",
		IT: "Prossima settimana",
		ES: "Próxima semana",
		JA: "来週の提案",
		KO: "다음 주 제안",
	},
	"week.carry": {
		ZH: "顺延「%s」到下周一",
		EN: "Carry %q to Monday",
		DE: "„%s“ auf Montag verschieben",
		FR: "Reporter « %s » à lundi",
		IT: "Sposta «%s» a lunedì",
		ES: "Pasar «%s» al lunes",
		JA: "「%s」を来週月曜に繰り越す",
		KO: "“%s” 다음 주 월요일로 미루기",
	},
	"plan.title": {
		ZH: "拟创建「%s」和 %d 项待办",
		EN: "Create %q with %d tasks",
		DE: "„%s“ mit %d {Aufgabe|Aufgaben} anlegen",
		FR: "Créer « %s » avec %d {tâche|tâches}",
		IT: "Crea «%s» con %d attività",
		ES: "Crear «%s» con %d {tarea|tareas}",
		JA: "「%s」とタスク%d件を作成",
		KO: "“%s” 및 할 일 %d개 만들기",
	},
	"plan.titleNP": {
		ZH: "拟创建 %d 项待办",
		EN: "Create %d tasks",
		DE: "%d {Aufgabe|Aufgaben} anlegen",
		FR: "Créer %d {tâche|tâches}",
		IT: "Crea %d attività",
		ES: "Crear %d {tarea|tareas}",
		JA: "タスク%d件を作成",
		KO: "할 일 %d개 만들기",
	},
	"plan.start": {
		ZH: "开始日期",
		EN: "Start date",
		DE: "Startdatum",
		FR: "Date de début",
		IT: "Data di inizio",
		ES: "Fecha de inicio",
		JA: "開始日",
		KO: "시작일",
	},
	"plan.reason": {
		ZH: "按你说的拆出来的,日期是建议,可以改。",
		EN: "Broken down from what you said; the dates are suggestions.",
		DE: "Aus der Beschreibung abgeleitet; die Termine sind Vorschläge.",
		FR: "Établi à partir de la demande ; les dates sont des suggestions.",
		IT: "Ricavato dalla richiesta; le date sono suggerimenti.",
		ES: "Elaborado a partir de la petición; las fechas son sugerencias.",
		JA: "入力内容から分解しました。日付は提案なので変更できます。",
		KO: "입력한 내용을 바탕으로 나눴습니다. 날짜는 제안이며 바꿀 수 있습니다.",
	},
	"plan.rel": {
		ZH: "开始前 %d 天",
		EN: "%d days before the start",
		DE: "%d {Tag|Tage} vor dem Start",
		FR: "%d {jour|jours} avant le début",
		IT: "%d {giorno|giorni} prima dell'inizio",
		ES: "%d {día|días} antes del inicio",
		JA: "開始の%d日前",
		KO: "시작 %d일 전",
	},
	"extract.title": {
		ZH: "笔记里有 %d 件事",
		EN: "%d things in this note",
		DE: "%d {Aufgabe|Aufgaben} in dieser Notiz",
		FR: "%d {tâche|tâches} dans cette note",
		IT: "%d cose da fare in questa nota",
		ES: "%d {tarea|tareas} en esta nota",
		JA: "このノートにやることが%d件",
		KO: "이 노트에 할 일 %d개",
	},
	"extract.op": {
		ZH: "加入待办:%s",
		EN: "Add task: %s",
		DE: "Aufgabe hinzufügen: %s",
		FR: "Ajouter la tâche : %s",
		IT: "Aggiungi attività: %s",
		ES: "Añadir tarea: %s",
		JA: "タスクに追加：%s",
		KO: "할 일 추가: %s",
	},
	"ask.title": {
		ZH: "助手准备做 %d 项改动",
		EN: "The assistant would make %d changes",
		DE: "Der Assistent möchte %d {Änderung|Änderungen} vornehmen",
		FR: "L'assistant propose %d {modification|modifications}",
		IT: "L'assistente propone %d {modifica|modifiche}",
		ES: "El asistente propone %d {cambio|cambios}",
		JA: "アシスタントが%d件の変更を準備しました",
		KO: "어시스턴트가 변경 %d건을 준비했습니다",
	},
	"behav.goal": {
		ZH: "%s %s/%s %s",
		EN: "%s %s/%s %s",
		DE: "%s %s/%s %s",
		FR: "%s %s/%s %s",
		IT: "%s %s/%s %s",
		ES: "%s %s/%s %s",
		JA: "%s %s/%s %s",
		KO: "%s %s/%s %s",
	},
	"behav.idle": {
		ZH: "「%s」本周没有时间、打卡或任务",
		EN: "Nothing went into %q this week",
		DE: "Keine Aktivität für „%s“ in dieser Woche",
		FR: "Aucune activité pour « %s » cette semaine",
		IT: "Nessuna attività per «%s» questa settimana",
		ES: "Ninguna actividad para «%s» esta semana",
		JA: "今週「%s」には時間・チェックイン・タスクの記録がありません",
		KO: "이번 주 “%s”에 기록된 시간, 체크인, 할 일이 없습니다",
	},
	"behav.unlinked": {
		ZH: "未关联目标的时间:%s %s",
		EN: "Time linked to no goal: %s %s",
		DE: "Zeit ohne Zielbezug: %s %s",
		FR: "Temps lié à aucun objectif : %s %s",
		IT: "Tempo non collegato a obiettivi: %s %s",
		ES: "Tiempo sin objetivo asociado: %s %s",
		JA: "目標に紐づいていない時間：%s %s",
		KO: "목표와 연결되지 않은 시간: %s %s",
	},
	"week.reason": {
		ZH: "本周没做完的事和没达标的目标。",
		EN: "What was left undone this week and the goals that fell short.",
		DE: "Was diese Woche liegen blieb und welche Ziele nicht erreicht wurden.",
		FR: "Ce qui n'a pas été fait cette semaine et les objectifs non atteints.",
		IT: "Ciò che è rimasto da fare questa settimana e gli obiettivi non raggiunti.",
		ES: "Lo que quedó pendiente esta semana y los objetivos no alcanzados.",
		JA: "今週終わらなかったことと、未達の目標です。",
		KO: "이번 주에 끝내지 못한 일과 달성하지 못한 목표입니다.",
	},

	"stage.note": {
		ZH: "新建笔记:%s",
		EN: "New note: %s",
		DE: "Neue Notiz: %s",
		FR: "Nouvelle note : %s",
		IT: "Nuova nota: %s",
		ES: "Nueva nota: %s",
		JA: "ノートを作成：%s",
		KO: "새 노트: %s",
	},
	"stage.event": {
		ZH: "新建日程:%s %s",
		EN: "New event: %s %s",
		DE: "Neuer Termin: %s %s",
		FR: "Nouvel événement : %s %s",
		IT: "Nuovo evento: %s %s",
		ES: "Nuevo evento: %s %s",
		JA: "予定を作成：%s %s",
		KO: "새 일정: %s %s",
	},
	"stage.resched": {
		ZH: "改期:%s → %s",
		EN: "Reschedule: %s → %s",
		DE: "Verschieben: %s → %s",
		FR: "Déplacer : %s → %s",
		IT: "Sposta: %s → %s",
		ES: "Mover: %s → %s",
		JA: "日時を変更：%s → %s",
		KO: "일정 변경: %s → %s",
	},
	"stage.task": {
		ZH: "新建待办:%s",
		EN: "New task: %s",
		DE: "Neue Aufgabe: %s",
		FR: "Nouvelle tâche : %s",
		IT: "Nuova attività: %s",
		ES: "Nueva tarea: %s",
		JA: "タスクを作成：%s",
		KO: "새 할 일: %s",
	},
	"stage.remind": {
		ZH: " · 提醒 %s",
		EN: " · remind %s",
		DE: " · Erinnerung %s",
		FR: " · rappel %s",
		IT: " · promemoria %s",
		ES: " · aviso %s",
		JA: " · リマインド %s",
		KO: " · 알림 %s",
	},
	"stage.done": {
		ZH: "完成待办:%s",
		EN: "Complete task: %s",
		DE: "Aufgabe erledigen: %s",
		FR: "Terminer la tâche : %s",
		IT: "Completa attività: %s",
		ES: "Completar tarea: %s",
		JA: "タスクを完了：%s",
		KO: "할 일 완료: %s",
	},
	"stage.project": {
		ZH: "新建项目:%s",
		EN: "New project: %s",
		DE: "Neues Projekt: %s",
		FR: "Nouveau projet : %s",
		IT: "Nuovo progetto: %s",
		ES: "Nuevo proyecto: %s",
		JA: "プロジェクトを作成：%s",
		KO: "새 프로젝트: %s",
	},
	"stage.checkin": {
		ZH: "打卡:%s",
		EN: "Check in: %s",
		DE: "Check-in: %s",
		FR: "Pointage : %s",
		IT: "Check-in: %s",
		ES: "Registro: %s",
		JA: "チェックイン：%s",
		KO: "체크인: %s",
	},
	"stage.time": {
		ZH: "时间记录:%s %d 分钟",
		EN: "Log time: %s %d min",
		DE: "Zeit erfassen: %s %d Min.",
		FR: "Temps passé : %s %d min",
		IT: "Registra tempo: %s %d min",
		ES: "Registrar tiempo: %s %d min",
		JA: "時間を記録：%s %d分",
		KO: "시간 기록: %s %d분",
	},

	"err.notPro": {
		ZH: "AI 是 Noted Pro 的功能",
		EN: "AI is part of Noted Pro",
		DE: "KI ist Teil von Noted Pro",
		FR: "L'IA fait partie de Noted Pro",
		IT: "L'IA fa parte di Noted Pro",
		ES: "La IA forma parte de Noted Pro",
		JA: "AI は Noted Pro の機能です",
		KO: "AI는 Noted Pro 기능입니다",
	},
	"err.overLimit": {
		ZH: "今天的 AI 次数用完了，明天再来",
		EN: "Today's AI limit is used up; come back tomorrow",
		DE: "Das heutige KI-Kontingent ist aufgebraucht; morgen geht es weiter",
		FR: "Le quota d'IA du jour est épuisé ; revenez demain",
		IT: "Il limite IA di oggi è esaurito; riprova domani",
		ES: "El límite de IA de hoy se ha agotado; vuelve mañana",
		JA: "今日の AI 利用回数を使い切りました。明日またご利用ください",
		KO: "오늘의 AI 사용 횟수를 모두 썼습니다. 내일 다시 이용해 주세요",
	},
	"err.purchaseTaken": {
		ZH: "这笔购买已绑定到另一个 Noted 账号",
		EN: "This purchase is already linked to another Noted account",
		DE: "Dieser Kauf ist bereits mit einem anderen Noted-Konto verknüpft",
		FR: "Cet achat est déjà associé à un autre compte Noted",
		IT: "Questo acquisto è già associato a un altro account Noted",
		ES: "Esta compra ya está vinculada a otra cuenta de Noted",
		JA: "この購入は別の Noted アカウントに紐づけられています",
		KO: "이 구매는 이미 다른 Noted 계정에 연결되어 있습니다",
	},
	"err.ownModelNotPro": {
		ZH: "自带模型 Key 是 Noted Pro 的功能",
		EN: "Using your own model key is part of Noted Pro",
		DE: "Ein eigener Modell-Key ist Teil von Noted Pro",
		FR: "Utiliser sa propre clé de modèle fait partie de Noted Pro",
		IT: "Usare una propria chiave del modello fa parte di Noted Pro",
		ES: "Usar una clave de modelo propia forma parte de Noted Pro",
		JA: "自分のモデルキーの利用は Noted Pro の機能です",
		KO: "자체 모델 키 사용은 Noted Pro 기능입니다",
	},
	"err.ownModelUnsupported": {
		ZH: "这台服务器不支持自带模型 Key",
		EN: "This server does not support your own model key",
		DE: "Dieser Server unterstützt keinen eigenen Modell-Key",
		FR: "Ce serveur ne prend pas en charge les clés de modèle personnelles",
		IT: "Questo server non supporta chiavi del modello personali",
		ES: "Este servidor no admite claves de modelo propias",
		JA: "このサーバーは自分のモデルキーに対応していません",
		KO: "이 서버는 자체 모델 키를 지원하지 않습니다",
	},
	"err.ownModelRequired": {
		ZH: "请先在「设置 → 自带模型 Key」填入你自己的 API Key 后使用 AI 功能",
		EN: "Add your own API key in Settings → Own Model Key to use AI",
		DE: "Hinterlege zuerst deinen eigenen API-Key unter Einstellungen → Eigener Modell-Key",
		FR: "Ajoutez votre propre clé API dans Réglages → Clé de modèle personnelle pour utiliser l'IA",
		IT: "Aggiungi la tua chiave API in Impostazioni → Chiave del modello personale per usare l'IA",
		ES: "Añade tu propia clave de API en Ajustes → Clave de modelo propia para usar la IA",
		JA: "AI を使うには「設定 → 自分のモデルキー」で自分の API キーを設定してください",
		KO: "AI를 사용하려면 설정 → 자체 모델 키에서 본인 API 키를 먼저 등록하세요",
	},
	"err.modelName": {
		ZH: "请填写模型名",
		EN: "Enter the model name",
		DE: "Bitte den Modellnamen eingeben",
		FR: "Indiquez le nom du modèle",
		IT: "Inserisci il nome del modello",
		ES: "Introduce el nombre del modelo",
		JA: "モデル名を入力してください",
		KO: "모델 이름을 입력하세요",
	},
	"err.apiKey": {
		ZH: "请填写 API Key",
		EN: "Enter the API key",
		DE: "Bitte den API-Key eingeben",
		FR: "Indiquez la clé API",
		IT: "Inserisci la chiave API",
		ES: "Introduce la clave de API",
		JA: "API キーを入力してください",
		KO: "API 키를 입력하세요",
	},
	"err.apiKeyFormat": {
		ZH: "API Key 的格式不对",
		EN: "The API key is not in a valid format",
		DE: "Der API-Key hat ein ungültiges Format",
		FR: "Le format de la clé API n'est pas valide",
		IT: "Il formato della chiave API non è valido",
		ES: "El formato de la clave de API no es válido",
		JA: "API キーの形式が正しくありません",
		KO: "API 키 형식이 올바르지 않습니다",
	},
	"err.baseURL": {
		ZH: "接口地址要是 https:// 开头的完整地址，例如 https://api.openai.com/v1",
		EN: "The endpoint must be a full address starting with https://, for example https://api.openai.com/v1",
		DE: "Die Endpunkt-Adresse muss vollständig sein und mit https:// beginnen, z. B. https://api.openai.com/v1",
		FR: "L'adresse du point d'accès doit être complète et commencer par https://, par exemple https://api.openai.com/v1",
		IT: "L'indirizzo dell'endpoint deve essere completo e iniziare con https://, ad esempio https://api.openai.com/v1",
		ES: "La dirección del endpoint debe ser completa y empezar por https://, por ejemplo https://api.openai.com/v1",
		JA: "エンドポイントは https:// で始まる完全なアドレスにしてください（例：https://api.openai.com/v1）",
		KO: "엔드포인트는 https://로 시작하는 전체 주소여야 합니다(예: https://api.openai.com/v1)",
	},
	"err.baseURLLocal": {
		ZH: "接口地址不能是本机或内网地址",
		EN: "The endpoint cannot be a local or private network address",
		DE: "Die Endpunkt-Adresse darf keine lokale oder private Netzwerkadresse sein",
		FR: "L'adresse ne peut pas être locale ni sur un réseau privé",
		IT: "L'indirizzo non può essere locale o di una rete privata",
		ES: "La dirección no puede ser local ni de una red privada",
		JA: "ローカルまたはプライベートネットワークのアドレスは使えません",
		KO: "로컬 또는 사설 네트워크 주소는 사용할 수 없습니다",
	},
	"check.auth": {
		ZH: "API Key 无效或没有权限：服务商拒绝了这个 key",
		EN: "The API key is invalid or lacks permission: the provider rejected it",
		DE: "Der API-Key ist ungültig oder hat keine Berechtigung: Der Anbieter hat ihn abgelehnt",
		FR: "La clé API est invalide ou sans autorisation : le fournisseur l'a refusée",
		IT: "La chiave API non è valida o non ha i permessi: il provider l'ha rifiutata",
		ES: "La clave de API no es válida o no tiene permiso: el proveedor la ha rechazado",
		JA: "API キーが無効か権限がありません：プロバイダーに拒否されました",
		KO: "API 키가 잘못되었거나 권한이 없습니다. 제공업체가 키를 거부했습니다",
	},
	"check.quota": {
		ZH: "服务商说额度不足或请求太频繁，稍后再试或检查账户余额",
		EN: "The provider reports insufficient quota or too many requests; try again later or check the account balance",
		DE: "Der Anbieter meldet zu wenig Kontingent oder zu viele Anfragen; später erneut versuchen oder das Guthaben prüfen",
		FR: "Le fournisseur signale un quota insuffisant ou trop de requêtes ; réessayez plus tard ou vérifiez le solde du compte",
		IT: "Il provider segnala quota insufficiente o troppe richieste; riprova più tardi o controlla il saldo dell'account",
		ES: "El proveedor indica cuota insuficiente o demasiadas solicitudes; inténtalo más tarde o revisa el saldo de la cuenta",
		JA: "プロバイダーによると利用枠の不足かリクエスト過多です。しばらくして再試行するか、残高を確認してください",
		KO: "제공업체에서 한도 부족 또는 요청 과다라고 응답했습니다. 잠시 후 다시 시도하거나 계정 잔액을 확인하세요",
	},
	"check.notFound": {
		ZH: "接口地址或模型名不对：服务商找不到它",
		EN: "The endpoint or model name is wrong: the provider cannot find it",
		DE: "Endpunkt-Adresse oder Modellname stimmt nicht: Der Anbieter findet es nicht",
		FR: "L'adresse ou le nom du modèle est incorrect : le fournisseur ne le trouve pas",
		IT: "L'indirizzo o il nome del modello è errato: il provider non lo trova",
		ES: "La dirección o el nombre del modelo no es correcto: el proveedor no lo encuentra",
		JA: "エンドポイントまたはモデル名が正しくありません：プロバイダーで見つかりません",
		KO: "엔드포인트 또는 모델 이름이 올바르지 않습니다. 제공업체에서 찾을 수 없습니다",
	},
	"check.network": {
		ZH: "连不上这个接口地址，检查一下地址是否正确",
		EN: "Cannot reach this endpoint; check that the address is correct",
		DE: "Der Endpunkt ist nicht erreichbar; bitte die Adresse prüfen",
		FR: "Impossible de joindre cette adresse ; vérifiez qu'elle est correcte",
		IT: "Impossibile raggiungere questo indirizzo; controlla che sia corretto",
		ES: "No se puede conectar con esta dirección; comprueba que sea correcta",
		JA: "このエンドポイントに接続できません。アドレスが正しいか確認してください",
		KO: "이 엔드포인트에 연결할 수 없습니다. 주소가 올바른지 확인하세요",
	},
	"check.other": {
		ZH: "测试调用失败：这个接口没有正常回答，检查地址、模型名和 key",
		EN: "The test call failed: the endpoint did not answer properly; check the address, model name and key",
		DE: "Der Testaufruf ist fehlgeschlagen: Der Endpunkt hat nicht korrekt geantwortet; Adresse, Modellname und Key prüfen",
		FR: "L'appel de test a échoué : le point d'accès n'a pas répondu correctement ; vérifiez l'adresse, le nom du modèle et la clé",
		IT: "La chiamata di prova non è riuscita: l'endpoint non ha risposto correttamente; controlla indirizzo, nome del modello e chiave",
		ES: "La llamada de prueba ha fallado: el endpoint no respondió correctamente; revisa la dirección, el nombre del modelo y la clave",
		JA: "テスト呼び出しに失敗しました：エンドポイントから正常な応答がありません。アドレス、モデル名、キーを確認してください",
		KO: "테스트 호출에 실패했습니다. 엔드포인트가 정상적으로 응답하지 않았습니다. 주소, 모델 이름, 키를 확인하세요",
	},

	"name.token": {
		ZH: "AI 助手",
		EN: "AI assistant",
		DE: "KI-Assistent",
		FR: "Assistant IA",
		IT: "Assistente IA",
		ES: "Asistente de IA",
		JA: "AI アシスタント",
		KO: "AI 어시스턴트",
	},
	"name.emailLogin": {
		ZH: "邮箱登录",
		EN: "Email sign-in",
		DE: "E-Mail-Anmeldung",
		FR: "Connexion par e-mail",
		IT: "Accesso con email",
		ES: "Inicio de sesión con correo",
		JA: "メールでログイン",
		KO: "이메일 로그인",
	},
	"name.untitled": {
		ZH: "无标题",
		EN: "Untitled",
		DE: "Ohne Titel",
		FR: "Sans titre",
		IT: "Senza titolo",
		ES: "Sin título",
		JA: "無題",
		KO: "제목 없음",
	},
}

var pluralForm = regexp.MustCompile(`\{([^{}|]*)\|([^{}|]*)\}`)

// plural settles the "{one|many}" choices in a format by n.
func plural(l Locale, f string, a []any) string {
	if !strings.Contains(f, "{") {
		return f
	}
	one := false
	for _, v := range a {
		if n, ok := v.(int); ok {
			one = n == 1 || (l == FR && n == 0)
			break
		}
	}
	return pluralForm.ReplaceAllStringFunc(f, func(m string) string {
		parts := pluralForm.FindStringSubmatch(m)
		if one {
			return parts[1]
		}
		return parts[2]
	})
}

func (l Locale) t(key string, a ...any) string {
	m := texts[key]
	f, ok := m[l]
	if !ok {
		f = m[EN]
	}
	return fmt.Sprintf(plural(l, f, a), a...)
}

// Text is the sentence stored under key in this locale, with its arguments
// filled in. An unknown locale reads as English.
func (l Locale) Text(key string, a ...any) string { return l.t(key, a...) }

// Sunday first, like time.Weekday.
var weekdayNames = map[Locale][7]string{
	ZH: {"周日", "周一", "周二", "周三", "周四", "周五", "周六"},
	DE: {"So.", "Mo.", "Di.", "Mi.", "Do.", "Fr.", "Sa."},
	FR: {"dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."},
	IT: {"dom", "lun", "mar", "mer", "gio", "ven", "sab"},
	ES: {"dom", "lun", "mar", "mié", "jue", "vie", "sáb"},
	JA: {"日", "月", "火", "水", "木", "金", "土"},
	KO: {"일", "월", "화", "수", "목", "금", "토"},
}

var monthNames = map[Locale][12]string{
	DE: {"Jan.", "Feb.", "März", "Apr.", "Mai", "Juni", "Juli", "Aug.", "Sept.", "Okt.", "Nov.", "Dez."},
	FR: {"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
	IT: {"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"},
	ES: {"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sept", "oct", "nov", "dic"},
}

// when formats a moment for people: "10月10日 周六 09:00", "Oct 10 Sat 09:00",
// "Sa. 10. Okt. 09:00", "sam. 10 oct. 09:00", "10月10日(土) 09:00".
func (l Locale) when(t time.Time) string {
	wd, clock := weekdayNames[l][t.Weekday()], t.Format("15:04")
	month, day := int(t.Month()), t.Day()
	switch l {
	case ZH:
		return fmt.Sprintf("%d月%d日 %s %s", month, day, wd, clock)
	case JA:
		return fmt.Sprintf("%d月%d日(%s) %s", month, day, wd, clock)
	case KO:
		return fmt.Sprintf("%d월 %d일 (%s) %s", month, day, wd, clock)
	case DE:
		return fmt.Sprintf("%s %d. %s %s", wd, day, monthNames[l][month-1], clock)
	case FR, IT, ES:
		return fmt.Sprintf("%s %d %s %s", wd, day, monthNames[l][month-1], clock)
	}
	return t.Format("Jan 2 Mon 15:04")
}

func (l Locale) span(a, b time.Time) string {
	return l.when(a) + "–" + b.Format("15:04")
}

// timesWord is the unit of a goal counted in times.
var timesWord = map[Locale]string{
	ZH: "次", EN: "times", DE: "Mal", FR: "fois", IT: "volte", ES: "veces", JA: "回", KO: "회",
}

// amount writes a quantity with its unit: "3次", "20 Min.", "2 fois".
func (l Locale) amount(v float64, unit string) string {
	u := l.unit(unit)
	switch l {
	case ZH, EN, JA, KO:
		return fmt.Sprintf("%g%s", v, u)
	}
	return strings.TrimSpace(fmt.Sprintf("%g %s", v, u))
}
