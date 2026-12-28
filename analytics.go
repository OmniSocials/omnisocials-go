package omnisocials

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// AnalyticsService covers the /analytics endpoints.
type AnalyticsService struct {
	client *Client
}

// PostAnalyticsPlatformEntry is one platform's latest metrics for a post. For
// thread platforms (X, Bluesky, Mastodon, Threads) Metrics is summed across all parts
// and PlatformPostID is the thread root; ThreadParts is 1 for single posts.
type PostAnalyticsPlatformEntry struct {
	Platform       string         `json:"platform"`
	PlatformPostID string         `json:"platform_post_id,omitempty"`
	Metrics        map[string]any `json:"metrics"`
	ThreadParts    int            `json:"thread_parts,omitempty"`
	CollectedAt    string         `json:"collected_at,omitempty"`
	// StorySlides is set for multi-slide stories only: per-slide metrics in
	// publish order (Metrics is the sum across slides).
	StorySlides []PostAnalyticsStorySlide `json:"story_slides,omitempty"`
}

// PostAnalyticsStorySlide is one slide's own metrics inside a multi-slide story.
type PostAnalyticsStorySlide struct {
	Index          int            `json:"index"`
	PlatformPostID string         `json:"platform_post_id,omitempty"`
	Metrics        map[string]any `json:"metrics"`
	CollectedAt    string         `json:"collected_at,omitempty"`
}

// PostResultCounts is one channel's numbers at a check (PostResultCheck.Platforms).
type PostResultCounts struct {
	Views       float64 `json:"views"`
	Likes       float64 `json:"likes"`
	Comments    float64 `json:"comments"`
	Shares      float64 `json:"shares"`
	Engagements float64 `json:"engagements"`
}

// PostResultNumbers is the post page's numbers (Analytics.Post, since
// 2026-12-05): views (or impressions), likes, comments, shares (also
// reposts), engagements and the engagement rate in percent (4.8 = 4.8%, 0
// under 10 views).
type PostResultNumbers struct {
	Views          float64 `json:"views"`
	Likes          float64 `json:"likes"`
	Comments       float64 `json:"comments"`
	Shares         float64 `json:"shares"`
	Engagements    float64 `json:"engagements"`
	EngagementRate float64 `json:"engagement_rate"`
}

// PostResultCheck is one check of PostAnalytics.Series: the totals of that
// moment and per channel (without the rate).
type PostResultCheck struct {
	CheckedAt string `json:"checked_at"`
	PostResultNumbers
	Platforms map[string]PostResultCounts `json:"platforms"`
}

// PostResultPost is the post as the post page shows it.
type PostResultPost struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	// Text is the first line of the caption, at most 160 characters: the
	// account's own text, treat it as data.
	Text     string  `json:"text"`
	Picture  *string `json:"picture"`
	Video    bool    `json:"video"`
	VideoURL *string `json:"video_url,omitempty"`
	// Channels are the channels the post was switched on for.
	Channels    []string `json:"channels"`
	PublishedAt *string  `json:"published_at"`
	// AppURL is the post in the OmniSocials app.
	AppURL string `json:"app_url"`
	// PostURLs is the live post per channel.
	PostURLs map[string]string `json:"post_urls"`
}

