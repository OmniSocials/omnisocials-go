package omnisocials

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(t *testing.T, handler http.Handler, opts ...Option) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	base := []Option{WithAPIKey("omsk_test_key"), WithBaseURL(server.URL)}
	client, err := NewClient(append(base, opts...)...)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func assertErrorAs[T error](t *testing.T, err error) T {
	t.Helper()
	var target T
	if !errors.As(err, &target) {
		t.Fatalf("expected error of type %T, got %T: %v", target, err, err)
	}
	return target
}

func TestRetryOn429ThenSuccess(t *testing.T) {
	var calls atomic.Int32
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"code":"rate_limit_exceeded","message":"Too many requests."}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"id":"1","status":"draft","content":"hi"}}`)
	}), WithMaxRetries(2))

	res, err := client.Posts.Get(context.Background(), "1")
	if err != nil {
		t.Fatalf("expected retry to succeed, got: %v", err)
	}
	if res.Data.ID != "1" || res.Data.Status != "draft" {
		t.Fatalf("unexpected post: %+v", res.Data)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("expected 2 attempts (1 failure + 1 retry), got %d", got)
	}
}

func TestRetryOn500ThenSuccess(t *testing.T) {
	var calls atomic.Int32
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error":{"code":"internal_error","message":"boom"}}`)
			return
		}
		fmt.Fprint(w, `{"status":"ok","version":"1.0.0","timestamp":"2026-07-14T00:00:00Z"}`)
	}), WithMaxRetries(1))

	health, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("expected retry to succeed, got: %v", err)
	}
	if health.Status != "ok" {
		t.Fatalf("unexpected health: %+v", health)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("expected 2 attempts, got %d", got)
	}
}

func TestNoRetryOn404AndErrorMapping(t *testing.T) {
	var calls atomic.Int32
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"error":{"code":"not_found","message":"Post not found."}}`)
	}), WithMaxRetries(2))

	_, err := client.Posts.Get(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected a 404 error")
	}

	notFound := assertErrorAs[*NotFoundError](t, err)
	if notFound.Status != 404 || notFound.Code != "not_found" || notFound.Message != "Post not found." {
		t.Fatalf("unexpected NotFoundError fields: %+v", notFound.APIError)
	}

	// The typed wrapper also matches the base *APIError via errors.As.
	apiErr := assertErrorAs[*APIError](t, err)
	if apiErr.Status != 404 {
		t.Fatalf("expected base APIError status 404, got %d", apiErr.Status)
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf("404 must not be retried; got %d attempts", got)
	}
}

func TestErrorMappingByStatus(t *testing.T) {
	serve := func(status int, body string) *Client {
		return newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		}), WithMaxRetries(0))
	}

	t.Run("400 ValidationError", func(t *testing.T) {
		_, err := serve(400, `{"error":{"code":"validation_error","message":"bad"}}`).Accounts.List(context.Background())
		e := assertErrorAs[*ValidationError](t, err)
		if e.Code != "validation_error" {
			t.Fatalf("unexpected code %q", e.Code)
		}
	})
	t.Run("401 AuthenticationError", func(t *testing.T) {
		_, err := serve(401, `{"error":{"code":"invalid_api_key","message":"bad key"}}`).Accounts.List(context.Background())
		assertErrorAs[*AuthenticationError](t, err)
	})
	t.Run("403 PermissionDeniedError", func(t *testing.T) {
		_, err := serve(403, `{"error":{"code":"insufficient_scope","message":"missing scope"}}`).Accounts.List(context.Background())
		assertErrorAs[*PermissionDeniedError](t, err)
	})
	t.Run("422 ValidationError", func(t *testing.T) {
		_, err := serve(422, `{"error":{"code":"validation_error","message":"bad"}}`).Accounts.List(context.Background())
		assertErrorAs[*ValidationError](t, err)
	})
	t.Run("429 RateLimitError with RetryAfter", func(t *testing.T) {
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"code":"rate_limit_exceeded","message":"slow down"}}`)
		}), WithMaxRetries(0))
		_, err := client.Accounts.List(context.Background())
		e := assertErrorAs[*RateLimitError](t, err)
		if e.RetryAfter != 7*time.Second {
			t.Fatalf("expected RetryAfter 7s, got %s", e.RetryAfter)
		}
	})
	t.Run("500 ServerError", func(t *testing.T) {
		_, err := serve(500, `{"error":{"code":"internal_error","message":"boom"}}`).Accounts.List(context.Background())
		assertErrorAs[*ServerError](t, err)
	})
	t.Run("non-JSON error body keeps generic message", func(t *testing.T) {
		_, err := serve(502, `<html>Bad Gateway</html>`).Accounts.List(context.Background())
		e := assertErrorAs[*ServerError](t, err)
		if !strings.Contains(e.Message, "502") {
			t.Fatalf("expected generic message mentioning the status, got %q", e.Message)
		}
	})
}

func TestConnectionErrorAfterRetries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := server.URL
	server.Close() // nothing is listening anymore

	client, err := NewClient(WithAPIKey("omsk_test_key"), WithBaseURL(url), WithMaxRetries(0))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	_, err = client.Health(context.Background())
	assertErrorAs[*ConnectionError](t, err)
}

func TestEnvKeyFallback(t *testing.T) {
	t.Setenv("OMNISOCIALS_API_KEY", "omsk_test_from_env")

	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		fmt.Fprint(w, `{"status":"ok","version":"1.0.0","timestamp":"2026-07-14T00:00:00Z"}`)
	}))
	t.Cleanup(server.Close)

	client, err := NewClient(WithBaseURL(server.URL)) // no WithAPIKey: env fallback
	if err != nil {
		t.Fatalf("expected env fallback to satisfy NewClient, got: %v", err)
	}
	if _, err := client.Health(context.Background()); err != nil {
		t.Fatalf("Health: %v", err)
	}
	if gotAuth != "Bearer omsk_test_from_env" {
		t.Fatalf("expected env API key in Authorization header, got %q", gotAuth)
	}
}

