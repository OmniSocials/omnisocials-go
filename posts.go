package omnisocials

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// PostsService covers the /posts endpoints.
type PostsService struct {
	client *Client
}

// PostCreateParams is the request body for Posts.Create and
// Posts.CreateAndPublish (ScheduledAt is ignored by the latter).
type PostCreateParams struct {
	// Content is the caption: either a plain string, or a
	// map[string]string of per-platform captions with a "default" key.
	Content any `json:"content"`
	// Channels are platform identifiers, e.g. ["instagram", "linkedin", "x"].
	Channels []string `json:"channels,omitempty"`
	// ScheduledAt is an ISO 8601 datetime. Omit to create a draft.
	ScheduledAt string `json:"scheduled_at,omitempty"`
	// MediaIDs are Media Library ids: either a []string shared across
	// platforms, or a map[string][]string keyed by platform. Entries may
	// also be MediaIDEntry values ({id, alt}) for per-media alt text.
	MediaIDs any `json:"media_ids,omitempty"`
	// MediaURLs are public media URLs: either a []string shared across
	// platforms, or a map[string][]string keyed by platform. Entries may
	// also be MediaURLEntry values ({url, alt}) for per-media alt text.
	MediaURLs any `json:"media_urls,omitempty"`
	// Type is the post type, e.g. "post", "story", "reel".
	Type   string `json:"type,omitempty"`
	Source string `json:"source,omitempty"`
	// Link share fields (LinkedIn / Facebook).
	LinkURL          string `json:"link_url,omitempty"`
	LinkTitle        string `json:"link_title,omitempty"`
	LinkDescription  string `json:"link_description,omitempty"`
	LinkThumbnailURL string `json:"link_thumbnail_url,omitempty"`
	// LocationID is an Instagram location tag (a Facebook Place id, see
	// Locations.Search).
	LocationID string `json:"location_id,omitempty"`
	// Collaborators are Instagram co-author usernames.
	Collaborators []string  `json:"collaborators,omitempty"`
	UserTags      []UserTag `json:"user_tags,omitempty"`
	// HashtagSet applies a saved hashtag set by name (case-insensitive) once
	// at create time; tags already in a caption are skipped; Instagram's
	// 30-hashtag cap returns error code hashtag_limit_exceeded.
	HashtagSet string `json:"hashtag_set,omitempty"`
	// HashtagSetID applies a saved hashtag set by id (see HashtagSet).
	HashtagSetID string `json:"hashtag_set_id,omitempty"`
	// HashtagPlacement is where the hashtags go: "caption_append" (default)
	// or "first_comment".
	HashtagPlacement string `json:"hashtag_placement,omitempty"`
	// HashtagPlatforms restricts the hashtags to a subset of Channels.
	HashtagPlatforms []string `json:"hashtag_platforms,omitempty"`
	// Tags are the post's tags: tag ids (int, int64) or names (string). A
	// name matches case-insensitively; a name that does not exist yet becomes
	// a new tag of the workspace. At most 20. Tags never go to a platform.
	Tags []any `json:"tags,omitempty"`
	// ApprovalWorkflowID routes the post through a saved approval workflow
	// (see ApprovalWorkflows.List). The post is created as "in_approval"
	// (approval_status "pending") instead of "scheduled"; its approvers are
	// notified and it publishes at ScheduledAt once the last step approves
	// (dashboard, or Posts.Approve). Requires ScheduledAt; not allowed with
	// PublishNow. Errors: 404 workflow_not_found, 400 validation_error.
	ApprovalWorkflowID string `json:"approval_workflow_id,omitempty"`
	// Draft marks a planned draft (omnisocials.Bool(true)). With ScheduledAt,
	// the post is stored as "draft" and keeps that time: it shows on the
	// dashboard calendar at that slot with a dashed outline, the scheduler
	// never publishes it, and a person schedules it from the composer (or
	// you do with Posts.Update and Draft false). Use it when an agent
	// proposes a slot that a human should confirm. Not allowed with
	// PublishNow or ApprovalWorkflowID (400 validation_error). Without
	// ScheduledAt it changes nothing: that post is a draft already.
	Draft *bool `json:"draft,omitempty"`
	// MediaFit is the image fit per channel for feed images whose ratio is
	// outside what a channel shows uncropped, keyed by platform id
	// ("instagram", "pinterest", ...), each "auto", "crop" or "keep". "auto"
	// (default): Instagram crops a tall or wide image to 4:5 / 1.91:1 around
	// the subject (Instagram cuts it to that window anyway and Meta cannot
	// boost a feed post outside it); Pinterest keeps a Pin taller than 2:3
	// and reports it. "crop" / "keep" force it per channel. Decisions come
	// back in the response's Warnings with Code "image_fit".
	MediaFit map[string]string `json:"media_fit,omitempty"`
	// CommentDMAutomation binds a comment-to-DM automation to this post
	// (Instagram or Facebook must be in Channels): a keyword in a comment is
	// answered with a DM, once per person, with an optional public reply
	// under the comment. Its Platforms picks the channels (default:
	// Instagram when the post goes there, else Facebook). Needs the
	// automations:write scope on the key (403 insufficient_scope, checked
	// before anything else); a bad object is a 400 validation_error whose
	// message starts with "comment_dm_automation: ". The response carries
	// Data.CommentDMAutomation (with Post nil, plus Platforms and
	// Automations); each automation starts listening once the post is live
	// on its channel.
	CommentDMAutomation *CommentDMAutomationInput `json:"comment_dm_automation,omitempty"`
	// VideoCover is the video thumbnail for a post whose media is one
	// video: {"type": "frame", "thumb_offset": 3000} or {"type": "custom",
	// "cover_url": "..."}, plus optional per-platform "overrides" keyed by
	// platform id. Applied on Instagram, Facebook, LinkedIn, TikTok (frame
	// only), Pinterest and YouTube Shorts (shown on Shorts only on channels
	// where YouTube has enabled custom Shorts thumbnails).
	VideoCover map[string]any `json:"video_cover,omitempty"`
	// Per-platform options. Pinterest accepts "product_tags": up to 24
	// product Pins of the connected Pinterest account, each as a Pin id
	// string (see Pinterest.ListProducts) or a Pin link. Products of other
	// merchants cannot be tagged. The tags are added right after the Pin is
	// published; a product Pinterest refuses never fails the post. More than
	// 24 entries or an invalid entry returns 400 validation_error.
	Pinterest      map[string]any       `json:"pinterest,omitempty"`
	YouTube        map[string]any       `json:"youtube,omitempty"`
	Instagram      map[string]any       `json:"instagram,omitempty"`
	Facebook       map[string]any       `json:"facebook,omitempty"`
	LinkedIn       map[string]any       `json:"linkedin,omitempty"`
	LinkedInPage   map[string]any       `json:"linkedin_page,omitempty"`
	TikTok         map[string]any       `json:"tiktok,omitempty"`
	X              *XPostOptions        `json:"x,omitempty"`
	Bluesky        *BlueskyPostOptions  `json:"bluesky,omitempty"`
	Mastodon       *MastodonPostOptions `json:"mastodon,omitempty"`
	Threads        *ThreadsPostOptions  `json:"threads,omitempty"`
	GoogleBusiness map[string]any       `json:"google_business,omitempty"`
	// Telegram holds the Telegram options; see TelegramPostOptions.
	Telegram *TelegramPostOptions `json:"telegram,omitempty"`
	// Discord holds the Discord options; see DiscordPostOptions.
	Discord *DiscordPostOptions `json:"discord,omitempty"`
	// LinkedInPoll holds non-sponsored LinkedIn poll(s), independent per
	// channel. Mutually exclusive with media and a link share on that
	// channel's post - a poll takes priority over both at publish time.
	LinkedInPoll *LinkedInPolls `json:"linkedin_poll,omitempty"`
}