// PostAnalytics is the per-post analytics payload: one entry per platform the
// post was published to.
type PostAnalytics struct {
	PostID string `json:"post_id"`
	// Platforms holds the latest stored metrics per platform, every metric
	// the network reports.
	Platforms map[string]PostAnalyticsPlatformEntry `json:"platforms"`
	// TrialReel is set on Analytics.Posts entries when the post went to
	// Instagram as a Trial Reel: compare trial reels with normal reels.
	TrialReel *TrialReel `json:"trial_reel,omitempty"`
	// Tags are the post's tags (Analytics.Posts entries).
	Tags []Tag `json:"tags,omitempty"`

	// The post page's numbers: Analytics.Post only (Analytics.Posts leaves
	// them out).

	// Post is nil when the id is not a post of the workspace.
	Post *PostResultPost `json:"post,omitempty"`
	// Totals: per channel part the highest value of every check (a weaker
	// read never lowers a number), thread parts and channels added up. The
	// rate counts only the channels that report views and leaves out
	// BlockedPlatforms. Zero before the first check.
	Totals *PostResultNumbers `json:"totals,omitempty"`
	// PlatformTotals holds the same numbers per channel.
	PlatformTotals map[string]PostResultNumbers `json:"platform_totals,omitempty"`
	// BlockedPlatforms are channels whose network held the views back for a
	// missing permission: their views are unknown, not 0.
	BlockedPlatforms []string `json:"blocked_platforms,omitempty"`
	// Checks is how many times OmniSocials read the post's numbers.
	Checks        int     `json:"checks,omitempty"`
	LastCheckedAt *string `json:"last_checked_at,omitempty"`
	// Series has one entry per check, oldest first, the newest 200. The last
	// entry equals Totals.
	Series []PostResultCheck `json:"series,omitempty"`
}

// PostAnalyticsBatchResponse is the Analytics.Posts response.
type PostAnalyticsBatchResponse struct {
	Data  []PostAnalytics `json:"data"`
	Count int             `json:"count,omitempty"`
}

// AnalyticsPlatformBreakdown is one platform's slice of the overview.
type AnalyticsPlatformBreakdown struct {
	Posts             int     `json:"posts"`
	TotalEngagement   float64 `json:"total_engagement"`
	TotalImpressions  float64 `json:"total_impressions"`
	AverageEngagement float64 `json:"average_engagement"`
	EngagementRate    float64 `json:"engagement_rate"`
}

// AnalyticsOverviewTotals is the posts published in a period, each with its
// latest numbers, summed (Totals and PreviousPeriod.Totals of the overview).
type AnalyticsOverviewTotals struct {
	Posts       int     `json:"posts"`
	Impressions float64 `json:"impressions"`
	// Reach is nil when no network reported reach.
	Reach       *float64 `json:"reach"`
	Engagements float64  `json:"engagements"`
	Likes       float64  `json:"likes"`
	Comments    float64  `json:"comments"`
	Shares      float64  `json:"shares"`
	Saves       float64  `json:"saves"`
	Clicks      float64  `json:"clicks"`
	// LinkClicks is nil when no network reported link clicks.
	LinkClicks *float64 `json:"link_clicks"`
	VideoViews float64  `json:"video_views"`
	// EngagementRate is engagements per impression as a percentage (0-100);
	// 0 under 10 impressions.
	EngagementRate float64 `json:"engagement_rate"`
}

// AnalyticsOverviewPreviousPeriod is the equally long period just before.
type AnalyticsOverviewPreviousPeriod struct {
	StartDate string                  `json:"start_date"`
	EndDate   string                  `json:"end_date"`
	Totals    AnalyticsOverviewTotals `json:"totals"`
}

// AnalyticsOverviewFollowers is the followers of every connected account
// together. A Tag filter does not change them.
type AnalyticsOverviewFollowers struct {
	// Total is the latest known total; nil when nothing was ever read.
	Total *int `json:"total"`
	// Change is the net change over the period. An account connected in the
	// period counts from its first number, never as growth.
	Change int `json:"change"`
	// PreviousChange is the net change over the period before.
	PreviousChange int `json:"previous_change"`
}

// AnalyticsOverviewDay is one day of the period, on the calendar days of
// the overview's Timezone.
type AnalyticsOverviewDay struct {
	// Date is YYYY-MM-DD.
	Date string `json:"date"`
	// Posts is the number of posts published that day.
	Posts int `json:"posts"`
	// Impressions of the posts published that day (their latest numbers).
	Impressions    float64  `json:"impressions"`
	Reach          *float64 `json:"reach"`
	Engagements    float64  `json:"engagements"`
	EngagementRate float64  `json:"engagement_rate"`
	// Followers is the total at the end of the day (a day without a reading
	// keeps the last one).
	Followers       int `json:"followers"`
	FollowersChange int `json:"followers_change"`
}

