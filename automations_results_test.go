package omnisocials

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

const automationResultsReply = `{"data":{"period":"7d","from":"2026-11-22T10:00:00.000Z","to":"2026-11-29T10:00:00.000Z",
"unit":"day","time_zone":"Europe/Amsterdam",
"steps":{"commented":40,"got_dm":36,"tapped":30,"got_link":29,"followed":4,"linked":29,"clicked":17,
"follow_ups":12,"follow_up_clicked":5,"answered":8,"variants":6,"public_replies":35},
"comments":52,
"not_sent":[{"label":"Already got the DM","outcome":"skipped","count":3},{"label":"Instagram refused","outcome":"failed","count":1}],
"series":[{"day":"2026-11-23","sent":5,"clicked":2,"commented":7,"answered":1,"not_sent":2,"tapped":4,"got_link":3,"follow_ups":2},
{"day":"2026-11-24","sent":0,"clicked":0,"commented":0,"answered":0,"not_sent":0,"tapped":0,"got_link":0,"follow_ups":0}],
"posts":[{"post_id":"88123","day":"2026-11-21","platform":"instagram","kind":"reel","title":"Comment GUIDE","thumbnail":"https://cdn.example.com/t.jpg"},
{"post_id":"88124","day":"2026-11-23","platform":"facebook","kind":"post","title":"","thumbnail":null}]}}`

func TestAutomationResultsRequestAndAnswer(t *testing.T) {
	ctx := context.Background()
	var gotMethod, gotPath, gotQuery string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotQuery = r.Method, r.URL.EscapedPath(), r.URL.RawQuery
		fmt.Fprint(w, automationResultsReply)
	}), WithMaxRetries(0))

	res, err := client.Automations.Results(ctx, "a/b", &AutomationResultsParams{Period: "7d", TimeZone: "Europe/Amsterdam"})
	if err != nil {
		t.Fatalf("Automations.Results: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/automations/a%2Fb/results" {
		t.Fatalf("unexpected request: %s %s", gotMethod, gotPath)
	}
	if gotQuery != "period=7d&time_zone=Europe%2FAmsterdam" {
		t.Fatalf("unexpected query %q", gotQuery)
	}

	r := res.Data
	if r.Period != "7d" || r.Unit != "day" || r.TimeZone != "Europe/Amsterdam" || r.From == "" || r.To == "" {
		t.Fatalf("unexpected results header: %+v", r)
	}
	st := r.Steps
	if st.Commented != 40 || st.GotDM != 36 || st.Tapped != 30 || st.GotLink != 29 || st.Followed != 4 ||
		st.Linked != 29 || st.Clicked != 17 || st.FollowUps != 12 || st.FollowUpClicked != 5 ||
		st.Answered != 8 || st.Variants != 6 || st.PublicReplies != 35 {
		t.Fatalf("unexpected steps: %+v", st)
	}
	if r.Comments == nil || *r.Comments != 52 {
		t.Fatalf("unexpected comments: %v", r.Comments)
	}
	if len(r.NotSent) != 2 || r.NotSent[0].Label != "Already got the DM" || r.NotSent[0].Outcome != "skipped" || r.NotSent[0].Count != 3 {
		t.Fatalf("unexpected not_sent: %+v", r.NotSent)
	}
	if len(r.Series) != 2 || r.Series[0].Day != "2026-11-23" || r.Series[0].Sent != 5 || r.Series[0].Clicked != 2 {
		t.Fatalf("unexpected series: %+v", r.Series)
	}
	if p := r.Series[0]; p.Commented != 7 || p.Answered != 1 || p.NotSent != 2 || p.Tapped != 4 || p.GotLink != 3 || p.FollowUps != 2 {
		t.Fatalf("unexpected series counts: %+v", p)
	}
	if len(r.Posts) != 2 {
		t.Fatalf("unexpected posts: %+v", r.Posts)
	}
	if p := r.Posts[0]; p.PostID != "88123" || p.Day != "2026-11-21" || p.Platform != "instagram" || p.Kind != "reel" ||
		p.Title != "Comment GUIDE" || p.Thumbnail == nil || *p.Thumbnail != "https://cdn.example.com/t.jpg" {
		t.Fatalf("unexpected first post: %+v", p)
	}
	if p := r.Posts[1]; p.Platform != "facebook" || p.Title != "" || p.Thumbnail != nil {
		t.Fatalf("unexpected second post: %+v", p)
	}

	// Without params no query is sent, and comments may be null.
	if _, err := client.Automations.Results(ctx, "41", nil); err != nil {
		t.Fatalf("Automations.Results(nil): %v", err)
	}
	if gotPath != "/automations/41/results" || gotQuery != "" {
		t.Fatalf("unexpected request without params: %s ?%s", gotPath, gotQuery)
	}
	var noComments AutomationResults
	if err := json.Unmarshal([]byte(`{"period":"all","unit":"week","comments":null,"steps":{},"not_sent":[],"series":[]}`), &noComments); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if noComments.Comments != nil || noComments.Unit != "week" {
		t.Fatalf("unexpected results without a comment trigger: %+v", noComments)
	}
}

func TestAutomationResultsRefusesDotIDs(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("no request expected, got %s", r.URL.Path)
	}), WithMaxRetries(0))
	for _, bad := range []string{"", ".", ".."} {
		if _, err := client.Automations.Results(context.Background(), bad, nil); err == nil {
			t.Fatalf("Results(%q): expected an invalid request path error", bad)
		}
	}
}