// PostUpdateParams is the request body for Posts.Update. Only set fields are
// sent; drafts and scheduled posts can be updated.
type PostUpdateParams struct {
	// Content: plain string or map[string]string per-platform captions.
	Content     any    `json:"content,omitempty"`
	ScheduledAt string `json:"scheduled_at,omitempty"`
	// Draft is the planned-draft switch (omnisocials.Bool). false without
	// ScheduledAt schedules a draft at the time it already carries (400
	// validation_error when it has none or it is in the past). true without
	// ScheduledAt unschedules a scheduled post: it keeps its time and stays
	// on the calendar as a dashed draft, nothing publishes; a post waiting
	// for approval leaves its workflow. true with ScheduledAt moves the time
	// and keeps (or makes) the post a draft.
	Draft *bool `json:"draft,omitempty"`
	// MediaFit is the image fit per channel (same shape as
	// PostCreateParams.MediaFit). On update, MediaFit alone re-decides the
	// stored images ("keep" gives the original back). Decisions come back in
	// the response's Warnings with Code "image_fit".
	MediaFit map[string]string `json:"media_fit,omitempty"`
	// CommentDMAutomation: leave nil to keep the post's comment-to-DM
	// automations untouched, set a *CommentDMAutomationInput to replace them
	// (a channel no longer in its Platforms loses its automation), or set
	// omnisocials.Null to remove them all. Needs the automations:write
	// scope.
	CommentDMAutomation any `json:"comment_dm_automation,omitempty"`
	// Tags: leave nil to keep the post's tags, set a []any of tag ids or
	// names to replace them (a new name becomes a tag), or set
	// omnisocials.Null (or []any{}) to remove them all. An update that sets
	// only Tags works on every post, published and failed ones included.
	Tags     any      `json:"tags,omitempty"`
	Channels []string `json:"channels,omitempty"`
	// MediaIDs / MediaURLs: same shapes as PostCreateParams, including
	// MediaIDEntry / MediaURLEntry values for per-media alt text.
	MediaIDs  any    `json:"media_ids,omitempty"`
	MediaURLs any    `json:"media_urls,omitempty"`
	Type      string `json:"type,omitempty"`
	// LinkURL is the link card (LinkedIn / Facebook text posts), as on
	// create: leave nil to keep the card, set an http(s) URL string to set
	// it (the same URL as stored keeps the stored title, description and
	// thumbnail; another URL starts a new card with only this request's
	// link fields), or set omnisocials.Null (or "") to remove the card.
	LinkURL any `json:"link_url,omitempty"`
	// LinkTitle, LinkDescription and LinkThumbnailURL: leave nil to keep,
	// set a string to set, omnisocials.Null (or "") to clear. Without
	// LinkURL they change the stored card (a post without a card answers
	// 400). LinkThumbnailURL must be http(s): unlike create, which drops a
	// bad thumbnail, an update answers 400.
	LinkTitle        any       `json:"link_title,omitempty"`
	LinkDescription  any       `json:"link_description,omitempty"`
	LinkThumbnailURL any       `json:"link_thumbnail_url,omitempty"`
	LocationID       string    `json:"location_id,omitempty"`
	Collaborators    []string  `json:"collaborators,omitempty"`
	UserTags         []UserTag `json:"user_tags,omitempty"`
	// VideoCover replaces the stored video cover wholesale (same shape as
	// PostCreateParams.VideoCover).
	VideoCover map[string]any `json:"video_cover,omitempty"`
	// Pinterest replaces the stored Pinterest options wholesale, so leave
	// "product_tags" out (or send an empty list) to remove the product tags.
	Pinterest    map[string]any `json:"pinterest,omitempty"`
	YouTube      map[string]any `json:"youtube,omitempty"`
	Instagram    map[string]any `json:"instagram,omitempty"`
	Facebook     map[string]any `json:"facebook,omitempty"`
	LinkedIn     map[string]any `json:"linkedin,omitempty"`
	LinkedInPage map[string]any `json:"linkedin_page,omitempty"`
	TikTok       map[string]any `json:"tiktok,omitempty"`
	// X: set ThreadParts to omnisocials.Null to clear thread mode; omit to
	// leave the existing thread untouched.
	X *XPostOptionsUpdate `json:"x,omitempty"`
	// Bluesky: set ThreadParts to omnisocials.Null to clear thread mode.
	Bluesky *BlueskyPostOptionsUpdate `json:"bluesky,omitempty"`
	// Mastodon: set ThreadParts to omnisocials.Null to clear thread mode.
	Mastodon *MastodonPostOptionsUpdate `json:"mastodon,omitempty"`
	// Threads: set ThreadParts to omnisocials.Null to clear thread mode.
	Threads        *ThreadsPostOptionsUpdate `json:"threads,omitempty"`
	GoogleBusiness map[string]any            `json:"google_business,omitempty"`
	// Telegram merges into the stored Telegram options; see
	// TelegramPostOptionsUpdate.
	Telegram *TelegramPostOptionsUpdate `json:"telegram,omitempty"`
	// Discord: leave nil to keep the stored Discord options, set a
	// *DiscordPostOptionsUpdate to merge into them (see
	// DiscordPostOptionsUpdate), or set omnisocials.Null to remove every
	// Discord option.
	Discord any `json:"discord,omitempty"`
	// LinkedInPoll replaces wholesale - send the full desired state for
	// both channels. Leave nil to leave both channels' polls untouched, set
	// a *LinkedInPolls to add/replace poll(s), or set a channel field to
	// omnisocials.Null within a map[string]any payload to clear just that
	// channel's poll and revert it to a normal post.
	LinkedInPoll any `json:"linkedin_poll,omitempty"`
}

