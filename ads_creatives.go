package omnisocials

import (
	"context"
	"net/http"
	"net/url"
)

// AdCreativesService covers the /ads/creatives endpoints (Ads > Creatives):
// the ad types with an example of each, making 3 versions of one type in
// the workspace's brand, and reading the made versions. Reach it through
// client.Ads.Creatives.
//
// A make costs credits (1 per version, 3 per make), so Make is retried
// after a 429 only, never after a 5xx or a connection error: read the batch
// with List (BatchID) to see whether it started. Every made file is also in
// the media Library; put Media.URL in an ad of Ads.Drafts.Create. Facts are
// never made up: a customer name, a quote, a number, a price or a deadline
// only comes from the brief, the brand kit or the workspace's posts, and a
// missing one shows as a [placeholder].
type AdCreativesService struct {
	client *Client
}

// ---- Types ---------------------------------------------------------------------

// AdCreativeMakeSpec says what a make of one ad type produces.
type AdCreativeMakeSpec struct {
	// Asset is "image", "video" (6 seconds) or "carousel" (4 cards).
	Asset string `json:"asset"`
	// Ratio is the aspect ratio, for example "4:5".
	Ratio        string `json:"ratio"`
	NeedsPicture bool   `json:"needs_picture"`
	// Facts is true when the brief must hold the real facts (a quote, a
	// name, a number, a deal); they are never made up.
	Facts bool `json:"facts"`
	// Cards is the number of carousel cards, nil for other assets.
	Cards *int `json:"cards"`
}

// AdCreativePricing is the cost of one make.
type AdCreativePricing struct {
	VersionsPerMake   int `json:"versions_per_make"`
	CreditsPerVersion int `json:"credits_per_version"`
	CreditsPerMake    int `json:"credits_per_make"`
}

// AdCreativeTypes is the Ads.Creatives.Types payload: the ad types, one
// example of each, and what a make produces.
type AdCreativeTypes struct {
	// Items holds one example per ad type (format omnisocials.ad-library/1);
	// its media urls are absolute.
	Items []AdsData `json:"items"`
	// Taxonomy holds the word lists: ad_types (name, short, why, best_on),
	// networks, industries, goals, ctas.
	Taxonomy AdsData `json:"taxonomy"`
	// Makes is keyed by ad type: what a make of that type produces.
	Makes map[string]AdCreativeMakeSpec `json:"makes"`
	// Briefs is keyed by ad type: a starting brief with the workspace name.
	// Types that need facts have lines to fill in.
	Briefs map[string]string `json:"briefs"`
	// Blocked is keyed by ad type: nil when the type can be made, else why
	// not ("copy_not_configured" or "pictures_not_configured").
	Blocked map[string]*string `json:"blocked"`
	// Brand is the name, website and colours a make uses (the workspace's
	// brand kit).
	Brand   AdsData           `json:"brand"`
	Pricing AdCreativePricing `json:"pricing"`
}

// AdCreativeCard is one card of a carousel.
type AdCreativeCard struct {
	URL       string `json:"url"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	LibraryID string `json:"library_id"`
}

// AdCreativeMedia is the made file of a version. For a carousel URL is the
// first card and Cards holds all of them.
type AdCreativeMedia struct {
	// Kind is "image", "video" or "carousel".
	Kind   string `json:"kind"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// DurationS is the length of a video in seconds.
	DurationS *float64 `json:"duration_s,omitempty"`
	// PosterURL is the still of a video.
	PosterURL string           `json:"poster_url,omitempty"`
	Cards     []AdCreativeCard `json:"cards,omitempty"`
	// LibraryIDs are the media Library items of this version.
	LibraryIDs []string `json:"library_ids"`
}

// AdCreativeText is the ad text of a version.
type AdCreativeText struct {
	// PrimaryText is at most 125 characters.
	PrimaryText string `json:"primary_text"`
	// Headline is at most 40 characters.
	Headline string `json:"headline"`
}

// AdCreativeError says why a version failed.
type AdCreativeError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// AdCreativeVersion is one made version of an ad type (the API's
// AdCreative schema; in this package AdCreative is the creative fields of a
// boost).
type AdCreativeVersion struct {
	ID      string `json:"id"`
	BatchID string `json:"batch_id"`
	// Version is 1, 2 or 3 within its make.
	Version  int    `json:"version"`
	AdType   string `json:"ad_type"`
	TypeName string `json:"type_name"`
	// ExampleID is the example the make followed.
	ExampleID *string `json:"example_id"`
	// Status is "making", "ready" or "failed".
	Status string `json:"status"`
	// Asset is "image", "video" or "carousel".
	Asset string `json:"asset"`
	// Media is nil until the version is ready.
	Media *AdCreativeMedia `json:"media"`
	// AdText is nil until the version is ready.
	AdText *AdCreativeText  `json:"ad_text"`
	Brief  *string          `json:"brief"`
	Error  *AdCreativeError `json:"error"`
	// Credits is what this version cost (given back when it failed).
	Credits int `json:"credits"`
	// Source is "dashboard" or "api".
	Source    string `json:"source"`
	CreatedAt string `json:"created_at"`
}