func TestAutomationEventsFilterAndLinkFields(t *testing.T) {
	ctx := context.Background()
	reply := `{"data":[
{"id":"7","automation_id":"41","kind":"comment","outcome":"sent","reason":null,"reason_label":null,
 "person":{"id":"p7","username":"cleo"},"trigger_text":"LINKS please","follow_gate":null,
 "follow_up":{"state":"sent","due_at":"2026-11-28T09:00:00Z","sent_at":"2026-11-28T09:00:03Z","reason":null,"reason_label":null,"platform_message_id":"m2","clicked_at":"2026-11-28T09:10:00Z"},
 "linked":true,"clicked_at":"2026-11-27T10:01:00Z","replied_at":"2026-11-27T11:00:00Z",
 "match":{"keyword":"link","word":"LINKS"},
 "created_at":"2026-11-27T10:00:00Z","sent_at":"2026-11-27T10:00:04Z"},
{"id":"8","automation_id":"41","kind":"dm","outcome":"sent","person":{"id":"p8","username":"dan"},
 "follow_gate":null,"follow_up":null,"linked":false,"clicked_at":null,"replied_at":null,
 "match":{"keyword":"link","word":null},"created_at":"2026-11-27T10:00:00Z"}],
"counts":{"sent":2,"clicked":1,"answered":1},"pagination":{"total":2,"limit":25,"offset":0}}`
	client, got := recordRequests(t, reply, http.StatusOK)
	events, err := client.Automations.ListEvents(ctx, "41", &AutomationEventListParams{Outcome: "sent", Filter: "clicked"})
	if err != nil {
		t.Fatalf("Automations.ListEvents: %v", err)
	}
	if req := (*got)[0]; req.path != "/automations/41/events" || req.query != "filter=clicked&outcome=sent" {
		t.Fatalf("unexpected request: %+v", req)
	}
	if events.Counts["clicked"] != 1 || events.Counts["answered"] != 1 || events.Counts["sent"] != 2 {
		t.Fatalf("unexpected counts: %v", events.Counts)
	}
	e := events.Data[0]
	if !e.Linked || e.ClickedAt == nil || e.RepliedAt == nil || e.Match == nil || e.Match.Keyword != "link" ||
		e.Match.Word == nil || *e.Match.Word != "LINKS" {
		t.Fatalf("unexpected first event: %+v", e)
	}
	if e.FollowUp == nil || e.FollowUp.ClickedAt == nil || *e.FollowUp.ClickedAt != "2026-11-28T09:10:00Z" {
		t.Fatalf("unexpected follow_up: %+v", e.FollowUp)
	}
	second := events.Data[1]
	if second.Linked || second.ClickedAt != nil || second.RepliedAt != nil || second.Match == nil || second.Match.Word != nil {
		t.Fatalf("unexpected second event: %+v", second)
	}

	client, got = recordRequests(t, `{"data":[],"counts":{},"pagination":{"total":0,"limit":25,"offset":0}}`, http.StatusOK)
	if _, err := client.Automations.ListEvents(ctx, "41", &AutomationEventListParams{Filter: "answered"}); err != nil {
		t.Fatalf("Automations.ListEvents: %v", err)
	}
	if req := (*got)[0]; req.query != "filter=answered" {
		t.Fatalf("unexpected query %q", req.query)
	}
}