// PostListParams filters Posts.List.
type PostListParams struct {
	// Status filters by post status: "draft", "in_approval", "scheduled",
	// "posting", "published", "failed", "warning". "in_approval" = waiting for
	// a reviewer in an approval workflow.
	Status string
	// Limit is the max items to return (default 20, max 100).
	Limit int
	// Offset is the number of items to skip (default 0).
	Offset int
	// StartDate keeps posts whose schedule_at is on or after this moment (for
	// a post sent at once: when it was sent). "YYYY-MM-DD" (that UTC day),
	// "YYYY-MM" (the whole month) or an ISO 8601 datetime.
	StartDate string
	// EndDate keeps posts whose schedule_at is on or before this moment
	// (inclusive). Same formats as StartDate.
	EndDate string
	// Tag keeps posts with this tag: a tag id or name. Comma separate
	// several to match posts with any of them. An unknown tag answers 404
	// tag_not_found.
	Tag string
}

// RecentPlatformPostsParams filters Posts.RecentPlatform.
type RecentPlatformPostsParams struct {
	// Limit is the max posts per platform.
	Limit int
	// Platforms restricts the fetch, e.g. ["instagram", "x"]. Empty fetches
	// all connected platforms.
	Platforms []string
}

// Post is a post as returned by the API.
// StorySlide is one published slide of a multi-slide story.
type StorySlide struct {
	Index        int     `json:"index"`
	NativePostID string  `json:"native_post_id"`
	URL          *string `json:"url,omitempty"`
	MediaURL     *string `json:"media_url,omitempty"`
	MediaType    string  `json:"media_type,omitempty"`
	PublishedAt  *string `json:"published_at,omitempty"`
}

