package omnisocials

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

const savedTextJSON = `{"id":"12","kind":"dm","name":"Guide DM","text":"Here's the guide\nTap the button below.",` +
	`"button":{"title":"Get the guide","url":"https://example.com/guide"},` +
	`"created_at":"2026-12-09T10:00:00.000Z","updated_at":"2026-12-09T10:00:00.000Z"}`

func TestSavedTextsListSendsKind(t *testing.T) {
	ctx := context.Background()
	client, got := recordRequests(t, `{"data":[`+savedTextJSON+`]}`, http.StatusOK)

	list, err := client.SavedTexts.List(ctx, nil)
	if err != nil {
		t.Fatalf("SavedTexts.List: %v", err)
	}
	if (*got)[0].method != http.MethodGet || (*got)[0].path != "/saved-texts" || (*got)[0].query != "" {
		t.Fatalf("unexpected request: %+v", (*got)[0])
	}
	if len(list.Data) != 1 {
		t.Fatalf("unexpected list: %+v", list.Data)
	}
	st := list.Data[0]
	if st.ID != "12" || st.Kind != "dm" || st.Name != "Guide DM" || st.Text != "Here's the guide\nTap the button below." {
		t.Fatalf("unexpected saved text: %+v", st)
	}
	if st.Button == nil || st.Button.Title != "Get the guide" || st.Button.URL != "https://example.com/guide" {
		t.Fatalf("unexpected button: %+v", st.Button)
	}
	if st.CreatedAt != "2026-12-09T10:00:00.000Z" || st.UpdatedAt != "2026-12-09T10:00:00.000Z" {
		t.Fatalf("unexpected times: %+v", st)
	}

	if _, err := client.SavedTexts.List(ctx, &SavedTextListParams{Kind: "first_comment"}); err != nil {
		t.Fatalf("SavedTexts.List: %v", err)
	}
	if (*got)[1].query != "kind=first_comment" {
		t.Fatalf("expected kind=first_comment, got %q", (*got)[1].query)
	}
}

func TestSavedTextsGetCreateUpdateDelete(t *testing.T) {
	ctx := context.Background()

	client, got := recordRequests(t, `{"data":`+savedTextJSON+`}`, http.StatusOK)
	one, err := client.SavedTexts.Get(ctx, "12")
	if err != nil {
		t.Fatalf("SavedTexts.Get: %v", err)
	}
	if (*got)[0].method != http.MethodGet || (*got)[0].path != "/saved-texts/12" {
		t.Fatalf("unexpected request: %+v", (*got)[0])
	}
	if one.Data.ID != "12" || one.Data.Button == nil {
		t.Fatalf("unexpected saved text: %+v", one.Data)
	}

	client, got = recordRequests(t, `{"data":`+savedTextJSON+`}`, http.StatusCreated)
	created, err := client.SavedTexts.Create(ctx, &SavedTextCreateParams{
		Kind:   "dm",
		Name:   "Guide DM",
		Text:   "Here's the guide\nTap the button below.",
		Button: &SavedTextButton{Title: "Get the guide", URL: "https://example.com/guide"},
	})
	if err != nil {
		t.Fatalf("SavedTexts.Create: %v", err)
	}
	req := (*got)[0]
	if req.method != http.MethodPost || req.path != "/saved-texts" {
		t.Fatalf("unexpected request: %+v", req)
	}
	if req.body["kind"] != "dm" || req.body["name"] != "Guide DM" || req.body["text"] != "Here's the guide\nTap the button below." {
		t.Fatalf("unexpected body: %v", req.body)
	}
	button, _ := req.body["button"].(map[string]any)
	if button["title"] != "Get the guide" || button["url"] != "https://example.com/guide" {
		t.Fatalf("unexpected button in body: %v", req.body["button"])
	}
	if created.Data.Kind != "dm" {
		t.Fatalf("unexpected saved text: %+v", created.Data)
	}

	// A first comment without a button leaves "button" out.
	client, got = recordRequests(t, `{"data":`+savedTextJSON+`}`, http.StatusCreated)
	if _, err := client.SavedTexts.Create(ctx, &SavedTextCreateParams{Kind: "first_comment", Name: "Links", Text: "Links in bio"}); err != nil {
		t.Fatalf("SavedTexts.Create: %v", err)
	}
	if _, ok := (*got)[0].body["button"]; ok {
		t.Fatalf("a nil Button must be left out, got %v", (*got)[0].body)
	}

	// Update sends only the given fields; a nil Button keeps the stored one.
	client, got = recordRequests(t, `{"data":`+savedTextJSON+`}`, http.StatusOK)
	if _, err := client.SavedTexts.Update(ctx, "12", &SavedTextUpdateParams{Name: "Guide"}); err != nil {
		t.Fatalf("SavedTexts.Update: %v", err)
	}
	req = (*got)[0]
	if req.method != http.MethodPatch || req.path != "/saved-texts/12" {
		t.Fatalf("unexpected request: %+v", req)
	}
	if len(req.body) != 1 || req.body["name"] != "Guide" {
		t.Fatalf("expected only name in body, got %v", req.body)
	}

	// RemoveButton sends "button": null.
	cleared := `{"data":{"id":"12","kind":"dm","name":"Guide","text":"Here's the guide: https://example.com/guide","button":null,` +
		`"created_at":"2026-12-09T10:00:00.000Z","updated_at":"2026-12-09T11:00:00.000Z"}}`
	client, got = recordRequests(t, cleared, http.StatusOK)
	res, err := client.SavedTexts.Update(ctx, "12", &SavedTextUpdateParams{
		Text:         "Here's the guide: https://example.com/guide",
		RemoveButton: true,
	})
	if err != nil {
		t.Fatalf("SavedTexts.Update: %v", err)
	}
	req = (*got)[0]
	if v, ok := req.body["button"]; !ok || v != nil {
		t.Fatalf("expected \"button\": null, got %v", req.body)
	}
	if req.body["text"] != "Here's the guide: https://example.com/guide" {
		t.Fatalf("expected text in body, got %v", req.body)
	}
	if res.Data.Button != nil {
		t.Fatalf("expected no button in the answer, got %+v", res.Data.Button)
	}

	client, got = recordRequests(t, "", http.StatusNoContent)
	if err := client.SavedTexts.Delete(ctx, "12"); err != nil {
		t.Fatalf("SavedTexts.Delete: %v", err)
	}
	if (*got)[0].method != http.MethodDelete || (*got)[0].path != "/saved-texts/12" {
		t.Fatalf("unexpected request: %+v", (*got)[0])
	}
}

func TestSavedTextUpdateParamsButton(t *testing.T) {
	cases := []struct {
		name   string
		params SavedTextUpdateParams
		want   string
	}{
		{"keep", SavedTextUpdateParams{Name: "Guide"}, `{"name":"Guide"}`},
		{"remove", SavedTextUpdateParams{RemoveButton: true}, `{"button":null}`},
		{"replace", SavedTextUpdateParams{
			Button:       &SavedTextButton{Title: "Read more", URL: "https://example.com/more"},
			RemoveButton: true,
		}, `{"button":{"title":"Read more","url":"https://example.com/more"}}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.params)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if string(got) != c.want {
			t.Fatalf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}