func TestExplicitKeyWinsOverEnv(t *testing.T) {
	t.Setenv("OMNISOCIALS_API_KEY", "omsk_test_from_env")

	var gotAuth string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		fmt.Fprint(w, `{"status":"ok","version":"1.0.0","timestamp":"2026-07-14T00:00:00Z"}`)
	}))
	if _, err := client.Health(context.Background()); err != nil {
		t.Fatalf("Health: %v", err)
	}
	if gotAuth != "Bearer omsk_test_key" {
		t.Fatalf("expected explicit API key to win over env, got %q", gotAuth)
	}
}

func TestMissingKeyFailsConstruction(t *testing.T) {
	t.Setenv("OMNISOCIALS_API_KEY", "")
	_, err := NewClient()
	if err == nil {
		t.Fatal("expected NewClient without a key to fail")
	}
	authErr := assertErrorAs[*AuthenticationError](t, err)
	if authErr.Code != "missing_api_key" {
		t.Fatalf("expected code missing_api_key, got %q", authErr.Code)
	}
}

func TestRequestHeadersAndQuery(t *testing.T) {
	var gotUA, gotAccept, gotQuery string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotAccept = r.Header.Get("Accept")
		gotQuery = r.URL.RawQuery
		fmt.Fprint(w, `{"data":[],"pagination":{"total":0,"limit":50,"offset":10,"has_more":false}}`)
	}))

	res, err := client.Posts.List(context.Background(), &PostListParams{Status: "scheduled", Limit: 50, Offset: 10})
	if err != nil {
		t.Fatalf("Posts.List: %v", err)
	}
	// Structural: compare against the Version constant so this test never
	// needs stamping on release (set-version.mjs updates client.go).
	if gotUA != "omnisocials-go/"+Version {
		t.Fatalf("expected User-Agent omnisocials-go/%s, got %q", Version, gotUA)
	}
	if gotAccept != "application/json" {
		t.Fatalf("expected Accept application/json, got %q", gotAccept)
	}
	if !strings.Contains(gotQuery, "status=scheduled") || !strings.Contains(gotQuery, "limit=50") || !strings.Contains(gotQuery, "offset=10") {
		t.Fatalf("unexpected query string %q", gotQuery)
	}
	if res.Pagination == nil || res.Pagination.Limit != 50 {
		t.Fatalf("unexpected pagination: %+v", res.Pagination)
	}
}

func TestDeleteReturns204(t *testing.T) {
	var gotMethod, gotPath string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))

	if err := client.Posts.Delete(context.Background(), "abc"); err != nil {
		t.Fatalf("expected 204 delete to succeed, got: %v", err)
	}
	if gotMethod != http.MethodDelete || gotPath != "/posts/abc" {
		t.Fatalf("unexpected request %s %s", gotMethod, gotPath)
	}
}

func TestMediaUploadMultipart(t *testing.T) {
	fileContent := "fake image bytes"
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("FormFile: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer file.Close()
		data, _ := io.ReadAll(file)
		if string(data) != fileContent {
			t.Errorf("unexpected file content %q", data)
		}
		if header.Filename != "product.jpg" {
			t.Errorf("unexpected filename %q", header.Filename)
		}
		if r.FormValue("name") != "product-hero" || r.FormValue("folder") != "Campaigns" {
			t.Errorf("unexpected form fields name=%q folder=%q", r.FormValue("name"), r.FormValue("folder"))
		}
		fmt.Fprint(w, `{"data":{"id":"9","url":"https://cdn.example.com/9.jpg","type":"image","filename":"product.jpg","size":"1.00 KB","created_at":"2026-07-14T00:00:00Z"},"compatibility":{}}`)
	}))

	res, err := client.Media.Upload(context.Background(), &MediaUploadParams{
		File:     strings.NewReader(fileContent),
		Filename: "product.jpg",
		Name:     "product-hero",
		Folder:   "Campaigns",
	})
	if err != nil {
		t.Fatalf("Media.Upload: %v", err)
	}
	if res.Data.ID != "9" || res.Data.Type != "image" {
		t.Fatalf("unexpected upload response: %+v", res.Data)
	}
}

func TestMediaUploadRequiresFile(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should be sent when File is missing")
	}))
	if _, err := client.Media.Upload(context.Background(), &MediaUploadParams{}); err == nil {
		t.Fatal("expected an error when File is nil")
	}
}

func TestJSONBodyAndNullSerialization(t *testing.T) {
	var gotBody string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("expected JSON content type, got %q", ct)
		}
		fmt.Fprint(w, `{"data":{"id":"5","url":"u","type":"image","filename":"f","size":"1 KB","created_at":"c"}}`)
	}))

	_, err := client.Media.Update(context.Background(), "5", &MediaUpdateParams{
		Name:     String("renamed"),
		FolderID: Null,
	})
	if err != nil {
		t.Fatalf("Media.Update: %v", err)
	}
	if !strings.Contains(gotBody, `"name":"renamed"`) || !strings.Contains(gotBody, `"folder_id":null`) {
		t.Fatalf("expected name + explicit folder_id null in body, got %s", gotBody)
	}
}