type Post struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Type   string `json:"type,omitempty"`
	// Tags are the post's tags (see Tags).
	Tags []Tag `json:"tags,omitempty"`
	// TrialReel is set when the post is an Instagram Trial Reel, nil
	// otherwise.
	TrialReel *TrialReel `json:"trial_reel,omitempty"`
	// Content is either a plain string or a per-platform map (decoded as
	// map[string]any) with a "default" key.
	Content any `json:"content"`
	// Accounts are the platform identifiers the post targets.
	Accounts []string `json:"accounts,omitempty"`
	// Media is either a []string of URLs shared across platforms or a
	// per-platform map. Items include an optional "alt" accessibility
	// description when one was set. A channel entry decided by MediaFit also
	// carries "fit" ("crop" or "keep") and, when cropped, "crop" ({of, id?,
	// ratio, focus: {x, y} or null}: the original it was cut from, the
	// crop's ratio and the focus point).
	Media any `json:"media,omitempty"`
	// ScheduleAt is the scheduled publish time (nil for drafts).
	ScheduleAt     *string `json:"schedule_at,omitempty"`
	ApprovalStatus *string `json:"approval_status,omitempty"`
	// AppURL is a deep link to this post inside the OmniSocials app.
	AppURL string `json:"app_url,omitempty"`
	// PublishedURLs maps platform -> live post URL once published.
	PublishedURLs map[string]string `json:"published_urls,omitempty"`
	// StorySlides lists every published slide per platform for multi-slide
	// stories (PublishedURLs keeps only the first slide).
	StorySlides      map[string][]StorySlide `json:"story_slides,omitempty"`
	LocationID       string                  `json:"location_id,omitempty"`
	Collaborators    []string                `json:"collaborators,omitempty"`
	UserTags         []UserTag               `json:"user_tags,omitempty"`
	LinkURL          string                  `json:"link_url,omitempty"`
	LinkTitle        string                  `json:"link_title,omitempty"`
	LinkDescription  string                  `json:"link_description,omitempty"`
	LinkThumbnailURL string                  `json:"link_thumbnail_url,omitempty"`
	// VideoCover is the stored video thumbnail (type, thumb_offset,
	// cover_url, overrides); nil when none was chosen.
	VideoCover map[string]any `json:"video_cover,omitempty"`
	// Per-platform options echoed back in the request shape (X, Bluesky,
	// Mastodon, and Threads include thread_parts; Threads includes a
	// "location" object {id, name, address, city, country} when a location
	// tag is set and "topic_tag" when a topic is set; comment-capable platforms include first_comment /
	// first_comment_result; Pinterest includes product_tags and, on a
	// published post that had tags, the read-only product_tags_result
	// {requested, tagged, skipped: [{pin_id, reason}], error}).
	Pinterest      map[string]any `json:"pinterest,omitempty"`
	YouTube        map[string]any `json:"youtube,omitempty"`
	Instagram      map[string]any `json:"instagram,omitempty"`
	Facebook       map[string]any `json:"facebook,omitempty"`
	LinkedIn       map[string]any `json:"linkedin,omitempty"`
	LinkedInPage   map[string]any `json:"linkedin_page,omitempty"`
	TikTok         map[string]any `json:"tiktok,omitempty"`
	X              map[string]any `json:"x,omitempty"`
	Bluesky        map[string]any `json:"bluesky,omitempty"`
	Mastodon       map[string]any `json:"mastodon,omitempty"`
	Threads        map[string]any `json:"threads,omitempty"`
	GoogleBusiness map[string]any `json:"google_business,omitempty"`
	// Telegram echoes the Telegram options and, once the post was sent,
	// "result" {chat_id, message_ids, pinned, pin_error, text_message_id,
	// link_public, link_private, sent_at}.
	Telegram map[string]any `json:"telegram,omitempty"`
	// Discord echoes the Discord options and, once the post was sent,
	// "result" {webhook_id, guild_id, channel_id, thread_id, message_id, url,
	// sent_at, link_message_id, video_links, warnings (string codes)}.
	Discord map[string]any `json:"discord,omitempty"`
	// LinkedInPoll holds the non-sponsored LinkedIn poll(s) on this post,
	// echoed back per channel when either is one.
	LinkedInPoll *LinkedInPolls `json:"linkedin_poll,omitempty"`
	// CommentDMAutomation is the comment-to-DM automation bound to this post
	// (with Post nil, plus Platforms and Automations, one per channel) on a
	// post that goes to Instagram or Facebook; nil when it has none. Set on
	// Posts.Get, and on the create / update response when the request
	// carried the field.
	CommentDMAutomation *Automation `json:"comment_dm_automation,omitempty"`
	// Errors maps platform -> user-friendly error message. Populated when
	// Status is "failed" or "warning"; only failed platforms appear.
	Errors    map[string]string `json:"errors,omitempty"`
	Source    *string           `json:"source,omitempty"`
	CreatedAt string            `json:"created_at,omitempty"`
	UpdatedAt string            `json:"updated_at,omitempty"`
	// RetryOf is set when this post was created by the dashboard "retry as
	// new post" flow: the ID of the original failed post it retries.
	RetryOf string `json:"retry_of,omitempty"`
	// Retries is set on a post that has been retried as a new post: the IDs
	// of its retry posts. A "published" post with empty PublishedURLs and
	// Retries set is a resolved failure, not a second publish.
	Retries []string `json:"retries,omitempty"`
}

