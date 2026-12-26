package omnisocials

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sync"
	"testing"
	"time"
)

// The calls that create or publish a post send one Idempotency-Key on every
// attempt, so a retry after a timeout gets the answer of the first attempt and
// a slow post is never sent out twice.

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type scriptedAnswer struct {
	status     int
	code       string // the error code; empty answers a post
	retryAfter string
	lost       bool // the connection closes without an answer
}

var (
	lostAnswer  = scriptedAnswer{lost: true}
	postCreated = scriptedAnswer{status: http.StatusCreated}
	stillRuns   = scriptedAnswer{status: http.StatusConflict, code: "idempotency_in_progress", retryAfter: "1"}
)

// scriptedAPI answers the requests with a list (the last one repeats) and
// writes down their Idempotency-Key.
type scriptedAPI struct {
	mu      sync.Mutex
	answers []scriptedAnswer
	keys    []string
}

func (s *scriptedAPI) reset(answers ...scriptedAnswer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers, s.keys = answers, nil
}

func (s *scriptedAPI) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.keys...)
}

func (s *scriptedAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.keys = append(s.keys, r.Header.Get("Idempotency-Key"))
	answer := s.answers[0]
	if len(s.answers) > 1 {
		s.answers = s.answers[1:]
	}
	s.mu.Unlock()
	if answer.lost {
		panic(http.ErrAbortHandler)
	}
	// No kept connection: the Go transport itself sends a request with an
	// Idempotency-Key again when a reused connection breaks.
	w.Header().Set("Connection", "close")
	if answer.retryAfter != "" {
		w.Header().Set("Retry-After", answer.retryAfter)
	}
	w.WriteHeader(answer.status)
	if answer.code != "" {
		fmt.Fprintf(w, `{"error":{"code":%q,"message":"no"}}`, answer.code)
		return
	}
	fmt.Fprint(w, `{"data":{"id":"9001","status":"scheduled"}}`)
}

// postCalls runs fn once for every call that creates or publishes a post.
func postCalls(t *testing.T, client *Client, fn func(t *testing.T, call func() (*ItemResponse[Post], error))) {
	t.Helper()
	ctx := context.Background()
	params := &PostCreateParams{Content: "Hello", Channels: []string{"instagram"}}
	for name, call := range map[string]func() (*ItemResponse[Post], error){
		"Create":           func() (*ItemResponse[Post], error) { return client.Posts.Create(ctx, params) },
		"CreateAndPublish": func() (*ItemResponse[Post], error) { return client.Posts.CreateAndPublish(ctx, params) },
		"Publish":          func() (*ItemResponse[Post], error) { return client.Posts.Publish(ctx, "9001") },
	} {
		t.Run(name, func(t *testing.T) { fn(t, call) })
	}
}

func assertOneKey(t *testing.T, keys []string, requests int) {
	t.Helper()
	if len(keys) != requests {
		t.Fatalf("expected %d requests, got %d", requests, len(keys))
	}
	for _, key := range keys {
		if !uuidV4.MatchString(key) || key != keys[0] {
			t.Fatalf("every attempt must send the same Idempotency-Key (a UUID v4), got %q", keys)
		}
	}
}

func TestPostCallsSendOneKeyOnEveryAttempt(t *testing.T) {
	api := &scriptedAPI{}
	client := newTestClient(t, api, WithMaxRetries(2))
	postCalls(t, client, func(t *testing.T, call func() (*ItemResponse[Post], error)) {
		api.reset(lostAnswer, scriptedAnswer{status: 503, code: "storage_unavailable", retryAfter: "0"}, postCreated)
		res, err := call()
		if err != nil || res.Data.ID != "9001" {
			t.Fatalf("expected the post, got %+v, %v", res, err)
		}
		first := api.seen()
		assertOneKey(t, first, 3)

		api.reset(postCreated)
		if _, err := call(); err != nil {
			t.Fatal(err)
		}
		if next := api.seen(); next[0] == first[0] {
			t.Fatal("the next call must get its own key")
		}
	})
}

func TestPostCallsWaitForTheFirstAttempt(t *testing.T) {
	api := &scriptedAPI{}
	client := newTestClient(t, api, WithMaxRetries(1))
	postCalls(t, client, func(t *testing.T, call func() (*ItemResponse[Post], error)) {
		t.Helper()
		// Two waits with one retry: asking for the answer is not a retry.
		api.reset(lostAnswer, stillRuns, stillRuns, postCreated)
		res, err := call()
		if err != nil || res.Data.ID != "9001" {
			t.Fatalf("expected the answer of the first attempt, got %+v, %v", res, err)
		}
		assertOneKey(t, api.seen(), 4)
	})
}

func TestInProgressWaitEndsAfterTwoMinutes(t *testing.T) {
	for _, tc := range []struct {
		name          string
		retryAfter    time.Duration
		hasRetryAfter bool
		first         time.Duration
		waits         int
	}{
		{"what the API sends", 5 * time.Second, true, 5 * time.Second, 24},
		{"no Retry-After", 0, false, 5 * time.Second, 24},
		{"at least a second", 0, true, time.Second, 120},
		{"at most 30 seconds", time.Hour, true, 30 * time.Second, 4},
	} {
		waited, waits := time.Duration(0), 0
		if first := inProgressWait(tc.retryAfter, tc.hasRetryAfter, 0); first != tc.first {
			t.Errorf("%s: expected a first wait of %s, got %s", tc.name, tc.first, first)
		}
		for wait := inProgressWait(tc.retryAfter, tc.hasRetryAfter, waited); wait > 0; wait = inProgressWait(tc.retryAfter, tc.hasRetryAfter, waited) {
			waited += wait
			waits++
		}
		if waited != 2*time.Minute || waits != tc.waits {
			t.Errorf("%s: expected %d waits of 2m in total, got %d of %s", tc.name, tc.waits, waits, waited)
		}
	}
}

func TestPostCallsAreNotSentAgainAfterA500(t *testing.T) {
	api := &scriptedAPI{}
	client := newTestClient(t, api, WithMaxRetries(2))
	postCalls(t, client, func(t *testing.T, call func() (*ItemResponse[Post], error)) {
		// The post can be saved, and the API keeps no key for an error answer.
		api.reset(scriptedAnswer{status: 500, code: "internal_error", retryAfter: "0"})
		_, err := call()
		assertErrorAs[*ServerError](t, err)
		if got := len(api.seen()); got != 1 {
			t.Fatalf("expected 1 request, got %d", got)
		}

		api.reset(scriptedAnswer{status: 409, code: "media_processing", retryAfter: "0"})
		_, err = call()
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Code != "media_processing" {
			t.Fatalf("expected media_processing, got %v", err)
		}
		if got := len(api.seen()); got != 1 {
			t.Fatalf("another 409 must not be sent again, got %d requests", got)
		}
	})
}

func TestOtherCallsSendNoKey(t *testing.T) {
	api := &scriptedAPI{}
	client := newTestClient(t, api, WithMaxRetries(1))
	api.reset(scriptedAnswer{status: 500, code: "internal_error", retryAfter: "0"}, postCreated)
	if _, err := client.Posts.Update(context.Background(), "9001", &PostUpdateParams{Content: "Hello again"}); err != nil {
		t.Fatal(err)
	}
	if keys := api.seen(); len(keys) != 2 || keys[0] != "" || keys[1] != "" {
		t.Fatalf("an update sends no key and is retried after a 500, got %q", keys)
	}
}