func TestPostDraftFalseSerializes(t *testing.T) {
	var gotBody string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		fmt.Fprint(w, `{"data":{"id":"7","status":"scheduled"}}`)
	}))

	// A planned draft is scheduled with draft:false, so the false must be
	// sent (a plain bool with omitempty would drop it).
	_, err := client.Posts.Update(context.Background(), "7", &PostUpdateParams{Draft: Bool(false)})
	if err != nil {
		t.Fatalf("Posts.Update: %v", err)
	}
	if !strings.Contains(gotBody, `"draft":false`) {
		t.Fatalf("expected draft:false in body, got %s", gotBody)
	}
}

func TestPostUpdateLinkCardSerializes(t *testing.T) {
	var bodies []string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(data))
		fmt.Fprint(w, `{"data":{"id":"7","status":"scheduled"}}`)
	}))

	// An update sets the link card with link_url + link_title; the fields
	// left nil are not sent.
	_, err := client.Posts.Update(context.Background(), "7", &PostUpdateParams{
		LinkURL:   "https://example.com/blog/new-feature",
		LinkTitle: "New feature",
	})
	if err != nil {
		t.Fatalf("Posts.Update: %v", err)
	}
	if !strings.Contains(bodies[0], `"link_url":"https://example.com/blog/new-feature"`) || !strings.Contains(bodies[0], `"link_title":"New feature"`) {
		t.Fatalf("expected link_url and link_title in body, got %s", bodies[0])
	}
	if strings.Contains(bodies[0], "link_description") || strings.Contains(bodies[0], "link_thumbnail_url") {
		t.Fatalf("expected nil link fields to be omitted, got %s", bodies[0])
	}

	// omnisocials.Null removes the card.
	if _, err := client.Posts.Update(context.Background(), "7", &PostUpdateParams{LinkURL: Null}); err != nil {
		t.Fatalf("Posts.Update: %v", err)
	}
	if !strings.Contains(bodies[1], `"link_url":null`) {
		t.Fatalf("expected link_url null in body, got %s", bodies[1])
	}
}

func TestPostMediaFitSerializes(t *testing.T) {
	var gotBody string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		fmt.Fprint(w, `{"data":{"id":"8","status":"scheduled"},"warnings":[{"code":"image_fit","message":"Kept.","platform":"pinterest","media_url":"https://cdn.example.com/a.jpg","ratio":"9:16","target":"2:3","action":"kept"}]}`)
	}))

	// media_fit is a per-channel map; the update response can carry
	// image_fit warnings like a create.
	res, err := client.Posts.Update(context.Background(), "8", &PostUpdateParams{
		MediaFit: map[string]string{"instagram": "keep", "pinterest": "crop"},
	})
	if err != nil {
		t.Fatalf("Posts.Update: %v", err)
	}
	if !strings.Contains(gotBody, `"media_fit":{"instagram":"keep","pinterest":"crop"}`) {
		t.Fatalf("expected media_fit in body, got %s", gotBody)
	}
	if len(res.Warnings) != 1 || res.Warnings[0].Code != "image_fit" || res.Warnings[0].Action != "kept" || res.Warnings[0].Target != "2:3" {
		t.Fatalf("expected one image_fit warning, got %+v", res.Warnings)
	}
}

func TestPostIgnoredFieldsWarningParses(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"id":"9","status":"draft"},"warnings":[{"code":"ignored_fields","fields":["platforms"],"message":"This endpoint does not read this field, so it was ignored: platforms."}]}`)
	}))

	// A top-level body field the endpoint does not read comes back as an
	// ignored_fields warning naming it in Fields.
	res, err := client.Posts.Create(context.Background(), &PostCreateParams{
		Content:  "Hi",
		Channels: []string{"linkedin"},
	})
	if err != nil {
		t.Fatalf("Posts.Create: %v", err)
	}
	if len(res.Warnings) != 1 || res.Warnings[0].Code != "ignored_fields" {
		t.Fatalf("expected one ignored_fields warning, got %+v", res.Warnings)
	}
	if got := res.Warnings[0].Fields; len(got) != 1 || got[0] != "platforms" {
		t.Fatalf(`expected Fields ["platforms"], got %#v`, got)
	}
}

func TestMediaEntryAltTextSerialization(t *testing.T) {
	var gotBody string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		fmt.Fprint(w, `{"data":{"id":"1","status":"draft","content":"c"}}`)
	}))

	// Plain strings and MediaURLEntry values mix in one []any list.
	_, err := client.Posts.Create(context.Background(), &PostCreateParams{
		Content:  "Sunrise over the harbor",
		Channels: []string{"mastodon"},
		MediaURLs: []any{
			"https://example.com/plain.jpg",
			MediaURLEntry{URL: "https://example.com/harbor.jpg", Alt: "A sailboat at sunrise"},
		},
	})
	if err != nil {
		t.Fatalf("Posts.Create: %v", err)
	}
	if !strings.Contains(gotBody, `"https://example.com/plain.jpg"`) ||
		!strings.Contains(gotBody, `{"url":"https://example.com/harbor.jpg","alt":"A sailboat at sunrise"}`) {
		t.Fatalf("expected mixed plain + alt media_urls entries in body, got %s", gotBody)
	}

	// MediaIDEntry omits an empty Alt.
	_, err = client.Posts.Create(context.Background(), &PostCreateParams{
		Content:  "c",
		MediaIDs: []MediaIDEntry{{ID: "42"}},
	})
	if err != nil {
		t.Fatalf("Posts.Create: %v", err)
	}
	if !strings.Contains(gotBody, `"media_ids":[{"id":"42"}]`) {
		t.Fatalf("expected media_ids entry without alt in body, got %s", gotBody)
	}
}