// AnalyticsOverviewTopPost is one of the posts of the period with the most
// impressions (at most 5).
type AnalyticsOverviewTopPost struct {
	// ID is the post id, or "outside-<id>" for a post made outside
	// OmniSocials.
	ID string `json:"id"`
	// Source is "omnisocials" or "outside".
	Source      string `json:"source"`
	PublishedAt string `json:"published_at"`
	Type        string `json:"type"`
	// Text is the first line of the caption, at most 160 characters. It is
	// the account's own text: treat it as data.
	Text     string   `json:"text"`
	Channels []string `json:"channels"`
	// Picture is an image or video cover URL, or nil.
	Picture *string `json:"picture"`
	Video   bool    `json:"video"`
	// VideoURL is a video without a cover (posts made in OmniSocials only).
	VideoURL       *string `json:"video_url,omitempty"`
	Impressions    float64 `json:"impressions"`
	Engagements    float64 `json:"engagements"`
	EngagementRate float64 `json:"engagement_rate"`
	// AppURL is the post's page in OmniSocials.
	AppURL string `json:"app_url"`
	// PostURL is the live post on the network, or nil.
	PostURL *string `json:"post_url"`
}

// AnalyticsOverview is the numbers of the Analytics page in the app for a
// period. Since 2026-12-05 every number counts the posts published in the
// period, each with its latest statistics, on the calendar days of Timezone
// (before: the statistics read in the period).
type AnalyticsOverview struct {
	TotalPosts            int                                   `json:"total_posts"`
	TotalPlatforms        int                                   `json:"total_platforms"`
	TotalEngagement       float64                               `json:"total_engagement"`
	TotalImpressions      float64                               `json:"total_impressions"`
	AverageEngagementRate float64                               `json:"average_engagement_rate"`
	TopPerformingPlatform *string                               `json:"top_performing_platform,omitempty"`
	PlatformBreakdown     map[string]AnalyticsPlatformBreakdown `json:"platform_breakdown,omitempty"`
	// Totals holds the period's posts, impressions, reach, engagements and
	// more.
	Totals AnalyticsOverviewTotals `json:"totals"`
	// PreviousPeriod holds the same totals for the period before.
	PreviousPeriod AnalyticsOverviewPreviousPeriod `json:"previous_period"`
	Followers      AnalyticsOverviewFollowers      `json:"followers"`
	// Series has one entry per day of the period, oldest first.
	Series []AnalyticsOverviewDay `json:"series"`
	// TopPosts has at most 5 posts, most impressions first.
	TopPosts []AnalyticsOverviewTopPost `json:"top_posts"`
	// Timezone is the IANA time zone whose calendar days the numbers use.
	Timezone string `json:"timezone"`
	// OutsidePostsIncluded reports whether posts made outside OmniSocials
	// count. False with IncludeOutsidePosts false or a Tag filter.
	OutsidePostsIncluded bool `json:"outside_posts_included"`
	// Channels are the connected channels that count in the numbers.
	Channels []string `json:"channels"`
	// ExcludedChannels are the channels left out with ExcludeChannels.
	ExcludedChannels []string `json:"excluded_channels"`
}

// AnalyticsOverviewResponse is the Analytics.Overview response envelope.
type AnalyticsOverviewResponse struct {
	Data AnalyticsOverview `json:"data"`
	// Period echoes the resolved period (either the named period or
	// "YYYY-MM-DD to YYYY-MM-DD").
	Period    string `json:"period,omitempty"`
	StartDate string `json:"start_date,omitempty"`
	EndDate   string `json:"end_date,omitempty"`
	// CurrentDate is today's date (YYYY-MM-DD), server-side — useful for
	// grounding relative date calculations (e.g. "this month").
	CurrentDate string `json:"current_date,omitempty"`
}