// AdCreativeMakeParams is the request body for Ads.Creatives.Make.
type AdCreativeMakeParams struct {
	// AdType is a key of AdCreativeTypes.Makes, for example "testimonial".
	AdType string `json:"ad_type"`
	// Brief is what the ad should say (at most 1,500 characters). Start
	// from AdCreativeTypes.Briefs[AdType]; for the fact types fill in its
	// lines.
	Brief string `json:"brief,omitempty"`
	// ExampleID is the example the make follows (an Items id of the same
	// type); empty = the type's own example.
	ExampleID string `json:"example_id,omitempty"`
}

// AdCreativeMakeResult is the answer of Ads.Creatives.Make: the 3 versions,
// each in status "making".
type AdCreativeMakeResult struct {
	BatchID     string              `json:"batch_id"`
	CreditsUsed int                 `json:"credits_used"`
	Creatives   []AdCreativeVersion `json:"creatives"`
}

// AdCreativeListParams is the query of Ads.Creatives.List. Zero values are
// left out.
type AdCreativeListParams struct {
	// BatchID gives the 3 versions of one make.
	BatchID string `url:"batch_id"`
	// Limit is 1 to 60 (default 30).
	Limit int `url:"limit"`
	// Before is a CreatedAt: the next page (AdCreativeList.NextBefore).
	Before string `url:"before"`
}

// AdCreativeList is the answer of Ads.Creatives.List, newest first.
type AdCreativeList struct {
	Creatives []AdCreativeVersion `json:"creatives"`
	// NextBefore is the Before of the next page, nil on the last page.
	NextBefore *string `json:"next_before"`
}

// AdCreativeRemoved is the answer of Ads.Creatives.Delete.
type AdCreativeRemoved struct {
	Removed bool `json:"removed"`
}

// ---- AdCreativesService methods -------------------------------------------------

func adCreativePath(id string) string {
	return "/ads/creatives/" + url.PathEscape(id)
}

// Types calls `GET /ads/creatives/types`: the ad types you can make, each
// with one example made for a made-up brand (Items), what a make of each
// type produces (Makes), a starting brief per type (Briefs), why a type
// cannot be made on this server right now (Blocked, nil = it can), the
// brand a make uses and the cost of one make (Pricing). Requires the
// ads:read scope.
func (s *AdCreativesService) Types(ctx context.Context) (*ItemResponse[AdCreativeTypes], error) {
	return adsGet[AdCreativeTypes](ctx, s.client, "/ads/creatives/types", nil)
}

// Make calls `POST /ads/creatives`: it makes 3 versions of one ad type in
// the workspace's brand from the brief, the brand kit and the recent posts.
// It answers at once (202) with the 3 versions in status "making"; read
// them with List (BatchID) until each is "ready" (usually 10 to 30 seconds)
// or "failed" (its credit is given back). Every made file is also in the
// media Library.
//
// It COSTS CREDITS: 1 per version, 3 per make, from the organisation's
// balance. Errors: 400 invalid_ad_type, 402 insufficient_credits, 429
// too_many_makes (20 makes an hour per workspace), 503
// copy_not_configured, pictures_not_configured or queue_failed (nothing
// charged). Not retried after a 5xx or a connection error (only a 429):
// read the batch with List to see whether it started. Requires the
// ads:write scope and the manage_ads permission.
func (s *AdCreativesService) Make(ctx context.Context, params *AdCreativeMakeParams) (*ItemResponse[AdCreativeMakeResult], error) {
	return adsSend[AdCreativeMakeResult](ctx, s.client, http.MethodPost, "/ads/creatives", jsonBody(params), retryRateLimit)
}

// List calls `GET /ads/creatives`: the made versions of the workspace (by a
// person or through the API), newest first, 30 at a time (Limit up to 60).
// BatchID gives the 3 versions of one make; Before (a CreatedAt, see
// AdCreativeList.NextBefore) the next page. A nil params lists the newest.
// Requires the ads:read scope.
func (s *AdCreativesService) List(ctx context.Context, params *AdCreativeListParams) (*ItemResponse[AdCreativeList], error) {
	return adsGet[AdCreativeList](ctx, s.client, "/ads/creatives", queryOf(params))
}

// Get calls `GET /ads/creatives/:id`: one made version (404 not_found).
// Requires the ads:read scope.
func (s *AdCreativesService) Get(ctx context.Context, id string) (*ItemResponse[AdCreativeVersion], error) {
	return adsGet[AdCreativeVersion](ctx, s.client, adCreativePath(id), nil)
}

// Delete calls `DELETE /ads/creatives/:id`: it takes the version out of the
// list. Its files stay in the media Library, and an ad that uses it keeps
// it. A version that is still "making" cannot be removed. Requires the
// ads:write scope and the manage_ads permission.
func (s *AdCreativesService) Delete(ctx context.Context, id string) (*ItemResponse[AdCreativeRemoved], error) {
	return adsDelete[AdCreativeRemoved](ctx, s.client, adCreativePath(id), nil)
}