// PostRetryResult is the data payload of Posts.Retry.
type PostRetryResult struct {
	// ID of the post being retried.
	ID string `json:"id"`
	// Status of the post after queueing, e.g. "posting".
	Status string `json:"status"`
	// Platforms are the failed platforms being retried.
	Platforms []string `json:"platforms"`
	// Message is a human-readable confirmation.
	Message string `json:"message"`
}

// PostApproveResult is the data payload of Posts.Approve.
type PostApproveResult struct {
	ID string `json:"id"`
	// Status is the post's status after this call: "in_approval" (more
	// steps remain), "scheduled", or "posting".
	Status string `json:"status"`
	// ApprovalStatus is "pending" or "approved".
	ApprovalStatus string `json:"approval_status"`
	Message        string `json:"message,omitempty"`
}

// PostRejectResult is the data payload of Posts.Reject.
type PostRejectResult struct {
	ID string `json:"id"`
	// Status is always "rejected".
	Status string `json:"status"`
	// ApprovalStatus is always "rejected".
	ApprovalStatus string `json:"approval_status"`
	Message        string `json:"message,omitempty"`
}

// PostApproveParams is the optional request body for Posts.Approve.
type PostApproveParams struct {
	// StepOrder is the workflow step you reviewed: CurrentStep of
	// Posts.GetApproval. When the review is on another step now, nothing is
	// approved and the call returns a 409 *APIError with Code
	// "step_changed" (the step the review is on now is
	// error.current_step_order in its Body). A whole number from 1, else 400
	// validation_error. 0 leaves it out: the call then acts on whatever
	// step is current.
	StepOrder int `json:"step_order,omitempty"`
}

// PostRejectParams is the optional request body for Posts.Reject.
type PostRejectParams struct {
	// Comment is shown to the requester and other approvers in the post's
	// review thread. Optional, at most 2000 characters.
	Comment string `json:"comment,omitempty"`
	// StepOrder is the workflow step you reviewed, as on PostApproveParams.
	// 0 leaves it out.
	StepOrder int `json:"step_order,omitempty"`
}

// PostApprovalUser is a person named in a post's approval review.
type PostApprovalUser struct {
	// ID is the user id.
	ID   string  `json:"id"`
	Name *string `json:"name"`
}