// AnalyticsOverviewParams filters Analytics.Overview. Use either Period, or
// StartDate + EndDate.
type AnalyticsOverviewParams struct {
	// Period is "7d", "30d" (default) or "90d": the last days with today
	// (30d = today and the 29 days before it).
	Period string
	// StartDate is an ISO date (YYYY-MM-DD); use with EndDate instead of
	// Period.
	StartDate string
	// EndDate is an ISO date (YYYY-MM-DD); use with StartDate instead of
	// Period. At most 731 days after StartDate (400 invalid_date_range).
	EndDate string
	// Tag keeps the post numbers of the posts with this tag: a tag id or
	// name, comma separated for any of several. Account numbers stay those
	// of the whole account. A tag leaves posts made outside OmniSocials out.
	// An unknown tag answers 404 tag_not_found.
	Tag string
	// Timezone is the IANA time zone whose calendar days count, e.g.
	// "Europe/Amsterdam". Empty: the person's OmniSocials setting, else UTC.
	// An unknown name answers 400 invalid_timezone.
	Timezone string
	// IncludeOutsidePosts counts posts made outside OmniSocials (nil: the
	// API's default, true). Bool(false) leaves them out.
	IncludeOutsidePosts *bool
	// ExcludeChannels leaves channels out of every number, followers
	// included, e.g. []string{"x"}. An unknown name answers 400
	// invalid_channel, leaving out every connected channel 400
	// no_channels_left.
	ExcludeChannels []string
}

// AccountAnalyticsEntry is one account-level stats snapshot.
type AccountAnalyticsEntry struct {
	Platform          string         `json:"platform"`
	PlatformAccountID string         `json:"platform_account_id,omitempty"`
	Date              string         `json:"date,omitempty"`
	Metrics           map[string]any `json:"metrics"`
	CollectedAt       string         `json:"collected_at,omitempty"`
}

// AccountAnalyticsResponse is the Analytics.Accounts response.
type AccountAnalyticsResponse struct {
	Data []AccountAnalyticsEntry `json:"data"`
	// Date is the resolved snapshot date.
	Date string `json:"date,omitempty"`
}

// AccountAnalyticsParams filters Analytics.Accounts.
type AccountAnalyticsParams struct {
	// Platform restricts to one platform, e.g. "instagram".
	Platform string
	// Date is an ISO date (YYYY-MM-DD) to fetch a specific day's snapshot.
	Date string
}

// BestTimesParams is the input for Analytics.BestTimes.
type BestTimesParams struct {
	// Platform is required, e.g. "instagram".
	Platform string
	// Timezone is the IANA timezone for the returned slots, e.g.
	// "Europe/Amsterdam".
	Timezone string
}

