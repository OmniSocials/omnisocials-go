package omnisocials

import (
	"context"
	"net/http"
	"testing"
)

// The overview of 2026-12-05: timezone and include_outside_posts in the
// query, and the app's numbers (totals, period before, followers, series,
// top posts) in the answer.
func TestAnalyticsOverviewTimezoneOutsidePostsAndNewFields(t *testing.T) {
	answer := `{"data":{"total_posts":2,"total_platforms":1,"total_engagement":51,"total_impressions":1300,
		"average_engagement_rate":3.92,"top_performing_platform":"instagram",
		"platform_breakdown":{"instagram":{"posts":2,"total_engagement":51,"total_impressions":1300,"average_engagement":25.5,"engagement_rate":3.92}},
		"totals":{"posts":2,"impressions":1300,"reach":null,"engagements":51,"likes":46,"comments":5,"shares":0,"saves":0,"clicks":0,"link_clicks":null,"video_views":1000,"engagement_rate":3.92},
		"previous_period":{"start_date":"2026-11-29","end_date":"2026-11-30","totals":{"posts":1,"impressions":500,"reach":200,"engagements":5,"likes":5,"comments":0,"shares":0,"saves":0,"clicks":0,"link_clicks":3,"video_views":0,"engagement_rate":1}},
		"followers":{"total":null,"change":0,"previous_change":0},
		"series":[{"date":"2026-12-01","posts":1,"impressions":300,"reach":null,"engagements":6,"engagement_rate":2,"followers":0,"followers_change":0},
			{"date":"2026-12-02","posts":1,"impressions":1000,"reach":null,"engagements":45,"engagement_rate":4.5,"followers":0,"followers_change":0}],
		"top_posts":[{"id":"11","source":"omnisocials","published_at":"2026-12-02T09:00:00.000Z","type":"reel","text":"Five layouts for a calm feed",
			"channels":["instagram"],"picture":null,"video":true,"video_url":"https://cdn.example.com/v.mp4","impressions":1000,"engagements":45,
			"engagement_rate":4.5,"app_url":"https://app.omnisocials.com/posts/11","post_url":null},
			{"id":"outside-77","source":"outside","published_at":"2026-12-01T10:00:00.000Z","type":"post","text":"","channels":["instagram"],
			"picture":"https://cdn.example.com/o.jpg","video":false,"impressions":300,"engagements":6,"engagement_rate":2,
			"app_url":"https://app.omnisocials.com/analytics/outside-posts/77","post_url":"https://www.instagram.com/p/example/"}],
		"timezone":"Europe/Amsterdam","outside_posts_included":false},
		"period":"2026-12-01 to 2026-12-02","start_date":"2026-12-01","end_date":"2026-12-02","current_date":"2026-12-05"}`
	client, got := recordRequests(t, answer, http.StatusOK)
	out, err := client.Analytics.Overview(context.Background(), &AnalyticsOverviewParams{
		StartDate:           "2026-12-01",
		EndDate:             "2026-12-02",
		Timezone:            "Europe/Amsterdam",
		IncludeOutsidePosts: Bool(false),
	})
	if err != nil {
		t.Fatalf("Analytics.Overview: %v", err)
	}
	if q := (*got)[0].query; q != "end_date=2026-12-02&include_outside_posts=false&start_date=2026-12-01&timezone=Europe%2FAmsterdam" {
		t.Fatalf("unexpected query %q", q)
	}
	d := out.Data
	if d.Totals.Posts != 2 || d.Totals.Reach != nil || d.Totals.VideoViews != 1000 || d.Totals.EngagementRate != 3.92 {
		t.Fatalf("unexpected totals: %+v", d.Totals)
	}
	prev := d.PreviousPeriod
	if prev.StartDate != "2026-11-29" || prev.Totals.Reach == nil || *prev.Totals.Reach != 200 || prev.Totals.LinkClicks == nil {
		t.Fatalf("unexpected previous period: %+v", prev)
	}
	if d.Followers.Total != nil || d.Followers.Change != 0 {
		t.Fatalf("unexpected followers: %+v", d.Followers)
	}
	if len(d.Series) != 2 || d.Series[1].Date != "2026-12-02" || d.Series[1].Engagements != 45 {
		t.Fatalf("unexpected series: %+v", d.Series)
	}
	if len(d.TopPosts) != 2 {
		t.Fatalf("unexpected top posts: %+v", d.TopPosts)
	}
	reel, outside := d.TopPosts[0], d.TopPosts[1]
	if reel.Source != "omnisocials" || !reel.Video || reel.VideoURL == nil || reel.Picture != nil || reel.PostURL != nil {
		t.Fatalf("unexpected reel: %+v", reel)
	}
	if outside.ID != "outside-77" || outside.Source != "outside" || outside.VideoURL != nil || outside.PostURL == nil {
		t.Fatalf("unexpected outside post: %+v", outside)
	}
	if d.Timezone != "Europe/Amsterdam" || d.OutsidePostsIncluded {
		t.Fatalf("unexpected timezone or outside flag: %q %v", d.Timezone, d.OutsidePostsIncluded)
	}
	if out.StartDate != "2026-12-01" || out.CurrentDate != "2026-12-05" {
		t.Fatalf("unexpected envelope: %+v", out)
	}

	// Without the new params nothing extra is sent; Bool(true) is sent as true.
	client, got = recordRequests(t, `{"data":{}}`, http.StatusOK)
	if _, err := client.Analytics.Overview(context.Background(), &AnalyticsOverviewParams{Period: "7d"}); err != nil {
		t.Fatalf("Analytics.Overview: %v", err)
	}
	if _, err := client.Analytics.Overview(context.Background(), &AnalyticsOverviewParams{IncludeOutsidePosts: Bool(true)}); err != nil {
		t.Fatalf("Analytics.Overview: %v", err)
	}
	if (*got)[0].query != "period=7d" || (*got)[1].query != "include_outside_posts=true" {
		t.Fatalf("unexpected queries %q %q", (*got)[0].query, (*got)[1].query)
	}
}

// ExcludeChannels goes out joined with commas, and the answer names them.
func TestAnalyticsOverviewExcludeChannels(t *testing.T) {
	client, got := recordRequests(t, `{"data":{"channels":["instagram"],"excluded_channels":["x","linkedin_page"]}}`, http.StatusOK)
	out, err := client.Analytics.Overview(context.Background(), &AnalyticsOverviewParams{ExcludeChannels: []string{"x", "linkedin_page"}})
	if err != nil {
		t.Fatalf("Analytics.Overview: %v", err)
	}
	if q := (*got)[0].query; q != "exclude_channels=x%2Clinkedin_page" {
		t.Fatalf("unexpected query %q", q)
	}
	if len(out.Data.Channels) != 1 || len(out.Data.ExcludedChannels) != 2 {
		t.Fatalf("unexpected channels: %+v", out.Data)
	}
}

// An unknown timezone is a 400 invalid_timezone: a *ValidationError.
func TestAnalyticsOverviewInvalidTimezone(t *testing.T) {
	client, _ := recordRequests(t, `{"error":{"code":"invalid_timezone","message":"Unknown timezone."}}`, http.StatusBadRequest)
	_, err := client.Analytics.Overview(context.Background(), &AnalyticsOverviewParams{Timezone: "Mars/Base"})
	verr, ok := err.(*ValidationError)
	if !ok || verr.Code != "invalid_timezone" {
		t.Fatalf("expected a ValidationError invalid_timezone, got %#v", err)
	}
}
