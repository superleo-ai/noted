package server_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	pb "github.com/liliang-cn/noted/gen/noted/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// in is as(token) from an app set to the given language.
func in(lang, token string) context.Context {
	return metadata.AppendToOutgoingContext(as(token), "x-noted-lang", lang)
}

func TestSuggestionsFollowTheRequestLanguage(t *testing.T) {
	e := start(t, nil, false)
	conn := e.conn(t)
	cal, sug := pb.NewCalendarServiceClient(conn), pb.NewSuggestionServiceClient(conn)

	due := utcMidnight().AddDate(0, 0, -3).Add(17 * time.Hour)
	if _, err := cal.CreateTask(as(e.alice), &pb.CreateTaskRequest{Task: &pb.Task{Title: "Miete", DueTime: timestamppb.New(due)}}); err != nil {
		t.Fatal(err)
	}
	overdue := func(ctx context.Context) *pb.Proposal {
		t.Helper()
		l, err := sug.ListProposals(ctx, &pb.ListProposalsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		ps := byKind(l.Proposals, "overdue")
		if len(ps) != 1 || len(ps[0].Operations) != 1 {
			t.Fatalf("want one overdue suggestion, got %v", l.Proposals)
		}
		return ps[0]
	}

	de := overdue(in("de-DE", e.alice))
	if de.Title != "„Miete“ ist seit 3 Tagen überfällig" || !strings.HasPrefix(de.Operations[0].Label, "Verschieben auf ") {
		t.Fatalf("German request: %q / %q", de.Title, de.Operations[0].Label)
	}

	// The same pending suggestion, read from an app in another language, is
	// reworded rather than kept as first written or doubled.
	for lang, want := range map[string]string{
		"ja":      "「Miete」は期限を3日過ぎています",
		"ko-KR":   "“Miete” 기한이 3일 지났습니다",
		"fr":      "« Miete » est en retard de 3 jours",
		"it":      "«Miete» è in ritardo di 3 giorni",
		"es-MX":   "«Miete» lleva 3 días de retraso",
		"en-GB":   `"Miete" is 3 days overdue`,
		"zh-Hant": "「Miete」已逾期 3 天",
	} {
		p := overdue(in(lang, e.alice))
		if p.Title != want || p.Id != de.Id {
			t.Errorf("%s: got %q (id same: %v), want %q", lang, p.Title, p.Id == de.Id, want)
		}
	}

	// No language named (an older app, an MCP client), or one the server has
	// no texts for: the server's configured language, Chinese by default.
	for name, ctx := range map[string]context.Context{"none": as(e.alice), "unsupported": in("pt-BR", e.alice), "empty": in("", e.alice)} {
		if p := overdue(ctx); p.Title != "「Miete」已逾期 3 天" || !strings.HasPrefix(p.Operations[0].Label, "改到 ") {
			t.Errorf("%s: got %q / %q, want the configured Chinese", name, p.Title, p.Operations[0].Label)
		}
	}

	// Accepting records the change under the wording the user saw.
	p := overdue(in("de", e.alice))
	acc, err := sug.AcceptProposal(in("de", e.alice), &pb.AcceptProposalRequest{Id: p.Id})
	if err != nil || acc.Change.Summary != "„Miete“ ist seit 3 Tagen überfällig" {
		t.Fatalf("accept: %+v %v", acc, err)
	}
}

func TestAccountDefaultsFollowTheRequestLanguage(t *testing.T) {
	e := start(t, nil, false)
	acct := pb.NewAccountServiceClient(e.conn(t))
	for lang, want := range map[string]string{"fr-FR": "Assistant IA", "de": "KI-Assistent", "ja-JP": "AI アシスタント", "en": "AI assistant", "": "AI 助手"} {
		ctx := as(e.alice)
		if lang != "" {
			ctx = in(lang, e.alice)
		}
		got, err := acct.CreateToken(ctx, &pb.CreateTokenRequest{})
		if err != nil || got.Info.Label != want {
			t.Errorf("%q: label %q, %v; want %q", lang, got.GetInfo().GetLabel(), err, want)
		}
	}
}

func TestAssistantFollowsTheRequestLanguage(t *testing.T) {
	f := &fakeProvider{}
	f.script = func(req map[string]any) (string, []map[string]any) {
		if _, done := toolResult(req); done {
			return "Ist vorbereitet.", nil
		}
		return "", []map[string]any{toolCall("call_1", "create_event", map[string]any{
			"title": "Zahnarzt", "start": "2026-11-03T15:00:00+00:00"})}
	}
	e, _ := startWithAI(t, f, false)
	aiC := pb.NewAIServiceClient(e.conn(t))

	resp, err := aiC.Ask(in("de-DE", e.alice), &pb.AskRequest{Message: "Zahnarzt am 3. November um 15 Uhr"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Proposal == nil || resp.Proposal.Title != "Der Assistent möchte 1 Änderung vornehmen" ||
		len(resp.Proposal.Operations) != 1 || resp.Proposal.Operations[0].Label != "Neuer Termin: Zahnarzt 11-03 15:00" {
		t.Fatalf("German request: %+v", resp.Proposal)
	}
	sent := func() string {
		f.mu.Lock()
		defer f.mu.Unlock()
		b, _ := json.Marshal(f.chatReqs)
		return string(b)
	}
	if all := sent(); !strings.Contains(all, "app language: German]") || !strings.Contains(all, "this week: Monday ") {
		t.Error("the model was not told the app language and the week")
	}

	// A request that names no language is worded as before, and the model is
	// not told an app language.
	f.mu.Lock()
	f.chatReqs = nil
	f.mu.Unlock()
	resp, err = aiC.Ask(as(e.alice), &pb.AskRequest{Message: "dentist on Nov 3 at 3pm"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Proposal.Title != "助手准备做 1 项改动" || resp.Proposal.Operations[0].Label != "新建日程:Zahnarzt 11-03 15:00" {
		t.Fatalf("no language: %+v", resp.Proposal)
	}
	if all := sent(); !strings.Contains(all, "mode: all]") || strings.Contains(all, "mode: all, app language") {
		t.Error("an app language was sent for a request that named none")
	}

	// The messages the server writes for the user are in their language too.
	ctx := context.Background()
	carol, _ := e.st.EnsureUser(ctx, "carol")
	tok, _ := e.st.CreateToken(ctx, carol.ID, "test")
	for lang, want := range map[string]string{"de": "KI ist Teil von Noted Pro", "ko": "AI는 Noted Pro 기능입니다", "en-US": "AI is part of Noted Pro"} {
		_, err := aiC.Ask(in(lang, tok), &pb.AskRequest{Message: "hi"})
		if status.Code(err) != codes.FailedPrecondition || status.Convert(err).Message() != want {
			t.Errorf("%s: %v, want %q", lang, err, want)
		}
	}
	if _, err := aiC.Ask(as(tok), &pb.AskRequest{Message: "hi"}); status.Convert(err).Message() != "AI 是 Noted Pro 的功能" {
		t.Errorf("no language: %v", err)
	}
}