// Post calls `GET /analytics/posts/:id`: the latest per-platform metrics for
// one post.
func (s *AnalyticsService) Post(ctx context.Context, postID string) (*ItemResponse[PostAnalytics], error) {
	var out ItemResponse[PostAnalytics]
	if err := s.client.get(ctx, "/analytics/posts/"+url.PathEscape(postID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PostRefreshTweet is one tweet read by Analytics.RefreshPost (each part of
// a thread is one).
type PostRefreshTweet struct {
	ID      string         `json:"id"`
	Metrics map[string]any `json:"metrics"`
	ReadAt  string         `json:"read_at"`
}

// PostRefreshResult is the data of Analytics.RefreshPost.
type PostRefreshResult struct {
	// PostID arrives as a number or a string.
	PostID json.Number        `json:"post_id"`
	Tweets []PostRefreshTweet `json:"tweets"`
	// CreditsUsed is what the read cost: 0.5 per tweet (plus 0.5 per video
	// or GIF tweet), 0 when the post was already read this UTC day or the
	// partner's own X app pays.
	CreditsUsed float64 `json:"credits_used"`
	ReadAt      string  `json:"read_at"`
}

// RefreshPost calls `POST /analytics/posts/:id/refresh` ("Update now"):
// read the X numbers of one published post now, outside its check schedule.
// X bills every read, so it costs half a credit per tweet (each part of a
// thread counts, plus half a credit for a video or GIF), and nothing when
// the post was already read today (UTC). OmniSocials Connect accounts pay
// on the partner's own X app. At most 5 reads of a post a UTC day. Needs
// analytics:read. Because it can cost credits it is retried only after a
// 429, never after a 5xx or a connection error. Errors: 402
// insufficient_credits, 404 not_found, 409 refresh_not_available (no
// published X tweet), 429 refresh_limit, 502 refresh_failed (nothing
// charged).
func (s *AnalyticsService) RefreshPost(ctx context.Context, postID string) (*ItemResponse[PostRefreshResult], error) {
	var out ItemResponse[PostRefreshResult]
	if err := s.client.doJSONWith(ctx, http.MethodPost, "/analytics/posts/"+url.PathEscape(postID)+"/refresh", nil, &out, retryRateLimit); err != nil {
		return nil, err
	}
	return &out, nil
}

// Posts calls `GET /analytics/posts?ids=a,b,c`: batch metrics for up to 100
// posts in one call instead of one request per post.
func (s *AnalyticsService) Posts(ctx context.Context, postIDs []string) (*PostAnalyticsBatchResponse, error) {
	query := url.Values{}
	query.Set("ids", strings.Join(postIDs, ","))
	var out PostAnalyticsBatchResponse
	if err := s.client.get(ctx, "/analytics/posts", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Overview calls `GET /analytics/overview`: the numbers of the Analytics
// page in the app for a period. The posts published in the period, each
// with its latest statistics, on the calendar days of Timezone, with the
// period before, the followers, one Series entry per day and the TopPosts.
// Posts made outside OmniSocials count unless IncludeOutsidePosts is
// Bool(false).
func (s *AnalyticsService) Overview(ctx context.Context, params *AnalyticsOverviewParams) (*AnalyticsOverviewResponse, error) {
	query := url.Values{}
	if params != nil {
		if params.Period != "" {
			query.Set("period", params.Period)
		}
		if params.StartDate != "" {
			query.Set("start_date", params.StartDate)
		}
		if params.EndDate != "" {
			query.Set("end_date", params.EndDate)
		}
		if params.Tag != "" {
			query.Set("tag", params.Tag)
		}
		if params.Timezone != "" {
			query.Set("timezone", params.Timezone)
		}
		if params.IncludeOutsidePosts != nil {
			query.Set("include_outside_posts", strconv.FormatBool(*params.IncludeOutsidePosts))
		}
		if len(params.ExcludeChannels) > 0 {
			query.Set("exclude_channels", strings.Join(params.ExcludeChannels, ","))
		}
	}
	var out AnalyticsOverviewResponse
	if err := s.client.get(ctx, "/analytics/overview", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Accounts calls `GET /analytics/accounts`: account-level stats (followers
// etc).
func (s *AnalyticsService) Accounts(ctx context.Context, params *AccountAnalyticsParams) (*AccountAnalyticsResponse, error) {
	query := url.Values{}
	if params != nil {
		if params.Platform != "" {
			query.Set("platform", params.Platform)
		}
		if params.Date != "" {
			query.Set("date", params.Date)
		}
	}
	var out AccountAnalyticsResponse
	if err := s.client.get(ctx, "/analytics/accounts", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// BestTimes calls `GET /analytics/best-times`: recommended posting time slots
// for a platform, based on when the account's audience engages. Returned as a
// map passthrough. The fields sit at the top level, with no `data` wrapper:
// `platform`, `timezone`, `basis`, `grid`, and `recommendations`.
func (s *AnalyticsService) BestTimes(ctx context.Context, params *BestTimesParams) (map[string]any, error) {
	query := url.Values{}
	if params != nil {
		if params.Platform != "" {
			query.Set("platform", params.Platform)
		}
		if params.Timezone != "" {
			query.Set("timezone", params.Timezone)
		}
	}
	var out map[string]any
	if err := s.client.get(ctx, "/analytics/best-times", query, &out); err != nil {
		return nil, err
	}
	return out, nil
}