func TestAutomationEventsNotSentOutcome(t *testing.T) {
	client, got := recordRequests(t, `{"data":[],"counts":{"skipped":3,"failed":1},"pagination":{"total":4,"limit":25,"offset":0}}`, http.StatusOK)
	if _, err := client.Automations.ListEvents(context.Background(), "41", &AutomationEventListParams{Outcome: "not_sent"}); err != nil {
		t.Fatalf("Automations.ListEvents: %v", err)
	}
	if req := (*got)[0]; req.path != "/automations/41/events" || req.query != "outcome=not_sent" {
		t.Fatalf("unexpected request: %+v", req)
	}
}

const automationStoryReply = `{"data":{"event_id":"5521",
"event":{"id":"5521","automation_id":"318","kind":"comment","outcome":"sent","reason":null,"reason_label":null,
 "person":{"id":"p1","username":"cleo"},"trigger_text":"GUIDE please","follow_gate":null,"follow_up":null,
 "linked":true,"clicked_at":"2026-11-27T10:01:00Z","replied_at":null,"match":null,
 "created_at":"2026-11-27T10:00:00Z","sent_at":"2026-11-27T10:00:04Z"},
"kind":"comment","said":"GUIDE please",
"post":{"caption":"Comment GUIDE and I'll send you the guide","thumbnail":null},
"dm":{"text":"Here is the guide","button":"Get the guide"},
"messages":[{"id":"901","direction":"outgoing","text":"Here is the guide","at":"2026-11-27T10:00:04Z","automation":true},
{"id":"902","direction":"incoming","text":"Thanks!","at":"2026-11-27T10:05:00Z","automation":false}]}}`

func TestAutomationEventStory(t *testing.T) {
	ctx := context.Background()
	var gotMethod, gotPath, gotQuery string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotQuery = r.Method, r.URL.EscapedPath(), r.URL.RawQuery
		fmt.Fprint(w, automationStoryReply)
	}), WithMaxRetries(0))

	res, err := client.Automations.EventStory(ctx, "318", "5521")
	if err != nil {
		t.Fatalf("Automations.EventStory: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/automations/318/events/5521/story" || gotQuery != "" {
		t.Fatalf("unexpected request: %s %s ?%s", gotMethod, gotPath, gotQuery)
	}
	st := res.Data
	if st.EventID != "5521" || st.Kind != "comment" || st.Said == nil || *st.Said != "GUIDE please" {
		t.Fatalf("unexpected story: %+v", st)
	}
	if st.Event.ID != "5521" || st.Event.Outcome != "sent" || !st.Event.Linked || st.Event.ClickedAt == nil {
		t.Fatalf("unexpected event: %+v", st.Event)
	}
	if st.Post == nil || st.Post.Caption == nil || st.Post.Thumbnail != nil {
		t.Fatalf("unexpected post: %+v", st.Post)
	}
	if st.DM.Text == nil || *st.DM.Text != "Here is the guide" || st.DM.Button == nil || *st.DM.Button != "Get the guide" {
		t.Fatalf("unexpected dm: %+v", st.DM)
	}
	if len(st.Messages) != 2 {
		t.Fatalf("unexpected messages: %+v", st.Messages)
	}
	if m := st.Messages[0]; m.ID != "901" || m.Direction != "outgoing" || m.Text == nil || m.At != "2026-11-27T10:00:04Z" || !m.Automation {
		t.Fatalf("unexpected first message: %+v", m)
	}
	if m := st.Messages[1]; m.Direction != "incoming" || m.Automation {
		t.Fatalf("unexpected second message: %+v", m)
	}

	// Both ids stay inside one encoded path segment.
	if _, err := client.Automations.EventStory(ctx, "a/b", "c/d"); err != nil {
		t.Fatalf("Automations.EventStory: %v", err)
	}
	if gotPath != "/automations/a%2Fb/events/c%2Fd/story" {
		t.Fatalf("unexpected encoded path %s", gotPath)
	}

	// Without inbox:read the DM texts are null.
	var private AutomationStory
	if err := json.Unmarshal([]byte(`{"event_id":"7","event":{"id":"7","outcome":"skipped"},"kind":"dm","said":null,"post":null,
"dm":{"text":"Hi","button":null},"messages":null}`), &private); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if private.Said != nil || private.Post != nil || private.Messages != nil || private.DM.Button != nil || private.Event.Outcome != "skipped" {
		t.Fatalf("unexpected story without inbox:read: %+v", private)
	}
}

func TestAutomationEventStoryRefusesDotIDs(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("no request expected, got %s", r.URL.Path)
	}), WithMaxRetries(0))
	for _, bad := range []string{"", ".", ".."} {
		if _, err := client.Automations.EventStory(context.Background(), bad, "5521"); err == nil {
			t.Fatalf("EventStory(%q, 5521): expected an invalid request path error", bad)
		}
		if _, err := client.Automations.EventStory(context.Background(), "318", bad); err == nil {
			t.Fatalf("EventStory(318, %q): expected an invalid request path error", bad)
		}
	}
}

