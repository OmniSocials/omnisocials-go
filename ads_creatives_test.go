package omnisocials

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
)

const testAdCreativeReady = `{"id":"7f1c2e9a-0000-4000-8000-000000000001","batch_id":"b0000000-0000-4000-8000-000000000001",
	"version":1,"ad_type":"carousel","type_name":"How-to","example_id":null,"status":"ready","asset":"carousel",
	"media":{"kind":"carousel","url":"https://cdn.example.com/c1.png","width":1080,"height":1350,
		"cards":[{"url":"https://cdn.example.com/c1.png","width":1080,"height":1350,"library_id":"lib-1"},
			{"url":"https://cdn.example.com/c2.png","width":1080,"height":1350,"library_id":"lib-2"}],
		"library_ids":["lib-1","lib-2"]},
	"ad_text":{"primary_text":"Three steps to a calmer week","headline":"Plan in 10 minutes"},
	"brief":"Show how to plan a week","error":null,"credits":1,"source":"api","created_at":"2026-12-01T10:00:00.000Z"}`

const testAdCreativeMaking = `{"id":"7f1c2e9a-0000-4000-8000-000000000002","batch_id":"b0000000-0000-4000-8000-000000000001",
	"version":2,"ad_type":"testimonial","type_name":"Customer story","example_id":"ex-1","status":"making","asset":"video",
	"media":null,"ad_text":null,"brief":null,"error":null,"credits":1,"source":"api","created_at":"2026-12-01T10:00:00.000Z"}`