func TestBatchAnalyticsQueryJoinsIDs(t *testing.T) {
	var gotIDs string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIDs = r.URL.Query().Get("ids")
		fmt.Fprint(w, `{"data":[{"post_id":"a","platforms":{}}],"count":1}`)
	}))

	res, err := client.Analytics.Posts(context.Background(), []string{"a", "b", "c"})
	if err != nil {
		t.Fatalf("Analytics.Posts: %v", err)
	}
	if gotIDs != "a,b,c" {
		t.Fatalf("expected ids=a,b,c, got %q", gotIDs)
	}
	if res.Count != 1 || len(res.Data) != 1 {
		t.Fatalf("unexpected batch response: %+v", res)
	}
}

func TestPostsGetApproval(t *testing.T) {
	var gotMethod, gotPath string
	body := `{"data":{"post_id":"123456","status":"rejected","workflow":{"id":"42","name":"Content approval"},"requested_by":{"id":"7d1f3c52","name":"Alex"},"requested_at":"2026-10-01T09:00:00.000Z","current_step":null,"steps":[{"order":1,"name":"Team review","require_mode":"any","status":"approved","approvers":[{"id":"2b8e6f90","name":"Sam","email":"sam@example.com","status":"approved","decided_at":"2026-10-01T10:15:00.000Z","comment":null}]},{"order":2,"name":"Client approval","require_mode":"all","status":"rejected","approvers":[{"id":"c4a09e1d","name":"Jordan","email":null,"status":"rejected","decided_at":"2026-10-01T14:30:00.000Z","comment":"The image does not match the caption"}]}],"rejection":{"by":{"id":"c4a09e1d","name":"Jordan"},"reason":"The image does not match the caption","at":"2026-10-01T14:30:00.000Z","step":2},"comments":[{"id":"5f3a2b1c","author":{"id":"c4a09e1d","name":"Jordan"},"message":"Please use the new logo","account":"instagram","created_at":"2026-10-01T14:28:00.000Z"},{"id":"1a2b3c4d","author":null,"message":"Caption edited","account":null,"created_at":"2026-09-28T22:27:30.000Z"}]}}`
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		if strings.HasSuffix(r.URL.Path, "/posts/1/approval") {
			fmt.Fprint(w, `{"data":{"post_id":"1","status":"none","workflow":null,"requested_by":null,"requested_at":null,"current_step":null,"steps":[],"rejection":null,"comments":[]}}`)
			return
		}
		fmt.Fprint(w, body)
	}))

	res, err := client.Posts.GetApproval(context.Background(), "123456")
	if err != nil {
		t.Fatalf("Posts.GetApproval: %v", err)
	}
	if gotMethod != http.MethodGet || !strings.HasSuffix(gotPath, "/posts/123456/approval") {
		t.Fatalf("expected GET /posts/123456/approval, got %s %s", gotMethod, gotPath)
	}
	review := res.Data
	if review.PostID != "123456" || review.Status != "rejected" {
		t.Fatalf("unexpected review: %+v", review)
	}
	if review.Workflow == nil || review.Workflow.ID == nil || *review.Workflow.ID != "42" {
		t.Fatalf("unexpected workflow: %+v", review.Workflow)
	}
	if review.CurrentStep != nil {
		t.Fatalf("expected nil CurrentStep, got %d", *review.CurrentStep)
	}
	if len(review.Steps) != 2 || review.Steps[1].RequireMode != "all" || review.Steps[1].Status != "rejected" {
		t.Fatalf("unexpected steps: %+v", review.Steps)
	}
	first := review.Steps[0].Approvers[0]
	if first.Comment != nil || first.DecidedAt == nil || first.Email == nil || *first.Email != "sam@example.com" {
		t.Fatalf("unexpected first approver: %+v", first)
	}
	if review.Steps[1].Approvers[0].Email != nil {
		t.Fatalf("expected nil email on the second approver")
	}
	rej := review.Rejection
	if rej == nil || rej.By.ID != "c4a09e1d" || rej.Reason == nil || *rej.Reason != "The image does not match the caption" || rej.Step == nil || *rej.Step != 2 {
		t.Fatalf("unexpected rejection: %+v", rej)
	}
	if len(review.Comments) != 2 || review.Comments[0].Account == nil || *review.Comments[0].Account != "instagram" {
		t.Fatalf("unexpected comments: %+v", review.Comments)
	}
	if review.Comments[1].Author != nil || review.Comments[1].Account != nil {
		t.Fatalf("expected nil author and account on the second comment: %+v", review.Comments[1])
	}

	none, err := client.Posts.GetApproval(context.Background(), "1")
	if err != nil {
		t.Fatalf("Posts.GetApproval (none): %v", err)
	}
	if none.Data.Status != "none" || none.Data.Workflow != nil || none.Data.RequestedBy != nil ||
		none.Data.RequestedAt != nil || none.Data.Rejection != nil ||
		len(none.Data.Steps) != 0 || len(none.Data.Comments) != 0 {
		t.Fatalf("unexpected review for a post without a workflow: %+v", none.Data)
	}
}

