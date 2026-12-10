package omnisocials

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"testing"
)

type calendarRequest struct {
	method string
	path   string // escaped, as sent
	query  url.Values
	body   map[string]json.RawMessage
}

func recordCalendarRequests(t *testing.T, reply string, status int) (*Client, *[]calendarRequest) {
	t.Helper()
	var got []calendarRequest
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := calendarRequest{method: r.Method, path: r.URL.EscapedPath(), query: r.URL.Query()}
		data, _ := io.ReadAll(r.Body)
		if len(data) > 0 {
			if err := json.Unmarshal(data, &req.body); err != nil {
				t.Errorf("body is not a JSON object: %s", data)
			}
		}
		got = append(got, req)
		w.WriteHeader(status)
		fmt.Fprint(w, reply)
	}), WithMaxRetries(0))
	return client, &got
}

const calendarManualPost = `{"id":"41","kind":"manual_post","title":"Poll: which colour next?",
	"description":null,"date":"2026-12-12","time":"18:00","due_at":"2026-12-12T17:00:00.000Z",
	"channels":["instagram","whatsapp"],"format":"Story with a poll","remind":true,
	"reminder_sent_at":null,"state":"planned","posted_at":null,"posted_by":null,"posted_url":null,
	"color":null,"created_by":{"id":"7","name":"Sam"},"created_at":"2026-12-09T10:00:00.000Z",
	"updated_at":"2026-12-09T10:00:00.000Z"}`

func TestCalendarNotesList(t *testing.T) {
	ctx := context.Background()
	client, got := recordCalendarRequests(t,
		`{"data":[`+calendarManualPost+`],"start_date":"2026-12-01","end_date":"2026-12-31","timezone":"Europe/Amsterdam","has_more":true}`,
		http.StatusOK)

	list, err := client.CalendarNotes.List(ctx, &CalendarNoteListParams{
		StartDate: "2026-12-01",
		EndDate:   "2026-12-31",
		State:     "due",
		Timezone:  "Europe/Amsterdam",
	})
	if err != nil {
		t.Fatalf("CalendarNotes.List: %v", err)
	}
	req := (*got)[0]
	if req.method != http.MethodGet || req.path != "/calendar/notes" {
		t.Fatalf("unexpected request: %+v", req)
	}
	want := url.Values{
		"start_date": {"2026-12-01"},
		"end_date":   {"2026-12-31"},
		"state":      {"due"},
		"timezone":   {"Europe/Amsterdam"},
	}
	if req.query.Encode() != want.Encode() {
		t.Fatalf("query = %q, want %q", req.query.Encode(), want.Encode())
	}
	if list.Timezone != "Europe/Amsterdam" || list.StartDate != "2026-12-01" || list.EndDate != "2026-12-31" || !list.HasMore {
		t.Fatalf("unexpected envelope: %+v", list)
	}
	note := list.Data[0]
	if note.ID != "41" || note.Kind != "manual_post" || note.Time == nil || *note.Time != "18:00" ||
		len(note.Channels) != 2 || note.State == nil || *note.State != "planned" || note.Description != nil ||
		note.CreatedBy == nil || note.CreatedBy.ID != "7" || note.CreatedBy.Name == nil || *note.CreatedBy.Name != "Sam" ||
		note.PostedBy != nil || !note.Remind {
		t.Fatalf("unexpected note: %+v", note)
	}

	// No params: no query at all.
	if _, err := client.CalendarNotes.List(ctx, nil); err != nil {
		t.Fatalf("CalendarNotes.List(nil): %v", err)
	}
	if q := (*got)[1].query; len(q) != 0 {
		t.Fatalf("a nil params value sends no query, got %v", q)
	}
	if _, err := client.CalendarNotes.List(ctx, &CalendarNoteListParams{Kind: "note"}); err != nil {
		t.Fatalf("CalendarNotes.List(kind): %v", err)
	}
	if q := (*got)[2].query.Encode(); q != "kind=note" {
		t.Fatalf("query = %q, want kind=note", q)
	}
}

func TestCalendarNotesCreate(t *testing.T) {
	ctx := context.Background()
	client, got := recordCalendarRequests(t, `{"data":`+calendarManualPost+`,"timezone":"Europe/Amsterdam"}`, http.StatusCreated)
	created, err := client.CalendarNotes.Create(ctx, &CalendarNoteCreateParams{
		Kind:     "manual_post",
		Title:    "Poll: which colour next?",
		Date:     "2026-12-12",
		Time:     "18:00",
		Timezone: "Europe/Amsterdam",
		Channels: []string{"instagram", "whatsapp"},
		Format:   "Story with a poll",
	})
	if err != nil {
		t.Fatalf("CalendarNotes.Create: %v", err)
	}
	req := (*got)[0]
	if req.method != http.MethodPost || req.path != "/calendar/notes" {
		t.Fatalf("unexpected request: %+v", req)
	}
	wantKeys := map[string]string{
		"kind":     `"manual_post"`,
		"title":    `"Poll: which colour next?"`,
		"date":     `"2026-12-12"`,
		"time":     `"18:00"`,
		"timezone": `"Europe/Amsterdam"`,
		"channels": `["instagram","whatsapp"]`,
		"format":   `"Story with a poll"`,
	}
	if len(req.body) != len(wantKeys) {
		t.Fatalf("body has keys %v, want only %v", keysOf(req.body), wantKeys)
	}
	for k, v := range wantKeys {
		if string(req.body[k]) != v {
			t.Fatalf("body[%s] = %s, want %s", k, req.body[k], v)
		}
	}
	if created.Data.ID != "41" || created.Timezone != "Europe/Amsterdam" {
		t.Fatalf("unexpected answer: %+v", created)
	}

	// A plain note: the empty fields are left out.
	if _, err := client.CalendarNotes.Create(ctx, &CalendarNoteCreateParams{
		Title: "Team offsite", Date: "2026-12-15", Color: "#FFE895",
	}); err != nil {
		t.Fatalf("CalendarNotes.Create(note): %v", err)
	}
	if body := (*got)[1].body; len(body) != 3 || string(body["color"]) != `"#FFE895"` {
		t.Fatalf("unexpected note body: %v", keysOf(body))
	}
}