// PostApprovalWorkflow names the workflow a post's review runs on.
type PostApprovalWorkflow struct {
	// ID is nil for a one-off approval that was not made from a saved
	// workflow.
	ID   *string `json:"id"`
	Name string  `json:"name"`
}

// PostApprovalApprover is one approver on a step of a post's approval
// review.
type PostApprovalApprover struct {
	// ID is the approver's user id.
	ID    string  `json:"id"`
	Name  *string `json:"name"`
	Email *string `json:"email"`
	// Status is "pending", "approved", or "rejected".
	Status string `json:"status"`
	// DecidedAt is when this approver decided; nil while pending.
	DecidedAt *string `json:"decided_at"`
	// Comment is the reason this approver gave with a rejection; nil
	// otherwise.
	Comment *string `json:"comment"`
}

// PostApprovalStep is one step of a post's approval review.
type PostApprovalStep struct {
	// Order is the 1-based step order; steps are approved in order.
	Order int    `json:"order"`
	Name  string `json:"name"`
	// RequireMode is "any" (one approver of the step is enough) or "all"
	// (every approver must approve).
	RequireMode string `json:"require_mode"`
	// Status is "pending", "approved", or "rejected".
	Status    string                 `json:"status"`
	Approvers []PostApprovalApprover `json:"approvers"`
}

// PostApprovalRejection says who rejected the post, why, when, and on
// which step.
type PostApprovalRejection struct {
	By     PostApprovalUser `json:"by"`
	Reason *string          `json:"reason"`
	At     *string          `json:"at"`
	// Step is the order of the step the rejection happened on.
	Step *int `json:"step"`
}

// PostApprovalComment is one entry of the review thread.
type PostApprovalComment struct {
	ID string `json:"id"`
	// Author is nil when the author is not known.
	Author  *PostApprovalUser `json:"author"`
	Message string            `json:"message"`
	// Account is the channel the comment is about ("instagram",
	// "linkedin_page", ...); nil means the whole post.
	Account   *string `json:"account"`
	CreatedAt string  `json:"created_at"`
}

// PostApproval is the data payload of Posts.GetApproval: the approval
// review of a post.
type PostApproval struct {
	PostID string `json:"post_id"`
	// Status is "none", "pending", "approved", or "rejected". "none" means
	// the post has no approval workflow: Workflow, RequestedBy,
	// RequestedAt, CurrentStep and Rejection are nil, and Steps and
	// Comments are empty.
	Status      string                `json:"status"`
	Workflow    *PostApprovalWorkflow `json:"workflow"`
	RequestedBy *PostApprovalUser     `json:"requested_by"`
	RequestedAt *string               `json:"requested_at"`
	// CurrentStep is the order of the step the post waits on; nil when the
	// review ended.
	CurrentStep *int               `json:"current_step"`
	Steps       []PostApprovalStep `json:"steps"`
	// Rejection is set when an approver rejected the post; nil otherwise.
	Rejection *PostApprovalRejection `json:"rejection"`
	// Comments is the review thread, oldest first. It includes the entries
	// OmniSocials writes when a reviewer edits the post.
	Comments []PostApprovalComment `json:"comments"`
}

// RecentPlatformPostsResponse is the Posts.RecentPlatform response: recent
// posts fetched live from the connected platform APIs.
type RecentPlatformPostsResponse struct {
	Data  []map[string]any `json:"data"`
	Count int              `json:"count"`
	// ConnectedPlatforms lists the workspace's connected platforms.
	ConnectedPlatforms []string `json:"connected_platforms,omitempty"`
	// Errors maps platform -> fetch error, for platforms that failed.
	Errors      map[string]any `json:"errors,omitempty"`
	Note        string         `json:"note,omitempty"`
	CurrentDate string         `json:"current_date,omitempty"`
}