func TestPostsApproveRejectStepOrder(t *testing.T) {
	var gotPath, gotBody string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		gotPath, gotBody = r.URL.Path, string(raw)
		if strings.Contains(gotBody, `"step_order":1`) {
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"error":{"code":"step_changed","message":"The review is on step 2 now.","current_step_order":2}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"id":"1024","status":"in_approval","approval_status":"pending"}}`)
	}), WithMaxRetries(0))
	ctx := context.Background()

	// Old call shape: no params, no body.
	if _, err := client.Posts.Approve(ctx, "1024"); err != nil {
		t.Fatalf("Posts.Approve: %v", err)
	}
	if !strings.HasSuffix(gotPath, "/posts/1024/approve") || gotBody != "" {
		t.Fatalf("expected POST /posts/1024/approve without a body, got %s %q", gotPath, gotBody)
	}
	if _, err := client.Posts.Approve(ctx, "1024", nil); err != nil || gotBody != "" {
		t.Fatalf("nil params must send no body, got %q (err %v)", gotBody, err)
	}
	if _, err := client.Posts.Approve(ctx, "1024", &PostApproveParams{StepOrder: 2}); err != nil {
		t.Fatalf("Posts.Approve with StepOrder: %v", err)
	}
	if gotBody != `{"step_order":2}` {
		t.Fatalf("expected {\"step_order\":2}, got %q", gotBody)
	}

	if _, err := client.Posts.Reject(ctx, "1024", &PostRejectParams{Comment: "Wrong CTA link"}); err != nil {
		t.Fatalf("Posts.Reject: %v", err)
	}
	if !strings.HasSuffix(gotPath, "/posts/1024/reject") || gotBody != `{"comment":"Wrong CTA link"}` {
		t.Fatalf("unexpected reject request: %s %q", gotPath, gotBody)
	}
	if _, err := client.Posts.Reject(ctx, "1024", &PostRejectParams{Comment: "Wrong CTA link", StepOrder: 2}); err != nil {
		t.Fatalf("Posts.Reject with StepOrder: %v", err)
	}
	if gotBody != `{"comment":"Wrong CTA link","step_order":2}` {
		t.Fatalf("expected comment and step_order, got %q", gotBody)
	}

	_, err := client.Posts.Approve(ctx, "1024", &PostApproveParams{StepOrder: 1})
	apiErr := assertErrorAs[*APIError](t, err)
	if apiErr.Status != http.StatusConflict || apiErr.Code != "step_changed" {
		t.Fatalf("expected 409 step_changed, got %d %s", apiErr.Status, apiErr.Code)
	}
	body, _ := apiErr.Body.(map[string]any)
	errObj, _ := body["error"].(map[string]any)
	if errObj["current_step_order"] != float64(2) {
		t.Fatalf("expected current_step_order 2 in the body, got %v", body)
	}
}

func TestAccountsListPickPending(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[
			{"id":"facebook","platform":"facebook","username":"Sam Lee","display_name":"Sam Lee","profile_picture":null,"content_types":["post"],"status":"pick_pending","needs_reconnect":false,"pick_pending":true,"connected_at":null},
			{"id":"bluesky","platform":"bluesky","username":"sam.bsky.social","display_name":"Sam","profile_picture":null,"content_types":["post"],"status":"needs_reconnect","needs_reconnect":true,"pick_pending":false,"reauth_reason":"The sign-in could not be renewed","connected_at":null}]}`)
	}))
	res, err := client.Accounts.List(context.Background())
	if err != nil {
		t.Fatalf("Accounts.List: %v", err)
	}
	fb, bsky := res.Data[0], res.Data[1]
	if fb.Status != "pick_pending" || !fb.PickPending || fb.NeedsReconnect {
		t.Fatalf("unexpected Facebook account: %+v", fb)
	}
	if bsky.Status != "needs_reconnect" || !bsky.NeedsReconnect || bsky.PickPending {
		t.Fatalf("unexpected Bluesky account: %+v", bsky)
	}
}

func TestPinterestListProducts(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	body := `{"products":[{"pin_id":"813744226420795884","title":"Blue ribbed top","description":null,
		"link":"https://shop.example.com/products/blue-ribbed-top","image_url":null,
		"price":24.99,"currency":"EUR","availability":"IN_STOCK","item_id":"TOP-BLUE-M"}],
		"bookmark":"next-page","source":"catalog","catalog_access":true,
		"product_groups":[{"id":"443727193917","name":"All Products"}],"product_group_id":"443727193917"}`
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
		fmt.Fprint(w, body)
	}))

	res, err := client.Pinterest.ListProducts(context.Background(), &PinterestProductListParams{
		Source: "catalog", ProductGroupID: "443727193917", Bookmark: "abc", PageSize: 50,
	})
	if err != nil {
		t.Fatalf("Pinterest.ListProducts: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/pinterest/products" {
		t.Fatalf("expected GET /pinterest/products, got %s %s", gotMethod, gotPath)
	}
	if gotQuery != "bookmark=abc&page_size=50&product_group_id=443727193917&source=catalog" {
		t.Fatalf("unexpected query string %q", gotQuery)
	}
	if res.Error != nil || len(res.Products) != 1 {
		t.Fatalf("unexpected response: %+v", res)
	}
	product := res.Products[0]
	if product.PinID != "813744226420795884" || product.Title == nil || *product.Title != "Blue ribbed top" ||
		product.Description != nil || product.Price == nil || *product.Price != 24.99 ||
		product.Currency == nil || *product.Currency != "EUR" || product.ItemID == nil || *product.ItemID != "TOP-BLUE-M" {
		t.Fatalf("unexpected product: %+v", product)
	}
	if res.Bookmark == nil || *res.Bookmark != "next-page" || res.Source != "catalog" || !res.CatalogAccess ||
		len(res.ProductGroups) != 1 || res.ProductGroups[0].ID != "443727193917" ||
		res.ProductGroupID == nil || *res.ProductGroupID != "443727193917" {
		t.Fatalf("unexpected list fields: %+v", res)
	}

	// A list that could not be read is HTTP 200 with an error object and no
	// products. Nil params send no query.
	body = `{"error":{"code":"pinterest_catalog_access_required","message":"Connect the catalog."},"catalog_access":false}`
	res, err = client.Pinterest.ListProducts(context.Background(), nil)
	if err != nil {
		t.Fatalf("Pinterest.ListProducts (error envelope): %v", err)
	}
	if gotQuery != "" {
		t.Fatalf("expected no query for nil params, got %q", gotQuery)
	}
	if res.Error == nil || res.Error.Code != "pinterest_catalog_access_required" || res.Products != nil || res.CatalogAccess {
		t.Fatalf("unexpected error envelope: %+v", res)
	}
}

func TestPinterestValidateProduct(t *testing.T) {
	var gotPath, gotID string
	body := `{"valid":true,"pin_id":"813744226420795884","title":"Blue ribbed top","link":null,"image_url":null}`
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotID = r.URL.Path, r.URL.Query().Get("id")
		fmt.Fprint(w, body)
	}))

	link := "https://www.pinterest.com/pin/813744226420795884/"
	res, err := client.Pinterest.ValidateProduct(context.Background(), link)
	if err != nil {
		t.Fatalf("Pinterest.ValidateProduct: %v", err)
	}
	if gotPath != "/pinterest/products/validate" || gotID != link {
		t.Fatalf("unexpected request: path %q, id %q", gotPath, gotID)
	}
	if !res.Valid || res.PinID == nil || *res.PinID != "813744226420795884" || res.Title == nil || res.Link != nil || res.Unverified {
		t.Fatalf("unexpected response: %+v", res)
	}

	body = `{"valid":false,"pin_id":"813744226420795884","unverified":true,"reason":"Pinterest did not answer."}`
	res, err = client.Pinterest.ValidateProduct(context.Background(), "813744226420795884")
	if err != nil {
		t.Fatalf("Pinterest.ValidateProduct (unverified): %v", err)
	}
	if res.Valid || !res.Unverified || res.Reason == nil || *res.Reason != "Pinterest did not answer." {
		t.Fatalf("unexpected unverified response: %+v", res)
	}
}