func TestCalendarNotesGetUpdateDeleteEncodeTheID(t *testing.T) {
	ctx := context.Background()
	client, got := recordCalendarRequests(t, `{"data":`+calendarManualPost+`,"timezone":"UTC"}`, http.StatusOK)

	if _, err := client.CalendarNotes.Get(ctx, "n 1/x", &CalendarNoteGetParams{Timezone: "America/New_York"}); err != nil {
		t.Fatalf("CalendarNotes.Get: %v", err)
	}
	req := (*got)[0]
	if req.method != http.MethodGet || req.path != "/calendar/notes/n%201%2Fx" || req.query.Get("timezone") != "America/New_York" {
		t.Fatalf("unexpected request: %+v", req)
	}
	if _, err := client.CalendarNotes.Get(ctx, "41", nil); err != nil {
		t.Fatalf("CalendarNotes.Get(nil): %v", err)
	}
	if req := (*got)[1]; req.path != "/calendar/notes/41" || len(req.query) != 0 {
		t.Fatalf("unexpected request: %+v", req)
	}

	// An explicit null for time (day only); every other key is left out.
	if _, err := client.CalendarNotes.Update(ctx, "n 1/x", &CalendarNoteUpdateParams{Time: Null}); err != nil {
		t.Fatalf("CalendarNotes.Update: %v", err)
	}
	req = (*got)[2]
	if req.method != http.MethodPatch || req.path != "/calendar/notes/n%201%2Fx" {
		t.Fatalf("unexpected request: %+v", req)
	}
	if len(req.body) != 1 || string(req.body["time"]) != "null" {
		t.Fatalf("body = %v, want only time: null", req.body)
	}

	// Marked as posted with the link to the live post.
	if _, err := client.CalendarNotes.Update(ctx, "41", &CalendarNoteUpdateParams{
		Posted:    Bool(true),
		PostedURL: "https://www.instagram.com/stories/omnisocials/1234567890",
	}); err != nil {
		t.Fatalf("CalendarNotes.Update(posted): %v", err)
	}
	req = (*got)[3]
	if len(req.body) != 2 || string(req.body["posted"]) != "true" ||
		string(req.body["posted_url"]) != `"https://www.instagram.com/stories/omnisocials/1234567890"` {
		t.Fatalf("unexpected body: %v", req.body)
	}

	// posted false undoes it; description, format and posted_url clear with Null.
	if _, err := client.CalendarNotes.Update(ctx, "41", &CalendarNoteUpdateParams{
		Posted: Bool(false), Description: Null, Format: Null, PostedURL: Null,
	}); err != nil {
		t.Fatalf("CalendarNotes.Update(undo): %v", err)
	}
	req = (*got)[4]
	if len(req.body) != 4 || string(req.body["posted"]) != "false" || string(req.body["description"]) != "null" ||
		string(req.body["format"]) != "null" || string(req.body["posted_url"]) != "null" {
		t.Fatalf("unexpected body: %v", req.body)
	}

	// Null on Color puts the default paper colour back.
	if _, err := client.CalendarNotes.Update(ctx, "41", &CalendarNoteUpdateParams{Color: Null}); err != nil {
		t.Fatalf("CalendarNotes.Update(color null): %v", err)
	}
	req = (*got)[len(*got)-1]
	if len(req.body) != 1 || string(req.body["color"]) != "null" {
		t.Fatalf("body = %v, want only color: null", req.body)
	}

	client, got = recordCalendarRequests(t, `{"data":{"id":"n 1/x","deleted":true}}`, http.StatusOK)
	deleted, err := client.CalendarNotes.Delete(ctx, "n 1/x")
	if err != nil {
		t.Fatalf("CalendarNotes.Delete: %v", err)
	}
	req = (*got)[0]
	if req.method != http.MethodDelete || req.path != "/calendar/notes/n%201%2Fx" || req.body != nil {
		t.Fatalf("unexpected request: %+v", req)
	}
	if deleted.Data.ID != "n 1/x" || !deleted.Data.Deleted {
		t.Fatalf("unexpected answer: %+v", deleted)
	}
}

func TestCalendarNotesForbiddenIsAPermissionError(t *testing.T) {
	client, _ := recordCalendarRequests(t,
		`{"error":{"code":"forbidden","message":"Only the person who made this note can change it."}}`,
		http.StatusForbidden)
	_, err := client.CalendarNotes.Update(context.Background(), "41", &CalendarNoteUpdateParams{Title: "New"})
	permErr := assertErrorAs[*PermissionDeniedError](t, err)
	if permErr.Code != "forbidden" || permErr.Status != http.StatusForbidden {
		t.Fatalf("unexpected error: %+v", permErr)
	}
}

func keysOf(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