func TestAutomationDMButtonBody(t *testing.T) {
	ctx := context.Background()
	reply := `{"data":{"id":"41","type":"comment_to_dm","platform":"instagram","status":"active",
"trigger":{"kinds":["comment"],"scope":"post","keywords":["guide"],"match":"word"},
"actions":{"dm":{"text":"Here is the guide","button":{"title":"Get the guide","url":"https://example.com/guide"}},
"public_reply":{"enabled":false,"variations":[]},"follow_gate":null,"follow_up":null},
"limits":{"max_sends":null,"stop_at":null},
"stats":{"matched":5,"sent":4,"skipped":1,"failed":0,"followed":0,"follow_ups_sent":0,"follow_ups_skipped":0,
"linked":4,"clicked":2,"follow_up_clicks":1,"answered":3,"last_event_at":null}}}`
	client, got := recordRequests(t, reply, http.StatusCreated)
	res, err := client.Automations.Create(ctx, &AutomationCreateParams{
		PostID:  "1024",
		Trigger: &AutomationTriggerInput{Keywords: []string{"guide"}},
		Actions: AutomationActions{DM: AutomationDM{
			Text:   "Here is the guide",
			Button: &AutomationDMButton{Title: "Get the guide", URL: "https://example.com/guide"},
		}},
	})
	if err != nil {
		t.Fatalf("Automations.Create: %v", err)
	}
	dm, _ := (*got)[0].body["actions"].(map[string]any)["dm"].(map[string]any)
	if button, _ := dm["button"].(map[string]any); button["title"] != "Get the guide" || button["url"] != "https://example.com/guide" {
		t.Fatalf("unexpected dm.button: %v", dm)
	}
	b := res.Data.Actions.DM.Button
	if b == nil || b.Title != "Get the guide" || b.URL != "https://example.com/guide" {
		t.Fatalf("unexpected dm.button in the response: %+v", b)
	}
	st := res.Data.Stats
	if st.Linked != 4 || st.Clicked != 2 || st.FollowUpClicks != 1 || st.Answered != 3 {
		t.Fatalf("unexpected stats: %+v", st)
	}

	// RemoveButton sends "button": null and keeps the text.
	body, _ := json.Marshal(AutomationDM{Text: "Here is the guide", RemoveButton: true})
	if string(body) != `{"text":"Here is the guide","button":null}` {
		t.Fatalf("unexpected body: %s", body)
	}
	// Neither: no button key (keeps the stored one on update).
	body, _ = json.Marshal(AutomationDM{Text: "Here is the guide"})
	if string(body) != `{"text":"Here is the guide"}` {
		t.Fatalf("unexpected body: %s", body)
	}
	// A Button wins over RemoveButton.
	body, _ = json.Marshal(AutomationDM{Text: "Hi", RemoveButton: true, Button: &AutomationDMButton{Title: "Go", URL: "https://example.com"}})
	if string(body) != `{"text":"Hi","button":{"title":"Go","url":"https://example.com"}}` {
		t.Fatalf("unexpected body: %s", body)
	}
	// The null reply on X decodes to a nil Button.
	var x AutomationDM
	if err := json.Unmarshal([]byte(`{"text":"Hi","button":null}`), &x); err != nil || x.Button != nil || x.RemoveButton {
		t.Fatalf("unexpected decode: %+v %v", x, err)
	}
}