func TestAdsCreativesRequests(t *testing.T) {
	var requests []capturedRequest
	var queries []string
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captureAll(t, &requests, r)
		queries = append(queries, r.URL.RawQuery)
		switch {
		case r.URL.Path == "/ads/creatives/types":
			fmt.Fprint(w, `{"data":{"items":[{"id":"ex-1","ad_type":"testimonial"}],"taxonomy":{"ad_types":[]},
				"makes":{"testimonial":{"asset":"image","ratio":"4:5","needs_picture":true,"facts":true,"cards":null},
					"carousel":{"asset":"carousel","ratio":"4:5","needs_picture":false,"facts":false,"cards":4}},
				"briefs":{"testimonial":"Customer: [name]"},"blocked":{"testimonial":null,"carousel":"pictures_not_configured"},
				"brand":{"name":"Acme"},"pricing":{"versions_per_make":3,"credits_per_version":1,"credits_per_make":3}}}`)
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"data":{"batch_id":"b0000000-0000-4000-8000-000000000001","credits_used":3,"creatives":[`+testAdCreativeMaking+`]}}`)
		case r.Method == http.MethodDelete:
			fmt.Fprint(w, `{"data":{"removed":true}}`)
		case r.URL.Path == "/ads/creatives":
			fmt.Fprint(w, `{"data":{"creatives":[`+testAdCreativeReady+`,`+testAdCreativeMaking+`],"next_before":"2026-12-01T10:00:00.000Z"}}`)
		default:
			fmt.Fprint(w, `{"data":`+testAdCreativeReady+`}`)
		}
	}), WithMaxRetries(0))
	ctx := context.Background()

	types, err := client.Ads.Creatives.Types(ctx)
	if err != nil {
		t.Fatalf("Ads.Creatives.Types: %v", err)
	}
	carousel := types.Data.Makes["carousel"]
	if carousel.Asset != "carousel" || carousel.Cards == nil || *carousel.Cards != 4 || !types.Data.Makes["testimonial"].Facts ||
		types.Data.Blocked["testimonial"] != nil || types.Data.Blocked["carousel"] == nil ||
		*types.Data.Blocked["carousel"] != "pictures_not_configured" || types.Data.Pricing.CreditsPerMake != 3 ||
		types.Data.Briefs["testimonial"] != "Customer: [name]" || len(types.Data.Items) != 1 {
		t.Fatalf("unexpected types: %+v", types.Data)
	}

	made, err := client.Ads.Creatives.Make(ctx, &AdCreativeMakeParams{AdType: "testimonial", Brief: "Customer: Sanne, Bakery Jansen"})
	if err != nil {
		t.Fatalf("Ads.Creatives.Make: %v", err)
	}
	if made.Data.CreditsUsed != 3 || made.Data.BatchID == "" || len(made.Data.Creatives) != 1 ||
		made.Data.Creatives[0].Status != "making" || made.Data.Creatives[0].Media != nil ||
		made.Data.Creatives[0].ExampleID == nil || *made.Data.Creatives[0].ExampleID != "ex-1" {
		t.Fatalf("unexpected make result: %+v", made.Data)
	}

	list, err := client.Ads.Creatives.List(ctx, &AdCreativeListParams{BatchID: made.Data.BatchID, Limit: 60})
	if err != nil {
		t.Fatalf("Ads.Creatives.List: %v", err)
	}
	if len(list.Data.Creatives) != 2 || list.Data.NextBefore == nil || *list.Data.NextBefore != "2026-12-01T10:00:00.000Z" {
		t.Fatalf("unexpected list: %+v", list.Data)
	}
	if _, err := client.Ads.Creatives.List(ctx, nil); err != nil {
		t.Fatalf("Ads.Creatives.List(nil): %v", err)
	}

	got, err := client.Ads.Creatives.Get(ctx, "id/1")
	if err != nil {
		t.Fatalf("Ads.Creatives.Get: %v", err)
	}
	c := got.Data
	if c.Status != "ready" || c.Media == nil || c.Media.Kind != "carousel" || len(c.Media.Cards) != 2 ||
		c.Media.Cards[1].LibraryID != "lib-2" || len(c.Media.LibraryIDs) != 2 || c.Media.DurationS != nil ||
		c.AdText == nil || c.AdText.Headline != "Plan in 10 minutes" || c.ExampleID != nil || c.Error != nil ||
		c.Brief == nil || c.Credits != 1 || c.Source != "api" || c.Version != 1 {
		t.Fatalf("unexpected creative: %+v", c)
	}

	removed, err := client.Ads.Creatives.Delete(ctx, "7f1c2e9a-0000-4000-8000-000000000001")
	if err != nil {
		t.Fatalf("Ads.Creatives.Delete: %v", err)
	}
	if !removed.Data.Removed {
		t.Fatalf("unexpected delete result: %+v", removed.Data)
	}

	want := []struct{ method, path, query string }{
		{http.MethodGet, "/ads/creatives/types", ""},
		{http.MethodPost, "/ads/creatives", ""},
		{http.MethodGet, "/ads/creatives", "batch_id=b0000000-0000-4000-8000-000000000001&limit=60"},
		{http.MethodGet, "/ads/creatives", ""},
		{http.MethodGet, "/ads/creatives/id%2F1", ""},
		{http.MethodDelete, "/ads/creatives/7f1c2e9a-0000-4000-8000-000000000001", ""},
	}
	if len(requests) != len(want) {
		t.Fatalf("expected %d requests, got %d", len(want), len(requests))
	}
	for i, w := range want {
		if requests[i].method != w.method || requests[i].path != w.path || queries[i] != w.query {
			t.Fatalf("request %d: expected %s %s?%s, got %s %s?%s", i, w.method, w.path, w.query,
				requests[i].method, requests[i].path, queries[i])
		}
	}
	if fmt.Sprint(requests[1].body) != "map[ad_type:testimonial brief:Customer: Sanne, Bakery Jansen]" {
		t.Fatalf("unexpected make body %v", requests[1].body)
	}
	if requests[5].body != nil {
		t.Fatalf("delete sends no body, got %v", requests[5].body)
	}
}

// A make costs credits and may have started when the API answers 5xx, so it
// is sent exactly once; a 429 is retried; a read is retried after a 5xx.
func TestAdsCreativesMakeRetryRules(t *testing.T) {
	var calls atomic.Int32
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, `{"error":{"code":"bad_gateway","message":"upstream"}}`)
	}), WithMaxRetries(2))
	_, err := client.Ads.Creatives.Make(context.Background(), &AdCreativeMakeParams{AdType: "offer"})
	assertErrorAs[*ServerError](t, err)
	if got := calls.Load(); got != 1 {
		t.Fatalf("Creatives.Make must be sent once after a 502, got %d attempts", got)
	}

	calls.Store(0)
	limited := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"code":"rate_limit_exceeded","message":"slow down"}}`)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"data":{"batch_id":"b-1","credits_used":3,"creatives":[]}}`)
	}), WithMaxRetries(2))
	if _, err := limited.Ads.Creatives.Make(context.Background(), &AdCreativeMakeParams{AdType: "offer"}); err != nil {
		t.Fatalf("expected the 429 to be retried, got: %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("expected 2 attempts after a 429, got %d", got)
	}

	calls.Store(0)
	flaky := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusBadGateway)
			fmt.Fprint(w, `{"error":{"code":"bad_gateway","message":"upstream"}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"creatives":[],"next_before":null}}`)
	}), WithMaxRetries(1))
	list, err := flaky.Ads.Creatives.List(context.Background(), &AdCreativeListParams{BatchID: "b-1"})
	if err != nil {
		t.Fatalf("expected the read to be retried, got: %v", err)
	}
	if got := calls.Load(); got != 2 || list.Data.NextBefore != nil || len(list.Data.Creatives) != 0 {
		t.Fatalf("expected 2 attempts and an empty last page, got %d, %+v", got, list.Data)
	}
}
