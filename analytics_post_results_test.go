package omnisocials

import (
	"context"
	"net/http"
	"testing"
)

// One post's numbers since 2026-12-05: next to Platforms, the post page's
// numbers (the post, Totals, PlatformTotals, BlockedPlatforms, Checks,
// LastCheckedAt, Series) decode into typed fields.
const postResultsAnswer = `{"data":{"post_id":"42","platforms":{"instagram":{"platform":"instagram","platform_post_id":"ig1","metrics":{"views":1000,"likes":40,"comments":5,"shares":3},"thread_parts":1,"collected_at":"2026-12-02T09:00:00Z"},"facebook":{"platform":"facebook","platform_post_id":"fb1","metrics":{"likes":12},"thread_parts":1,"collected_at":"2026-12-01T11:00:09Z"}},"post":{"id":"42","type":"reel","text":"Five layouts for a calm feed","picture":"https://cdn.example.com/cover.jpg","video":true,"video_url":null,"channels":["instagram","facebook"],"published_at":"2026-12-01T09:00:00.000Z","app_url":"https://app.omnisocials.com/posts/42","post_urls":{"instagram":"https://www.instagram.com/reel/abc/"}},"totals":{"views":1000,"likes":52,"comments":5,"shares":3,"engagements":60,"engagement_rate":4.8},"platform_totals":{"instagram":{"views":1000,"likes":40,"comments":5,"shares":3,"engagements":48,"engagement_rate":4.8},"facebook":{"views":0,"likes":12,"comments":0,"shares":0,"engagements":12,"engagement_rate":0}},"blocked_platforms":["facebook"],"checks":2,"last_checked_at":"2026-12-02T09:00:00.000Z","series":[{"checked_at":"2026-12-01T11:00:09.000Z","views":800,"likes":42,"comments":4,"shares":0,"engagements":46,"engagement_rate":4.25,"platforms":{"instagram":{"views":800,"likes":30,"comments":4,"shares":0,"engagements":34},"facebook":{"views":0,"likes":12,"comments":0,"shares":0,"engagements":12}}},{"checked_at":"2026-12-02T09:00:00.000Z","views":1000,"likes":52,"comments":5,"shares":3,"engagements":60,"engagement_rate":4.8,"platforms":{"instagram":{"views":1000,"likes":40,"comments":5,"shares":3,"engagements":48},"facebook":{"views":0,"likes":12,"comments":0,"shares":0,"engagements":12}}}]}}`

func TestAnalyticsPostDecodesThePostPageNumbers(t *testing.T) {
	client, got := recordRequests(t, postResultsAnswer, http.StatusOK)
	out, err := client.Analytics.Post(context.Background(), "42")
	if err != nil {
		t.Fatalf("Analytics.Post: %v", err)
	}
	if (*got)[0].method != http.MethodGet || (*got)[0].path != "/analytics/posts/42" {
		t.Fatalf("unexpected request: %+v", (*got)[0])
	}
	d := out.Data
	if d.Platforms["instagram"].Metrics["views"] != float64(1000) {
		t.Fatalf("platforms changed: %+v", d.Platforms)
	}
	if d.Post == nil || d.Post.ID != "42" || d.Post.Type != "reel" || d.Post.Text != "Five layouts for a calm feed" || !d.Post.Video ||
		d.Post.VideoURL != nil || d.Post.Picture == nil || d.Post.PublishedAt == nil || d.Post.PostURLs["instagram"] == "" {
		t.Fatalf("unexpected post: %+v", d.Post)
	}
	if d.Totals == nil || d.Totals.Views != 1000 || d.Totals.Likes != 52 || d.Totals.Engagements != 60 || d.Totals.EngagementRate != 4.8 {
		t.Fatalf("unexpected totals: %+v", d.Totals)
	}
	if d.PlatformTotals["facebook"].Views != 0 || d.PlatformTotals["instagram"].Engagements != 48 {
		t.Fatalf("unexpected platform totals: %+v", d.PlatformTotals)
	}
	if len(d.BlockedPlatforms) != 1 || d.BlockedPlatforms[0] != "facebook" || d.Checks != 2 || d.LastCheckedAt == nil {
		t.Fatalf("unexpected checks: %+v %d %v", d.BlockedPlatforms, d.Checks, d.LastCheckedAt)
	}
	if len(d.Series) != 2 || d.Series[0].CheckedAt != "2026-12-01T11:00:09.000Z" || d.Series[0].Views != 800 ||
		d.Series[0].EngagementRate != 4.25 || d.Series[0].Platforms["instagram"].Likes != 30 {
		t.Fatalf("unexpected series: %+v", d.Series)
	}
	if d.Series[len(d.Series)-1].PostResultNumbers != *d.Totals {
		t.Fatalf("the last check should equal the totals: %+v vs %+v", d.Series[len(d.Series)-1].PostResultNumbers, *d.Totals)
	}
}

// A post without checks yet, and an id that is no post of the workspace.
func TestAnalyticsPostWithoutChecks(t *testing.T) {
	answer := `{"data":{"post_id":"77","platforms":{},"post":null,"totals":{"views":0,"likes":0,"comments":0,"shares":0,"engagements":0,"engagement_rate":0},
		"platform_totals":{},"blocked_platforms":[],"checks":0,"last_checked_at":null,"series":[]}}`
	client, _ := recordRequests(t, answer, http.StatusOK)
	out, err := client.Analytics.Post(context.Background(), "77")
	if err != nil {
		t.Fatalf("Analytics.Post: %v", err)
	}
	d := out.Data
	if d.Post != nil || d.Totals == nil || d.Totals.Views != 0 || d.Checks != 0 || d.LastCheckedAt != nil || len(d.Series) != 0 {
		t.Fatalf("unexpected answer: %+v", d)
	}
}