// TestAllServiceMethodsExist is a compile-time inventory of the full method
// surface: 46 endpoint methods + GET /health + the webhook verify helper.
func TestAutomationsListEvents(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	body := `{"data":[{"id":"1","automation_id":"100000004","kind":"comment","outcome":"sent","reason":null,
		"reason_label":null,"person":{"id":"1784","username":"jane"},"trigger_id":"1789","trigger_text":"guide please",
		"message":"Here is the guide","public_reply":"Sent you a DM!","platform_message_id":"m_1",
		"created_at":"2026-10-10T21:33:34.341Z","sent_at":"2026-10-10T21:33:35.000Z"}],
		"counts":{"sent":12,"skipped":3},"pagination":{"total":15,"limit":25,"offset":0,"has_more":false}}`
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
		fmt.Fprint(w, body)
	}))

	res, err := client.Automations.ListEvents(context.Background(), "100000004", &AutomationEventListParams{
		Outcome: "sent", Limit: 25,
	})
	if err != nil {
		t.Fatalf("Automations.ListEvents: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/automations/100000004/events" {
		t.Fatalf("expected GET /automations/100000004/events, got %s %s", gotMethod, gotPath)
	}
	if gotQuery != "limit=25&outcome=sent" {
		t.Fatalf("unexpected query string %q", gotQuery)
	}
	// The events response is not the plain list envelope: counts per outcome
	// sit next to data and pagination.
	if res.Counts["sent"] != 12 || res.Counts["skipped"] != 3 || res.Pagination == nil || res.Pagination.Total != 15 {
		t.Fatalf("unexpected counts / pagination: %+v", res)
	}
	if len(res.Data) != 1 {
		t.Fatalf("expected one event, got %+v", res.Data)
	}
	event := res.Data[0]
	if event.Kind != "comment" || event.Outcome != "sent" || event.Reason != nil ||
		event.Person == nil || event.Person.Username == nil || *event.Person.Username != "jane" ||
		event.Message == nil || *event.Message != "Here is the guide" || event.SentAt == nil {
		t.Fatalf("unexpected event: %+v", event)
	}
}

func TestPostCommentDMAutomationSerializes(t *testing.T) {
	var gotBody string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		fmt.Fprint(w, `{"data":{"id":"9","status":"scheduled","comment_dm_automation":{"id":"100000004",
			"type":"comment_to_dm","platform":"instagram","status":"active","name":null,"post_id":"9",
			"instagram_media_id":null,"post":null,"trigger":{"kinds":["comment"],"scope":"post","keywords":["guide"],"match":"word"},
			"actions":{"dm":{"text":"Here is the guide"}},"limits":{"max_sends":500,"stop_at":null},
			"stats":{"matched":0,"sent":0,"skipped":0,"failed":0,"last_event_at":null},"created_at":"c","updated_at":"u"}}}`)
	}))

	res, err := client.Posts.Create(context.Background(), &PostCreateParams{
		Content:  "Comment GUIDE",
		Channels: []string{"instagram"},
		CommentDMAutomation: &CommentDMAutomationInput{
			Trigger: &CommentDMAutomationTrigger{Keywords: []string{"guide"}, Match: "word"},
			Actions: AutomationActions{DM: AutomationDM{Text: "Here is the guide"}},
			Limits:  &AutomationLimits{MaxSends: Int(500)},
		},
	})
	if err != nil {
		t.Fatalf("Posts.Create: %v", err)
	}
	want := `"comment_dm_automation":{"trigger":{"keywords":["guide"],"match":"word"},"actions":{"dm":{"text":"Here is the guide"}},"limits":{"max_sends":500}}`
	if !strings.Contains(gotBody, want) {
		t.Fatalf("expected the automation in the body, got %s", gotBody)
	}
	auto := res.Data.CommentDMAutomation
	if auto == nil || auto.ID != "100000004" || auto.Post != nil || auto.Name != nil ||
		auto.Trigger.Scope == nil || *auto.Trigger.Scope != "post" ||
		auto.Limits.MaxSends == nil || *auto.Limits.MaxSends != 500 || auto.Limits.StopAt != nil {
		t.Fatalf("unexpected automation on the post: %+v", auto)
	}

	// On update, omnisocials.Null removes the automation.
	if _, err := client.Posts.Update(context.Background(), "9", &PostUpdateParams{CommentDMAutomation: Null}); err != nil {
		t.Fatalf("Posts.Update: %v", err)
	}
	if !strings.Contains(gotBody, `"comment_dm_automation":null`) {
		t.Fatalf("expected an explicit comment_dm_automation null in body, got %s", gotBody)
	}
}