// List calls `GET /posts`: posts in the workspace, newest first. With
// StartDate or EndDate the posts come in calendar order (earliest first).
func (s *PostsService) List(ctx context.Context, params *PostListParams) (*ListResponse[Post], error) {
	query := url.Values{}
	if params != nil {
		if params.Status != "" {
			query.Set("status", params.Status)
		}
		if params.Limit > 0 {
			query.Set("limit", strconv.Itoa(params.Limit))
		}
		if params.Offset > 0 {
			query.Set("offset", strconv.Itoa(params.Offset))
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
	}
	var out ListResponse[Post]
	if err := s.client.get(ctx, "/posts", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get calls `GET /posts/:id`: fetch a single post.
func (s *PostsService) Get(ctx context.Context, id string) (*ItemResponse[Post], error) {
	var out ItemResponse[Post]
	if err := s.client.get(ctx, "/posts/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RecentPlatform calls `GET /posts/recent-platform`: recent posts fetched
// live from the connected platform APIs (including content published outside
// OmniSocials). The fallback for brand-new workspaces where List is empty.
// Requires the analytics:read scope.
func (s *PostsService) RecentPlatform(ctx context.Context, params *RecentPlatformPostsParams) (*RecentPlatformPostsResponse, error) {
	query := url.Values{}
	if params != nil {
		if params.Limit > 0 {
			query.Set("limit", strconv.Itoa(params.Limit))
		}
		if len(params.Platforms) > 0 {
			query.Set("platforms", strings.Join(params.Platforms, ","))
		}
	}
	var out RecentPlatformPostsResponse
	if err := s.client.get(ctx, "/posts/recent-platform", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Create calls `POST /posts/create`: create a draft or scheduled post. When
// the post targets X and its text (or any thread part) contains a URL, the
// response's Warnings field carries a PostWarning with code
// "x_url_post_credits" (X's link-post fee, passed through as prepaid credits
// at publish time).
//
// Separately, a non-draft Create (ScheduledAt set) reserves the post's
// credit cost up front: if that would push the company's total reserved
// credits for scheduled X link posts past its balance, Create returns a 402
// *APIError with Code "x_credits_insufficient" and Body carrying
// error.details {credits_required, credits_balance, credits_reserved} (402
// isn't one of the typed subclasses, so match it with errors.As against
// *APIError and check Status/Code). Drafts are never gated, and posts
// publishing before 2026-08-14 are never gated. The same gate applies to
// CreateAndPublish, Update, and Publish. It is distinct from the
// x_url_post_credits warning above (create-time, non-blocking) and from the
// publish-time-only-X-target-fails behavior once enforcement starts.
//
// The same Warnings field carries one PostWarning with Code "image_fit" per
// channel decision on a feed image whose ratio is outside what the channel
// shows uncropped (Action "cropped", "kept" or "crop_failed");
// PostCreateParams.MediaFit steers it per channel.
//
// A body field or channel option the endpoint does not read is no error,
// but Warnings then starts with a PostWarning with Code "ignored_fields"
// whose Fields lists them (e.g. ["linkedin.firstComment"]); nothing under
// them was saved.
//
// A media id that is still processing (a large video is checked and
// converted after upload) returns a 409 *APIError with Code
// "media_processing" and nothing is created: wait until Media.Get says
// "ready", then send the same request again. A file whose processing failed
// returns 400 "invalid_media": upload it again.
func (s *PostsService) Create(ctx context.Context, params *PostCreateParams) (*ItemResponse[Post], error) {
	var out ItemResponse[Post]
	if err := s.client.postOnce(ctx, "/posts/create", jsonBody(params), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateAndPublish calls `POST /posts/create-and-publish`: create a post and
// publish it immediately. See Create for the Warnings field on X link posts
// and the 402 "x_credits_insufficient" schedule-time credit gate (it also
// applies here, since this is a non-draft create), and for the 409
// "media_processing" / 400 "invalid_media" answers.
func (s *PostsService) CreateAndPublish(ctx context.Context, params *PostCreateParams) (*ItemResponse[Post], error) {
	var out ItemResponse[Post]
	if err := s.client.postOnce(ctx, "/posts/create-and-publish", jsonBody(params), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update calls `PATCH /posts/:id`: update a draft or scheduled post. See
// Create for the 402 "x_credits_insufficient" schedule-time credit gate: it
// also applies here when the update schedules a draft, adds X, or edits the
// text/link of a scheduled X link post. Like Create, the response's Warnings
// field can carry "image_fit" entries when the update changes the images or
// MediaFit (MediaFit alone re-decides the stored images; "keep" gives the
// original back), and an "ignored_fields" entry first when the body has
// top-level fields the update does not read (listed in Fields).
//
// 409 answers, where nothing is changed: "post_publishing" while the post
// is publishing (status "posting") or a retry publishes one of its channels
// (poll Get until "published", "warning" or "failed"; an update with only
// Tags still works); "review_required" when changes were requested on the
// post (ApprovalStatus "rejected") and the update would schedule it (it
// needs a new review: create it again with ApprovalWorkflowID; saving it as
// a draft works); "media_processing" as on Create.
func (s *PostsService) Update(ctx context.Context, id string, params *PostUpdateParams) (*ItemResponse[Post], error) {
	var out ItemResponse[Post]
	if err := s.client.patch(ctx, "/posts/"+url.PathEscape(id), jsonBody(params), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete calls `DELETE /posts/:id`: remove a post from OmniSocials (204 on
// success). The live post stays on the platform. While the post is
// publishing (status "posting") or a retry publishes one of its channels,
// the error is a 409 *APIError with Code "post_publishing" and nothing is
// deleted: poll Get until "published", "warning" or "failed", then delete
// it.
func (s *PostsService) Delete(ctx context.Context, id string) error {
	return s.client.del(ctx, "/posts/"+url.PathEscape(id))
}

// Publish calls `POST /posts/:id/publish`: publish a draft or scheduled post
// now. See Create for the 402 "x_credits_insufficient" schedule-time credit
// gate: it also runs here as a pre-flight check before an X link post is
// queued to publish. A post on which changes were requested in its approval
// workflow (ApprovalStatus "rejected") returns a 409 "review_required"
// *APIError: it publishes only after a new review (create it again with
// ApprovalWorkflowID).
func (s *PostsService) Publish(ctx context.Context, id string) (*ItemResponse[Post], error) {
	var out ItemResponse[Post]
	if err := s.client.postOnce(ctx, "/posts/"+url.PathEscape(id)+"/publish", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Retry calls `POST /posts/:id/retry`: retry the failed platforms of a
// "failed" or "warning" (partially failed) post, on the same post. Only the
// platforms that failed are re-published; platforms that already succeeded
// are never posted again. Asynchronous: a 200 means the retry is queued -
// poll Get for the outcome. Max 3 retries per platform. While another retry
// runs (a second request, the dashboard, the automatic retry) the error is a
// 409 "retry_in_progress" *APIError and nothing is queued: poll Get and retry
// once the post is "failed" or "warning" again.
func (s *PostsService) Retry(ctx context.Context, id string) (*ItemResponse[PostRetryResult], error) {
	var out ItemResponse[PostRetryResult]
	if err := s.client.post(ctx, "/posts/"+url.PathEscape(id)+"/retry", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Approve calls `POST /posts/:id/approve`: approve the current step of a
// post's approval workflow, on behalf of the user who owns this API key.
// That user must be a listed approver for the workflow's CURRENT step:
// steps approve in order, so an approver on a later step gets a 403
// "forbidden" error until earlier steps clear. Only works on a post with
// ApprovalStatus "pending". If this is the last step, the post finalizes
// immediately ("scheduled" or "posting"); otherwise it stays "in_approval"
// and the next step's approvers are notified.
//
// params is optional: pass &PostApproveParams{StepOrder: n} with n the
// CurrentStep of GetApproval, the step you reviewed. When the review is on
// another step now (somebody decided since you read it, or a retried call
// already went through), nothing is approved and the error is a 409
// *APIError with Code "step_changed"; error.current_step_order in its Body
// is the step the review is on now. Read the approval again before you
// decide. Without a step the call approves whatever step is current, so a
// retry after a timeout can approve the next step too.
func (s *PostsService) Approve(ctx context.Context, id string, params ...*PostApproveParams) (*ItemResponse[PostApproveResult], error) {
	var body any
	if len(params) > 0 && params[0] != nil && params[0].StepOrder != 0 {
		body = params[0]
	}
	var out ItemResponse[PostApproveResult]
	if err := s.client.post(ctx, "/posts/"+url.PathEscape(id)+"/approve", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Reject calls `POST /posts/:id/reject`: reject a post's approval workflow,
// on behalf of the user who owns this API key. Same approver requirement as
// Approve. Unlike approval, a rejection stops the WHOLE workflow immediately
// (not just the current step): the post's status becomes "rejected".
// params may be nil (no comment) or carry an optional Comment shown to the
// requester and other approvers, and an optional StepOrder (the CurrentStep
// of GetApproval). When the review moved on, nothing is rejected and the
// error is a 409 "step_changed" *APIError with current_step_order in its
// Body.
func (s *PostsService) Reject(ctx context.Context, id string, params *PostRejectParams) (*ItemResponse[PostRejectResult], error) {
	var out ItemResponse[PostRejectResult]
	if err := s.client.post(ctx, "/posts/"+url.PathEscape(id)+"/reject", jsonBody(params), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetApproval calls `GET /posts/:id/approval`: the approval review of a
// post - every step with its approvers and their decisions, the rejection
// with its reason, and the comment thread. Use it when ApprovalStatus is
// "rejected" to learn who rejected the post and why, or while it is
// "pending" to see who the post waits for. A post without an approval
// workflow returns Status "none" with empty Steps and Comments. Read-only;
// requires the posts:read scope.
func (s *PostsService) GetApproval(ctx context.Context, id string) (*ItemResponse[PostApproval], error) {
	var out ItemResponse[PostApproval]
	if err := s.client.get(ctx, "/posts/"+url.PathEscape(id)+"/approval", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