func TestAutomationsFacebook(t *testing.T) {
	var gotMethod, gotQuery, gotBody string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotMethod, gotQuery, gotBody = r.Method, r.URL.RawQuery, string(data)
		item := `{"id":"100000005","type":"comment_to_dm","platform":"facebook","status":"active","name":null,
			"post_id":null,"instagram_media_id":null,"facebook_post_id":"111_222",
			"post":{"source":"facebook","id":"111_222","caption":"Comment GUIDE","thumbnail_url":null,"permalink":null,"media_type":null},
			"trigger":{"kinds":["comment"],"scope":"post","keywords":["guide"],"match":"word"},
			"actions":{"dm":{"text":"Here is the guide"}},"limits":{"max_sends":null,"stop_at":null},
			"stats":{"matched":0,"sent":0,"skipped":0,"failed":0,"last_event_at":null},"created_at":"c","updated_at":"u"}`
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"data":[`+item+`]}`)
			return
		}
		fmt.Fprint(w, `{"data":`+item+`}`)
	}))

	list, err := client.Automations.List(context.Background(), &AutomationListParams{Platform: "facebook"})
	if err != nil {
		t.Fatalf("Automations.List: %v", err)
	}
	if gotMethod != http.MethodGet || gotQuery != "platform=facebook" {
		t.Fatalf("expected GET with platform=facebook, got %s %q", gotMethod, gotQuery)
	}
	if len(list.Data) != 1 || list.Data[0].Platform != "facebook" || list.Data[0].InstagramMediaID != nil ||
		list.Data[0].FacebookPostID == nil || *list.Data[0].FacebookPostID != "111_222" ||
		list.Data[0].Post == nil || list.Data[0].Post.Source != "facebook" {
		t.Fatalf("unexpected Facebook automation: %+v", list.Data)
	}

	if _, err := client.Automations.Create(context.Background(), &AutomationCreateParams{
		Platform:       "facebook",
		FacebookPostID: "111_222",
		Trigger:        &AutomationTriggerInput{Keywords: []string{"guide"}},
		Actions:        AutomationActions{DM: AutomationDM{Text: "Here is the guide"}},
	}); err != nil {
		t.Fatalf("Automations.Create: %v", err)
	}
	if !strings.Contains(gotBody, `"platform":"facebook"`) || !strings.Contains(gotBody, `"facebook_post_id":"111_222"`) ||
		strings.Contains(gotBody, "instagram_media_id") {
		t.Fatalf("unexpected create body %s", gotBody)
	}
}

func TestPostCommentDMAutomationPlatforms(t *testing.T) {
	var gotBody string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		fmt.Fprint(w, `{"data":{"id":"9","status":"scheduled","comment_dm_automation":{"id":"100000004",
			"type":"comment_to_dm","platform":"instagram","status":"active","name":null,"post_id":"9",
			"instagram_media_id":null,"facebook_post_id":null,"post":null,
			"trigger":{"kinds":["comment"],"scope":"post","keywords":["guide"],"match":"word"},
			"actions":{"dm":{"text":"Here is the guide"}},"limits":{"max_sends":null,"stop_at":null},
			"stats":{"matched":0,"sent":0,"skipped":0,"failed":0,"last_event_at":null},"created_at":"c","updated_at":"u",
			"platforms":["instagram","facebook"],
			"automations":[{"id":"100000004","platform":"instagram","status":"active"},{"id":"100000005","platform":"facebook","status":"active"}]}}}`)
	}))

	res, err := client.Posts.Create(context.Background(), &PostCreateParams{
		Content:  "Comment GUIDE",
		Channels: []string{"instagram", "facebook"},
		CommentDMAutomation: &CommentDMAutomationInput{
			Trigger:   &CommentDMAutomationTrigger{Keywords: []string{"guide"}},
			Actions:   AutomationActions{DM: AutomationDM{Text: "Here is the guide"}},
			Platforms: []string{"instagram", "facebook"},
		},
	})
	if err != nil {
		t.Fatalf("Posts.Create: %v", err)
	}
	if !strings.Contains(gotBody, `"platforms":["instagram","facebook"]`) {
		t.Fatalf("expected platforms in the body, got %s", gotBody)
	}
	auto := res.Data.CommentDMAutomation
	if auto == nil || len(auto.Platforms) != 2 || auto.Platforms[1] != "facebook" ||
		len(auto.Automations) != 2 || auto.Automations[1].ID != "100000005" || auto.Automations[1].Platform != "facebook" {
		t.Fatalf("unexpected automations on the post: %+v", auto)
	}
}

func TestAllServiceMethodsExist(t *testing.T) {
	client, err := NewClient(WithAPIKey("omsk_test_key"))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	methods := []any{
		// Health
		client.Health,
		// Posts (8)
		client.Posts.List, client.Posts.Get, client.Posts.RecentPlatform,
		client.Posts.Create, client.Posts.CreateAndPublish, client.Posts.Update,
		client.Posts.Delete, client.Posts.Publish,
		// Posts: approval (3)
		client.Posts.Approve, client.Posts.Reject, client.Posts.GetApproval,
		// Media (9)
		client.Media.List, client.Media.Get, client.Media.Upload,
		client.Media.UploadFromURL, client.Media.UploadFromBase64,
		client.Media.CreateUploadURL, client.Media.Check, client.Media.Update,
		client.Media.Delete,
		// Folders (4)
		client.Folders.List, client.Folders.Create, client.Folders.Update,
		client.Folders.Delete,
		// Hashtag sets (5)
		client.HashtagSets.List, client.HashtagSets.Get, client.HashtagSets.Create,
		client.HashtagSets.Update, client.HashtagSets.Delete,
		// Saved texts (5)
		client.SavedTexts.List, client.SavedTexts.Get, client.SavedTexts.Create,
		client.SavedTexts.Update, client.SavedTexts.Delete,
		// Calendar notes (5)
		client.CalendarNotes.List, client.CalendarNotes.Get, client.CalendarNotes.Create,
		client.CalendarNotes.Update, client.CalendarNotes.Delete,
		// Accounts (2)
		client.Accounts.List, client.Accounts.Get,
		// Analytics (5)
		client.Analytics.Post, client.Analytics.Posts, client.Analytics.Overview,
		client.Analytics.Accounts, client.Analytics.BestTimes,
		// Locations (2)
		client.Locations.Search, client.Locations.Validate,
		// Instagram (1)
		client.Instagram.Lookup,
		// Pinterest (2)
		client.Pinterest.ListProducts, client.Pinterest.ValidateProduct,
		// Automations (6)
		client.Automations.List, client.Automations.Get, client.Automations.Create,
		client.Automations.Update, client.Automations.Delete, client.Automations.ListEvents,
		// Ads (16)
		client.Ads.ListAccounts, client.Ads.Capabilities, client.Ads.List, client.Ads.Get,
		client.Ads.Boost, client.Ads.BoostMulti, client.Ads.Update,
		client.Ads.Activate, client.Ads.ActivateMulti, client.Ads.Pause, client.Ads.Resume,
		client.Ads.Delete, client.Ads.Overview, client.Ads.Suggestions,
		client.Ads.ResearchKeywords, client.Ads.KeywordMetrics,
		// Ads drafts (7)
		client.Ads.Drafts.Defaults, client.Ads.Drafts.Create, client.Ads.Drafts.Get,
		client.Ads.Drafts.Update, client.Ads.Drafts.Delete, client.Ads.Drafts.AttachAccount,
		client.Ads.Drafts.Launch,
		// Webhooks (6)
		client.Webhooks.List, client.Webhooks.Get, client.Webhooks.Create,
		client.Webhooks.Update, client.Webhooks.Delete, client.Webhooks.RotateSecret,
		// Webhook signature verification
		VerifyWebhookSignature,
	}
	for i, m := range methods {
		if m == nil {
			t.Fatalf("method %d in the inventory is nil", i)
		}
	}
}

func TestInboxMessageDecodesEveryAttachment(t *testing.T) {
	var m InboxMessage
	err := json.Unmarshal([]byte(`{"id":"501","attachment":{"url":"https://cdn.test/a.jpg","type":"image"},
		"attachments":[{"url":"https://cdn.test/a.jpg","type":"image","thumbnail_url":null},
		{"url":"https://cdn.test/b.mp4","type":"video","thumbnail_url":"https://cdn.test/b.jpg"}]}`), &m)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(m.Attachments) != 2 || m.Attachments[1].Type != "video" {
		t.Fatalf("expected two attachments, the second a video, got %+v", m.Attachments)
	}
	if m.Attachments[1].ThumbnailURL == nil || *m.Attachments[1].ThumbnailURL != "https://cdn.test/b.jpg" {
		t.Fatalf("expected the video's still, got %+v", m.Attachments[1].ThumbnailURL)
	}
	if m.Attachments[0].ThumbnailURL != nil {
		t.Fatalf("a photo has no still, got %v", *m.Attachments[0].ThumbnailURL)
	}
	if m.Attachment == nil || m.Attachment.URL != "https://cdn.test/a.jpg" {
		t.Fatalf("attachment must stay the first file, got %+v", m.Attachment)
	}
}

func TestInboxLikePostsTheLikeFlag(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotMethod, gotPath, gotBody = r.Method, r.URL.EscapedPath(), string(data)
		fmt.Fprint(w, `{"data":{"id":"123","conversation_id":"fb_comment_1","platform":"facebook","type":"comment",
			"direction":"incoming","text":"Nice","timestamp":"t","is_read":true,"is_replied":false,
			"reaction":null,"parent_comment_id":null,"hidden":false,"liked":true,"permalink":null,
			"attachment":null,"sender":{"id":"1","username":"a","name":"A","profile_picture":null},"post":null}}`)
	}))

	res, err := client.Inbox.Like(context.Background(), "123", true)
	if err != nil {
		t.Fatalf("Inbox.Like: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/inbox/messages/123/like" || gotBody != `{"like":true}` {
		t.Fatalf("unexpected request %s %s %s", gotMethod, gotPath, gotBody)
	}
	if res.Data.Liked == nil || !*res.Data.Liked {
		t.Fatalf("expected Liked true, got %+v", res.Data.Liked)
	}

	if _, err := client.Inbox.Like(context.Background(), "123", false); err != nil {
		t.Fatalf("Inbox.Like(false): %v", err)
	}
	if gotBody != `{"like":false}` {
		t.Fatalf("unlike must send like false, got %s", gotBody)
	}
}
