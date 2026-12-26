package omnisocials

import "encoding/json"

// Shared request/response types. Request field names are ported from the
// canonical MCP client (mcp-server/src/client.ts); response shapes follow the
// live API (backend/routes/api/v1). Deep platform-specific blobs stay as
// map[string]any passthrough on purpose.

// ---- Envelope ---------------------------------------------------------------

// Pagination describes a list response's paging block.
type Pagination struct {
	Total   int  `json:"total"`
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	HasMore bool `json:"has_more"`
}

// ItemResponse is the single-item envelope `{ "data": {...} }`. The body is
// returned as-is: the `data` field is not unwrapped.
type ItemResponse[T any] struct {
	Data    T      `json:"data"`
	Message string `json:"message,omitempty"`
	// Warnings are non-blocking notices, present only on post create and
	// update responses that trigger one (ignored_fields: top-level body
	// fields the endpoint did not read; x_url_post_credits: X's link-post
	// fee passed through as prepaid credits; image_fit: a feed image cropped
	// or kept for a channel). Nil otherwise.
	Warnings []PostWarning `json:"warnings,omitempty"`
}

// PostWarning is one entry of the optional top-level `warnings` array on post
// create and update responses. Three codes. "ignored_fields" (first in the
// array when present): body fields and channel options the endpoint does
// not read, listed in Fields ("publish_now", "linkedin.firstComment");
// nothing under them was saved (channel options go at the top level,
// `"linkedin": {"first_comment": ...}`, or under "platforms").
// "x_url_post_credits": X bills API posts whose text contains a URL at a
// premium, and OmniSocials passes that through as prepaid credits (20
// credits per URL-containing tweet; threads billed per part with a link).
// Debiting starts at EnforceFrom (2026-08-14); if the company balance can't
// cover it at publish time, only the X target fails and can be retried
// after topping up in the dashboard (Settings -> Organisation -> Billing ->
// Credits). Posts without links stay free.
// "image_fit": a feed image whose ratio is outside what a channel shows
// uncropped; Action says what was done for that channel (see
// PostCreateParams.MediaFit), with Platform, MediaURL, Ratio, Target and
// CropURL.
type PostWarning struct {
	// Code is the warning identifier: "ignored_fields",
	// "x_url_post_credits" or "image_fit".
	Code string `json:"code"`
	// Message is a human-readable explanation.
	Message string `json:"message"`
	// Fields are the top-level body fields the endpoint did not read, e.g.
	// ["platforms"] (ignored_fields; at most 20, each cut to 64 characters).
	Fields []string `json:"fields,omitempty"`
	// CreditsRequired is the credits this post will use when it publishes.
	CreditsRequired int `json:"credits_required,omitempty"`
	// CreditsBalance is the company's current credit balance (nil if
	// unavailable).
	CreditsBalance *int `json:"credits_balance,omitempty"`
	// Enforced reports whether the credit debit is enforced yet
	// (warning-only before EnforceFrom).
	Enforced bool `json:"enforced,omitempty"`
	// EnforceFrom is the ISO date enforcement starts, e.g. "2026-08-14".
	EnforceFrom string `json:"enforce_from,omitempty"`
	// Platform is the channel an image_fit decision is for, e.g.
	// "instagram".
	Platform string `json:"platform,omitempty"`
	// MediaURL is the original image of an image_fit decision.
	MediaURL string `json:"media_url,omitempty"`
	// Ratio is the image's ratio, e.g. "9:16" (image_fit).
	Ratio string `json:"ratio,omitempty"`
	// Target is the channel's window, e.g. "4:5" (image_fit).
	Target string `json:"target,omitempty"`
	// Action is what happened for that channel: "cropped", "kept" or
	// "crop_failed" (image_fit).
	Action string `json:"action,omitempty"`
	// CropURL is the cropped file when Action is "cropped" (image_fit).
	CropURL string `json:"crop_url,omitempty"`
}

// ListResponse is the list envelope `{ "data": [...], "pagination": {...} }`.
type ListResponse[T any] struct {
	Data       []T         `json:"data"`
	Pagination *Pagination `json:"pagination,omitempty"`
}

// ---- Nullable field helper --------------------------------------------------

// Null is an explicit JSON null for update fields that distinguish "omitted"
// from "cleared". Assign it to fields typed `any` that document Null support,
// e.g. MediaUpdateParams.FolderID (move to root), FolderUpdateParams.ParentID
// (move to top level), or XPostOptionsUpdate.ThreadParts (clear thread mode).
var Null = json.RawMessage("null")

// Bool returns a pointer to v, for optional boolean params.
func Bool(v bool) *bool { return &v }

// String returns a pointer to v, for optional string params (including
// explicit empty strings, e.g. clearing a media item's name).
func String(v string) *string { return &v }

// Int returns a pointer to v, for optional integer params.
func Int(v int) *int { return &v }

// Float64 returns a pointer to v, for optional float params.
func Float64(v float64) *float64 { return &v }

// ---- Media entries (alt text) -------------------------------------------------

// MediaURLEntry is one media_urls entry carrying per-media alt text
// (accessibility description, max 1500 chars). Alt text is delivered to
// Mastodon (media description), Bluesky (embed alt), X (photo/GIF media
// metadata), Pinterest (pin alt_text fallback), Instagram (images), and
// LinkedIn (images). Plain string entries and MediaURLEntry values can be
// mixed in the same []any slice.
type MediaURLEntry struct {
	// URL is the public media URL.
	URL string `json:"url"`
	// Alt is the accessibility description (max 1500 chars).
	Alt string `json:"alt,omitempty"`
}

// MediaIDEntry is one media_ids entry carrying per-media alt text. See
// MediaURLEntry for which platforms receive alt text.
type MediaIDEntry struct {
	// ID is the Media Library id.
	ID string `json:"id"`
	// Alt is the accessibility description (max 1500 chars).
	Alt string `json:"alt,omitempty"`
}

// ---- Thread parts (X / Bluesky / Mastodon / Threads) -------------------------

// ThreadPart is one segment of a thread on X (max 280 chars, 25,000 for
// Premium/Premium+ accounts), Bluesky (max 300 graphemes), Mastodon (max 500
// chars by default), or Threads (max 500 chars). Media per part (MediaIDs +
// MediaURLs combined): X up to 20 images, or 1 video or GIF; Bluesky up to 10
// images, or 1 video; Mastodon up to 4; Threads up to 20, images and videos
// mixed.
type ThreadPart struct {
	// Text is the part's text.
	Text string `json:"text"`
	// MediaIDs are Library ids from a media upload: a []string, or a
	// []MediaIDEntry (or mixed []any) for per-media alt text.
	MediaIDs any `json:"media_ids,omitempty"`
	// MediaURLs are public external URLs: a []string, or a []MediaURLEntry
	// (or mixed []any) for per-media alt text.
	MediaURLs any `json:"media_urls,omitempty"`
}

// ChannelPoll is a poll on an X, Threads or Mastodon post (the post text is
// the question). X: 2 to 4 options of up to 25 characters, DurationMinutes
// 5 to 10080 (default 1440). Threads: 2 to 4 options of 1 to 25 characters,
// closed by Threads after 24 hours. Mastodon: options and ExpiresIn (seconds)
// within the instance's limits, plus Multiple and HideTotals. A poll and
// media do not go together on these platforms; on a thread the poll goes on
// the first part.
type ChannelPoll struct {
	Options         []string `json:"options"`
	DurationMinutes int      `json:"duration_minutes,omitempty"`
	ExpiresIn       int      `json:"expires_in,omitempty"`
	Multiple        *bool    `json:"multiple,omitempty"`
	HideTotals      *bool    `json:"hide_totals,omitempty"`
}

// XPostOptions holds X (Twitter) specific options for post creation.
type XPostOptions struct {
	// ReplySettings: "" (everyone), "following", or "mentionedUsers".
	ReplySettings   string `json:"reply_settings,omitempty"`
	PaidPartnership *bool  `json:"paid_partnership,omitempty"`
	MadeWithAI      *bool  `json:"made_with_ai,omitempty"`
	// Poll on the tweet; see ChannelPoll.
	Poll *ChannelPoll `json:"poll,omitempty"`
	// ThreadParts: provide 2-25 parts to publish as a thread. Omit for a
	// single tweet.
	ThreadParts []ThreadPart `json:"thread_parts,omitempty"`
}

// XPostOptionsUpdate is the update-side variant of XPostOptions.
type XPostOptionsUpdate struct {
	ReplySettings   *string `json:"reply_settings,omitempty"`
	PaidPartnership *bool   `json:"paid_partnership,omitempty"`
	MadeWithAI      *bool   `json:"made_with_ai,omitempty"`
	// Poll: leave nil to keep the existing poll untouched, set a
	// *ChannelPoll to replace it, or set omnisocials.Null to remove it.
	Poll any `json:"poll,omitempty"`
	// ThreadParts: leave nil to keep the existing thread untouched, set a
	// []ThreadPart to replace it, or set omnisocials.Null to clear thread
	// mode (revert to a single tweet).
	ThreadParts any `json:"thread_parts,omitempty"`
}

// BlueskyPostOptions holds Bluesky specific options for post creation.
type BlueskyPostOptions struct {
	// ThreadParts: provide 2-25 parts to publish as a thread. Omit for a
	// single post.
	ThreadParts []ThreadPart `json:"thread_parts,omitempty"`
}

// BlueskyPostOptionsUpdate is the update-side variant of BlueskyPostOptions.
type BlueskyPostOptionsUpdate struct {
	// ThreadParts: leave nil to keep the existing thread untouched, set a
	// []ThreadPart to replace it, or set omnisocials.Null to clear thread
	// mode (revert to a single post).
	ThreadParts any `json:"thread_parts,omitempty"`
}

// MastodonPostOptions holds Mastodon specific options for post creation.
type MastodonPostOptions struct {
	// Poll on the status; see ChannelPoll.
	Poll *ChannelPoll `json:"poll,omitempty"`
	// ThreadParts: provide 2-25 parts to publish as a thread. Omit for a
	// single status.
	ThreadParts []ThreadPart `json:"thread_parts,omitempty"`
}

// MastodonPostOptionsUpdate is the update-side variant of MastodonPostOptions.
type MastodonPostOptionsUpdate struct {
	// Poll: leave nil to keep the existing poll untouched, set a
	// *ChannelPoll to replace it, or set omnisocials.Null to remove it.
	Poll any `json:"poll,omitempty"`
	// ThreadParts: leave nil to keep the existing thread untouched, set a
	// []ThreadPart to replace it, or set omnisocials.Null to clear thread
	// mode (revert to a single status).
	ThreadParts any `json:"thread_parts,omitempty"`
}

// TelegramButton is one link button under a Telegram post (one per row).
type TelegramButton struct {
	// Text is the label, 1 to 64 characters.
	Text string `json:"text"`
	// URL is an https://, http:// or tg:// link.
	URL string `json:"url"`
}

// TelegramPoll is a native Telegram poll. The post text is the question
// (max 300 characters); a poll carries no media and no buttons.
type TelegramPoll struct {
	// Options: 2 to 12 answers of up to 100 characters, all different.
	Options []string `json:"options"`
	// OpenPeriod is the number of seconds the poll stays open (5 to
	// 2628000). 0 keeps it open until it is closed in Telegram.
	OpenPeriod int `json:"open_period,omitempty"`
	// Multiple allows several answers per person.
	Multiple *bool `json:"multiple,omitempty"`
}

// TelegramPostOptions holds the Telegram options of a post: the channel or
// group the workspace connected, posted by the OmniSocials bot. Text up to
// 4,096 characters; with media, text over 1,024 characters is sent as a
// reply under the media. Up to 10 photos and videos per album (a GIF goes on
// its own), files up to 50 MB, no Stories.
type TelegramPostOptions struct {
	// Silent sends the post without a notification sound.
	Silent *bool `json:"silent,omitempty"`
	// LinkPreview false hides the link preview of a text-only post.
	LinkPreview *bool `json:"link_preview,omitempty"`
	// Pin pins the post in the chat. It needs the bot's Edit messages right
	// in a channel (Pin messages in a group); without it the post is sent
	// unpinned.
	Pin *bool `json:"pin,omitempty"`
	// ProtectContent stops forwarding and saving in Telegram apps.
	ProtectContent *bool `json:"protect_content,omitempty"`
	// Spoiler blurs the photos and videos until someone taps them.
	Spoiler *bool `json:"spoiler,omitempty"`
	// CaptionAboveMedia shows the text above the media.
	CaptionAboveMedia *bool `json:"caption_above_media,omitempty"`
	// Buttons: up to 3 link buttons. Not on an album (2+ media) or a poll.
	Buttons []TelegramButton `json:"buttons,omitempty"`
	// Poll is a native Telegram poll; see TelegramPoll.
	Poll *TelegramPoll `json:"poll,omitempty"`
	// FirstComment is a reply the bot sends under the post right after it
	// is published (max 4,096 characters).
	FirstComment string `json:"first_comment,omitempty"`
}

// TelegramPostOptionsUpdate is the update-side variant of
// TelegramPostOptions. Every set field merges into the stored options; a
// nil field is left untouched.
type TelegramPostOptionsUpdate struct {
	Silent            *bool `json:"silent,omitempty"`
	LinkPreview       *bool `json:"link_preview,omitempty"`
	Pin               *bool `json:"pin,omitempty"`
	ProtectContent    *bool `json:"protect_content,omitempty"`
	Spoiler           *bool `json:"spoiler,omitempty"`
	CaptionAboveMedia *bool `json:"caption_above_media,omitempty"`
	// Buttons: a []TelegramButton replaces them, omnisocials.Null removes them.
	Buttons any `json:"buttons,omitempty"`
	// Poll: a *TelegramPoll replaces it, omnisocials.Null removes it.
	Poll any `json:"poll,omitempty"`
	// FirstComment: a pointer to an empty string clears the first comment.
	FirstComment *string `json:"first_comment,omitempty"`
}

// DiscordButton is one link button under a Discord post (all in one row).
type DiscordButton struct {
	// Text is the label, 1 to 80 characters.
	Text string `json:"text"`
	// URL is an https:// or http:// link.
	URL string `json:"url"`
}

// DiscordPoll is a native Discord poll. The post text is the question (max
// 300 characters); a poll carries no media and no buttons.
type DiscordPoll struct {
	// Options: 2 to 10 answers of up to 55 characters, all different.
	Options []string `json:"options"`
	// DurationHours is the number of hours the poll stays open (1 to 768).
	// 0 sends none, so Discord's default of 24 hours applies.
	DurationHours int `json:"duration_hours,omitempty"`
	// Multiple allows several answers per person.
	Multiple *bool `json:"multiple,omitempty"`
}

// DiscordPostOptions holds the Discord options of a post: one Discord
// channel, posted through its incoming webhook (the message shows the
// webhook's name and picture). Text up to 2,000 characters. Up to 10
// images, GIFs and videos per message, mixed; a video or GIF over Discord's
// 20 MB attachment limit is sent as a link in the text (an image over it is
// re-encoded). No Stories; a Reel is one video message.
type DiscordPostOptions struct {
	// Silent sends the post without a push or desktop notification
	// (Discord's @silent).
	Silent *bool `json:"silent,omitempty"`
	// LinkPreview false hides the previews (embeds) of links in the text.
	LinkPreview *bool `json:"link_preview,omitempty"`
	// AllowMentions true lets @everyone, @here, role and user mentions in the
	// text ping. Off by default: mentions show as text and ping nobody.
	AllowMentions *bool `json:"allow_mentions,omitempty"`
	// Spoiler blurs every image and video until someone clicks it.
	Spoiler *bool `json:"spoiler,omitempty"`
	// ThreadName is the post title in a forum or media channel, where
	// Discord requires one (1 to 100 characters). On a text channel the post
	// goes out without it.
	ThreadName string `json:"thread_name,omitempty"`
	// Buttons: up to 5 link buttons in one row. Not with a poll.
	Buttons []DiscordButton `json:"buttons,omitempty"`
	// Poll is a native Discord poll; see DiscordPoll.
	Poll *DiscordPoll `json:"poll,omitempty"`
}

// DiscordPostOptionsUpdate is the update-side variant of
// DiscordPostOptions. Every set field merges into the stored options; a nil
// field is left untouched.
type DiscordPostOptionsUpdate struct {
	Silent        *bool `json:"silent,omitempty"`
	LinkPreview   *bool `json:"link_preview,omitempty"`
	AllowMentions *bool `json:"allow_mentions,omitempty"`
	Spoiler       *bool `json:"spoiler,omitempty"`
	// ThreadName: a string replaces it, omnisocials.Null removes it.
	ThreadName any `json:"thread_name,omitempty"`
	// Buttons: a []DiscordButton replaces them, omnisocials.Null removes them.
	Buttons any `json:"buttons,omitempty"`
	// Poll: a *DiscordPoll replaces it, omnisocials.Null removes it.
	Poll any `json:"poll,omitempty"`
}

// ThreadsLocationInput is the object form of a Threads location tag on a
// post: the id plus optional display fields to store along with it. See
// ThreadsPostOptions.Location.
type ThreadsLocationInput struct {
	// ID is a Threads location id from Locations.SearchThreads.
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Address string `json:"address,omitempty"`
	City    string `json:"city,omitempty"`
	Country string `json:"country,omitempty"`
}

// ThreadsPostOptions holds Threads (Meta) specific options for post creation.
type ThreadsPostOptions struct {
	// Poll on the post (a text-only post); see ChannelPoll.
	Poll *ChannelPoll `json:"poll,omitempty"`
	// ThreadParts: provide 2-25 parts to publish as a chained thread; parts
	// after the first publish as replies to the previous part, and the
	// Threads caption is taken from part 1. Omit for a single post.
	ThreadParts []ThreadPart `json:"thread_parts,omitempty"`
	// LocationID is a Threads location tag: a Threads location id from
	// Locations.SearchThreads (Facebook Place ids are not interchangeable).
	// On a multi-post thread the tag is applied to part 1. Threads location
	// tagging is currently rolling out; until Meta approves the permissions
	// it is disabled on production and calls return a clear error.
	LocationID string `json:"location_id,omitempty"`
	// Location is an alternative to LocationID: store display fields along
	// with the id. LocationID wins when both are set.
	Location *ThreadsLocationInput `json:"location,omitempty"`
	// TopicTag is the topic of the post on Threads (one per post), e.g.
	// "Build in public". Unlike a #tag in the text it can hold spaces. 1 to
	// 50 characters, no period and no ampersand; a leading "#" is dropped.
	// On a multi-post thread the topic goes on part 1.
	TopicTag string `json:"topic_tag,omitempty"`
}

// ThreadsPostOptionsUpdate is the update-side variant of ThreadsPostOptions.
type ThreadsPostOptionsUpdate struct {
	// Poll: leave nil to keep the existing poll untouched, set a
	// *ChannelPoll to replace it, or set omnisocials.Null to remove it.
	Poll any `json:"poll,omitempty"`
	// ThreadParts: leave nil to keep the existing thread untouched, set a
	// []ThreadPart to replace it, or set omnisocials.Null to clear thread
	// mode (revert to a single post).
	ThreadParts any `json:"thread_parts,omitempty"`
	// LocationID: leave nil to keep the existing location tag untouched, set
	// a string to (re)tag, or set omnisocials.Null to clear the tag.
	LocationID any `json:"location_id,omitempty"`
	// Location: leave nil to keep the existing tag untouched, set a
	// *ThreadsLocationInput to (re)tag with display fields, or set
	// omnisocials.Null to clear. LocationID wins when both are set.
	Location any `json:"location,omitempty"`
	// TopicTag: leave nil to keep the existing topic untouched, set a string
	// to replace it, or set omnisocials.Null to remove it.
	TopicTag any `json:"topic_tag,omitempty"`
}

// ---- LinkedIn poll -----------------------------------------------------------

// LinkedInPoll is a non-sponsored LinkedIn poll (question + 2-4 options +
// duration). Mutually exclusive with media and a link share on that
// channel's post - a poll takes priority over both at publish time.
type LinkedInPoll struct {
	// Question is the poll question (max 140 characters).
	Question string `json:"question"`
	// Options are 2-4 answer options (max 30 characters each).
	Options []string `json:"options"`
	// Duration: "ONE_DAY", "THREE_DAYS", "SEVEN_DAYS", or "FOURTEEN_DAYS".
	Duration string `json:"duration"`
}

// LinkedInPolls holds a poll per LinkedIn channel, independent of each
// other - LinkedIn (personal profile) and LinkedInPage (company page) can
// each carry their own poll, or none.
type LinkedInPolls struct {
	LinkedIn     *LinkedInPoll `json:"linkedin,omitempty"`
	LinkedInPage *LinkedInPoll `json:"linkedin_page,omitempty"`
}

// ---- Automations (comment-to-DM) ---------------------------------------------

// AutomationTrigger is the trigger block of an Automation.
type AutomationTrigger struct {
	// Kinds is one or more of "comment", "dm", "story_reply". A Facebook
	// Page has "comment" and "dm" only ("dm" = a keyword in a Messenger
	// message to the Page); it has no story replies. An X automation has
	// "dm" only (a keyword in a DM to the X account).
	Kinds []string `json:"kinds"`
	// Scope, for the comment kind: "post" (one post), "next_post" (the next
	// post the workspace publishes on the automation's channel) or "any"
	// (every post). Nil when Kinds has no "comment".
	Scope    *string  `json:"scope,omitempty"`
	Keywords []string `json:"keywords"`
	// Match is how the keywords match. "word" (default): the keyword as a
	// whole word, in the forms people write it:
	// capitals, accents and fancy letters, longer letter runs ("guideee"), one common ending (-s, and -es, -ies, -ie, -y, -ey, -je,
	// -jes, -tje, -tjes when 4 or more letters stay) and the singular of a
	// plural keyword (LINKS catches "link"; NEWS does not catch "new").
	// Never part of another word ("linkedin" does not match "link"), no
	// typos. "contains" = anywhere in the text, "any" = every message, no
	// keywords needed.
	Match string `json:"match"`
}

// AutomationTriggerInput is the trigger block for Automations.Create and
// Automations.Update.
type AutomationTriggerInput struct {
	// Kinds defaults to ["comment"]. On X pass ["dm"], the only kind there
	// ("comment" or "story_reply" on X is a 400 validation_error).
	Kinds []string `json:"kinds,omitempty"`
	// Scope defaults to "post"; "next_post" = the next post the workspace
	// publishes on the automation's channel, "any" = every post.
	Scope string `json:"scope,omitempty"`
	// Keywords: up to 20, 60 characters each. Required unless Match is "any".
	Keywords []string `json:"keywords,omitempty"`
	// Match defaults to "word". "word" (default): the keyword as a whole
	// word, in the forms people write it:
	// capitals, accents and fancy letters, longer letter runs ("guideee"), one common ending (-s, and -es, -ies, -ie, -y, -ey, -je,
	// -jes, -tje, -tjes when 4 or more letters stay) and the singular of a
	// plural keyword (LINKS catches "link"; NEWS does not catch "new").
	// Never part of another word ("linkedin" does not match "link"), no
	// typos. "contains" = anywhere in the text, "any" = every message, no
	// keywords needed.
	Match string `json:"match,omitempty"`
}

// AutomationDM is the DM an automation sends: Text (max 1000 characters,
// 640 with a Button) and the optional link Button under it.
//
// Button (Instagram and Facebook) is a link button: Title 1 to 20
// characters, URL a web address that starts with https://, max 900
// characters (an http:// address is a 400 validation_error; a response
// carries the parsed address, so a space becomes %20). Instagram shows it on every answer (the private reply to
// a comment, a DM answer, the link after Follow first or after the tap step
// of a follow-up). Facebook shows it on a DM answer in Messenger; a Facebook
// comment answer (the private reply) has no button, so the address goes on
// its own line under the text there, and that one is not counted. A tap
// opens a short link on OmniSocials that counts the tap and forwards to URL
// (Stats.Linked and Stats.Clicked, AutomationEvent.ClickedAt). The short
// link works for 60 days after the DM and while the organisation has a
// plan (then it answers 404), and a link checker or a HEAD request never
// counts. The follow-up's button is counted the same way when its URL
// starts with https://. A link written in Text itself is never rewritten or
// counted. X has no buttons in DMs: a Button on an X
// automation is a 400 dm_button_not_supported (put the link in Text);
// RemoveButton is fine there. A Text over 640 characters with a Button is a
// 400 validation_error.
//
// In a response Button is nil when there is none (always nil on X). On
// Automations.Update a nil Button keeps the stored one, a new Button
// replaces it (send Title and URL together) and RemoveButton removes it.
// Button and RemoveButton are for Automations.Create and
// Automations.Update only: CommentDMAutomationInput on a post does not take
// them (the server drops a button there).
type AutomationDM struct {
	Text   string              `json:"text"`
	Button *AutomationDMButton `json:"button,omitempty"`
	// RemoveButton sends "button": null, which removes the stored button on
	// Automations.Update (a nil Button is left out and keeps it). It is
	// ignored when Button is set and never filled from a response.
	RemoveButton bool `json:"-"`
}

// AutomationDMButton is the link button under the DM (AutomationDM.Button):
// the same shape as FollowUpButton, but its URL must start with https://
// and holds at most 900 characters.
type AutomationDMButton = FollowUpButton

// MarshalJSON sends "button": null when RemoveButton is set and Button is
// nil; otherwise the plain fields.
func (d AutomationDM) MarshalJSON() ([]byte, error) {
	type plain AutomationDM
	if !d.RemoveButton || d.Button != nil {
		return json.Marshal(plain(d))
	}
	return json.Marshal(struct {
		plain
		Button json.RawMessage `json:"button"`
	}{plain(d), Null})
}

// AutomationPublicReply is the optional public reply under the comment
// (comment kind only): one of Variations is posted (up to 10 of 300
// characters each).
type AutomationPublicReply struct {
	Enabled    *bool    `json:"enabled,omitempty"`
	Variations []string `json:"variations,omitempty"`
}

// FollowGateMessage is one message of Follow first: its Text (max 640
// characters) and the title of its one Button (max 20 characters). On input
// an empty Text or Button is the default.
type FollowGateMessage struct {
	Text   string `json:"text,omitempty"`
	Button string `json:"button,omitempty"`
}

// AutomationFollowGate is Follow first (Instagram only): the link DM
// (Actions.DM.Text) goes out only to people who follow the account. A comment
// gets FirstMessage as the private reply, with one button; a tap makes
// OmniSocials ask Instagram whether the person follows. A follower gets the
// link; anyone else gets NotFollowing with its button, and every later tap
// checks again. A DM or a story reply is checked at once. When Instagram
// gives no answer the link goes out anyway, marked not checked.
//
// In a response the texts are filled in with the defaults (FirstMessage
// "Tap the button and I'll send you the link 👇" / "Send me the link",
// NotFollowing "Almost there! Follow us first, then tap the button again." /
// "I follow now"), and Automation.Actions.FollowGate is nil on Facebook and X
// automations. On input every field is optional. Enabled
// omnisocials.Bool(true) on a Facebook or X automation is a 400
// follow_gate_instagram_only; a Text over 640 characters or a Button over 20
// is a 400 validation_error.
type AutomationFollowGate struct {
	Enabled      *bool              `json:"enabled,omitempty"`
	FirstMessage *FollowGateMessage `json:"first_message,omitempty"`
	NotFollowing *FollowGateMessage `json:"not_following,omitempty"`
}

// FollowUpButton is the optional link button under a follow-up: Title (1 to
// 20 characters) and URL (a web address that starts with https:// or
// http://, max 2000 characters). With an https:// URL a tap opens a short
// link on OmniSocials that counts the tap and forwards to URL
// (Stats.FollowUpClicks, AutomationEventFollowUp.ClickedAt); an http:// URL
// goes out as it is and is not counted. AutomationDMButton, the button
// under the DM, has the same shape but takes an https:// URL of at most 900
// characters only.
type FollowUpButton struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// FollowUpTap is the tap step of a follow-up (Instagram only): the first DM
// of a comment answer when Follow first is off, a short Text (max 640
// characters) with one Button (max 20 characters). The tap sends
// Actions.DM.Text and opens Meta's 24-hour window. In a response the
// defaults are filled in ("Tap the button and I'll send you the link 👇" /
// "Send me the link"); on input an empty Text or Button is the default.
type FollowUpTap struct {
	Text   string `json:"text,omitempty"`
	Button string `json:"button,omitempty"`
}

// AutomationFollowUp is the follow-up (Instagram and Facebook): one more
// automatic DM DelayHours (1 to 23, default 23) after the answer
// (Actions.DM.Text) went out. Meta allows an automatic message only within
// 24 hours after the person's last DM, button tap or quick reply; the
// comment and the private reply do not open that window. So on an Instagram
// comment with Follow first off the first DM becomes the tap step (Tap): the
// tap sends the link, and until then the event has Outcome "waiting" with
// FollowGate.Mode "tap"; people who never tap get no link and no follow-up.
// With Follow first on, its own tap is the tap. A DM or a story reply opened
// the window itself (no tap step). A Facebook comment answer has no button:
// only people who answer the DM in Messenger can get the follow-up. An
// automation finished by its DM limit or stop date still sends its
// follow-ups.
//
// In a response Text is "" when none was written, Button is nil without a
// button, Tap is filled in with the defaults on Instagram and nil on
// Facebook, and Automation.Actions.FollowUp is nil on X automations. On
// input every field is optional; Text (max 1000 characters, 640 with a
// Button) is required when Enabled is true, here or stored. On
// Automations.Update the follow-up merges into the stored one: fields left
// out keep their value, Tap merges field by field, Enabled
// omnisocials.Bool(false) turns it off and keeps the texts. Enabled
// omnisocials.Bool(true) on an X automation is a 400
// follow_up_not_supported; other bad input is a 400 validation_error.
type AutomationFollowUp struct {
	Enabled *bool  `json:"enabled,omitempty"`
	Text    string `json:"text,omitempty"`
	// DelayHours is the number of whole hours after the answer, 1 to 23
	// (default 23); 0 leaves it out.
	DelayHours int             `json:"delay_hours,omitempty"`
	Button     *FollowUpButton `json:"button,omitempty"`
	// Tap holds the tap step's texts (Instagram only, ignored on Facebook).
	Tap *FollowUpTap `json:"tap,omitempty"`
	// RemoveButton sends "button": null, which removes the stored button on
	// Automations.Update (a nil Button is left out and keeps it). It is
	// ignored when Button is set and never filled from a response.
	RemoveButton bool `json:"-"`
}

// MarshalJSON sends "button": null when RemoveButton is set and Button is
// nil; otherwise the plain fields.
func (f AutomationFollowUp) MarshalJSON() ([]byte, error) {
	type plain AutomationFollowUp
	if !f.RemoveButton || f.Button != nil {
		return json.Marshal(plain(f))
	}
	return json.Marshal(struct {
		plain
		Button json.RawMessage `json:"button"`
	}{plain(f), Null})
}

// AutomationActions is the actions block of an Automation, also sent on
// create / update and inside CommentDMAutomationInput.
type AutomationActions struct {
	DM          AutomationDM           `json:"dm"`
	PublicReply *AutomationPublicReply `json:"public_reply,omitempty"`
	// FollowGate is Follow first (Instagram only). In CommentDMAutomationInput
	// with Platforms ["instagram", "facebook"] it applies to the Instagram
	// automation; the Facebook one sends at once.
	FollowGate *AutomationFollowGate `json:"follow_gate,omitempty"`
	// FollowUp is the follow-up (Instagram and Facebook; nil on X). In
	// CommentDMAutomationInput with Platforms ["instagram", "facebook"] it
	// applies to both automations (Tap to the Instagram one only); on a post
	// update a nil FollowUp keeps the stored one.
	FollowUp *AutomationFollowUp `json:"follow_up,omitempty"`
}

// AutomationLimits is the limits block of an Automation, also sent on create
// / update and inside CommentDMAutomationInput. A nil field means no limit.
type AutomationLimits struct {
	// MaxSends stops the automation after this many DMs.
	MaxSends *int `json:"max_sends,omitempty"`
	// StopAt is an ISO 8601 datetime after which the automation stops.
	StopAt *string `json:"stop_at,omitempty"`
}

// AutomationStats are the counters of an Automation. Followed counts the
// people who followed after the Follow first ask, then got the link;
// FollowUpsSent the follow-ups that went out and FollowUpsSkipped the ones
// kept back (see AutomationEventFollowUp.Reason). Linked counts the answers
// sent with a counted link button (AutomationDM.Button), Clicked those
// buttons tapped (the first tap per answer), FollowUpClicks the follow-up
// link buttons tapped (the first tap per follow-up) and Answered the people
// who wrote back within 7 days of the answer.
type AutomationStats struct {
	Matched          int     `json:"matched"`
	Sent             int     `json:"sent"`
	Skipped          int     `json:"skipped"`
	Failed           int     `json:"failed"`
	Followed         int     `json:"followed"`
	FollowUpsSent    int     `json:"follow_ups_sent"`
	FollowUpsSkipped int     `json:"follow_ups_skipped"`
	Linked           int     `json:"linked"`
	Clicked          int     `json:"clicked"`
	FollowUpClicks   int     `json:"follow_up_clicks"`
	Answered         int     `json:"answered"`
	LastEventAt      *string `json:"last_event_at,omitempty"`
}

// AutomationPost is the post an automation listens on, as a snapshot.
type AutomationPost struct {
	// Source is "omnisocials" (a post made here), "instagram" or "facebook"
	// (a post published outside OmniSocials, read from that platform).
	Source       string  `json:"source"`
	ID           string  `json:"id"`
	Caption      *string `json:"caption,omitempty"`
	ThumbnailURL *string `json:"thumbnail_url,omitempty"`
	Permalink    *string `json:"permalink,omitempty"`
	// MediaType is "POST", "REEL", "IMAGE", "VIDEO" or "CAROUSEL_ALBUM".
	MediaType *string `json:"media_type,omitempty"`
	// Status, PostDateTime and Live are set for the "omnisocials" source
	// only; Live is true once the post is live on the automation's channel.
	Status       string  `json:"status,omitempty"`
	PostDateTime *string `json:"post_date_time,omitempty"`
	Live         *bool   `json:"live,omitempty"`
}

// Automation is a comment-to-DM automation: a keyword in an Instagram
// comment (or a DM, or a story reply) is answered with a DM, once per
// person, with an optional public reply under the comment. On a Facebook
// Page a keyword in a comment (or a Messenger message to the Page) is
// answered with a DM in Messenger; a Page has no story replies. Meta rules,
// the same on both: one private reply per comment, within 7 days;
// OmniSocials caps sends at 700 DMs an hour per account and platform. On X
// a keyword in a DM to the X account is answered with a DM (no post, no
// public reply); every X answer ends with "Reply STOP to stop automatic
// messages." and a person who replies STOP gets no automatic DM from the
// account again; X caps sends at 15 per 15 minutes and 450 a day. An answer
// over a cap waits in a queue (outcome "queued") for up to about a day on
// Instagram and Facebook (an hour on X).
type Automation struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	// Platform is "instagram", "facebook" (a Facebook Page) or "x" (the X
	// account). Set at create; it never changes.
	Platform string `json:"platform"`
	// Status is "active", "paused" or "completed".
	Status string  `json:"status"`
	Name   *string `json:"name,omitempty"`
	// PostID is the OmniSocials post it listens on; nil when none.
	PostID *string `json:"post_id,omitempty"`
	// InstagramMediaID is the Instagram media id it listens on; set once the
	// post is live. Nil for a Facebook automation.
	InstagramMediaID *string `json:"instagram_media_id,omitempty"`
	// FacebookPostID is the Facebook Page post id it listens on
	// ("{page-id}_{post-id}"); set once the post is live. Nil for an
	// Instagram automation.
	FacebookPostID *string `json:"facebook_post_id,omitempty"`
	// Post is a snapshot of that post; nil for scope "next_post" or "any".
	Post      *AutomationPost   `json:"post,omitempty"`
	Trigger   AutomationTrigger `json:"trigger"`
	Actions   AutomationActions `json:"actions"`
	Limits    AutomationLimits  `json:"limits"`
	Stats     AutomationStats   `json:"stats"`
	CreatedAt string            `json:"created_at,omitempty"`
	UpdatedAt string            `json:"updated_at,omitempty"`
	// Platforms is set on Post.CommentDMAutomation only: the channels with an
	// automation on that post, e.g. ["instagram", "facebook"]. The other
	// fields are those of the first one (Instagram first).
	Platforms []string `json:"platforms,omitempty"`
	// Automations is set on Post.CommentDMAutomation only: one entry per
	// channel.
	Automations []AutomationSummary `json:"automations,omitempty"`
}

// AutomationSummary is one entry of Automation.Automations: the automation
// of one channel on a post.
type AutomationSummary struct {
	ID string `json:"id"`
	// Platform is "instagram" or "facebook".
	Platform string `json:"platform"`
	// Status is "active", "paused" or "completed".
	Status string `json:"status"`
}

// AutomationEventPerson is the person an AutomationEvent is about. On
// Facebook ID is the person's id as the Page sees it and Username is their
// name (Facebook has no @handle); on Instagram and X Username is the handle.
type AutomationEventPerson struct {
	ID       string  `json:"id"`
	Username *string `json:"username,omitempty"`
}

// AutomationEvent is one entry of Automations.ListEvents: what happened for
// one person.
type AutomationEvent struct {
	ID           string `json:"id"`
	AutomationID string `json:"automation_id"`
	// Kind is what the person did: "comment", "dm" or "story_reply".
	Kind string `json:"kind"`
	// Outcome is "sent", "skipped", "failed", "pending", "queued" (the
	// answer waits for a free slot under the send cap and goes out as soon
	// as there is room), "opted_out" (the person replied STOP on X) or "waiting"
	// (Follow first: asked to follow, the link goes out after the follow; or
	// the tap step of a follow-up, FollowGate.Mode "tap": the link goes out
	// after the tap). A "waiting" event counts against the DM limit.
	Outcome string `json:"outcome"`
	// Reason: for "skipped" one of "already_sent", "limit_reached",
	// "stopped", "window_passed", "rate_limited" (the send cap stayed full:
	// for a day on Instagram and Facebook, for an hour on X),
	// "cannot_message" (a Page made the comment, or the
	// person's settings block messages), "already_replied",
	// "dm_window_passed", "dms_closed" (X: the person does not accept DMs
	// from the account), "no_credits" (X DMs had no credits for the
	// answer), "opted_out" (the person replied STOP before),
	// "automation_off" (paused or finished while the answer waited),
	// "plan_inactive" (the organisation had no active plan or trial, so
	// nothing was sent),
	// "already_waiting" (Follow first: a second comment from a person who
	// was already asked to follow); for "failed" the platform's error text.
	Reason *string `json:"reason,omitempty"`
	// ReasonLabel is Reason in plain words.
	ReasonLabel *string                `json:"reason_label,omitempty"`
	Person      *AutomationEventPerson `json:"person,omitempty"`
	// TriggerID is the comment id or message id that triggered the event.
	TriggerID *string `json:"trigger_id,omitempty"`
	// TriggerText is the comment text; for "dm" and "story_reply" only with
	// the inbox:read scope, else nil.
	TriggerText *string `json:"trigger_text,omitempty"`
	// Message is the DM that was sent.
	Message           *string `json:"message,omitempty"`
	PublicReply       *string `json:"public_reply,omitempty"`
	PlatformMessageID *string `json:"platform_message_id,omitempty"`
	// FollowGate is where this person is in Follow first, or in the tap step
	// of a follow-up (Mode "tap"); nil when the automation had no follow ask
	// or tap step for them.
	FollowGate *AutomationEventFollowGate `json:"follow_gate,omitempty"`
	// FollowUp is where the follow-up of this answer is; nil when it has
	// none.
	FollowUp *AutomationEventFollowUp `json:"follow_up,omitempty"`
	// Linked is true when the answer carried a link button that counts
	// taps (AutomationDM.Button).
	Linked bool `json:"linked"`
	// ClickedAt is the first tap on the DM's link button (ISO 8601); nil
	// when not tapped.
	ClickedAt *string `json:"clicked_at,omitempty"`
	// RepliedAt is when the person wrote back, within 7 days of the answer
	// (the first time only); nil when they did not.
	RepliedAt *string `json:"replied_at,omitempty"`
	// Match is set when the comment or message matched a keyword in another
	// form (keyword "link" written as "LINKS"); nil when it matched as
	// written.
	Match     *AutomationEventMatch `json:"match,omitempty"`
	CreatedAt string                `json:"created_at,omitempty"`
	SentAt    *string               `json:"sent_at,omitempty"`
}

// AutomationEventMatch is AutomationEvent.Match: the Keyword that matched
// and the Word as the person wrote it. Word is nil on a "dm" or
// "story_reply" event when the key lacks the inbox:read scope (the same
// rule as TriggerText).
type AutomationEventMatch struct {
	Keyword string  `json:"keyword"`
	Word    *string `json:"word,omitempty"`
}

// AutomationEventFollowUp is AutomationEvent.FollowUp.
type AutomationEventFollowUp struct {
	// State is "scheduled" (waits for DueAt), "sending", "sent", "skipped"
	// (kept back, see Reason) or "failed".
	State string `json:"state"`
	// DueAt is when the follow-up is due (ISO 8601).
	DueAt *string `json:"due_at,omitempty"`
	// SentAt is when it went out (ISO 8601).
	SentAt *string `json:"sent_at,omitempty"`
	// Reason is set on "skipped" and "failed" only. For "skipped" one of
	// "automation_off" (paused or deleted), "follow_up_off" (switched off
	// since), "plan_inactive", "opted_out" (the person's latest message is
	// "stop"), "team_answered" (a team member wrote to the person by hand
	// after the answer), "window_closed" (the person's last tap or message
	// is older than 24 hours minus 15 minutes) or "cannot_message" (Meta
	// refused on the person's side); for "failed" the platform's error
	// text, or "interrupted" (a send that died midway; it is never sent
	// again).
	Reason *string `json:"reason,omitempty"`
	// ReasonLabel is Reason in plain words for "skipped", the error text for
	// "failed".
	ReasonLabel       *string `json:"reason_label,omitempty"`
	PlatformMessageID *string `json:"platform_message_id,omitempty"`
	// ClickedAt is the first tap on the follow-up's link button (ISO 8601);
	// nil when not tapped.
	ClickedAt *string `json:"clicked_at,omitempty"`
}

// AutomationEventFollowGate is AutomationEvent.FollowGate.
type AutomationEventFollowGate struct {
	// Mode is "follow" (Follow first) or "tap" (the tap step of a follow-up:
	// no follow check, so Checked is false and Followed nil after the tap).
	Mode string `json:"mode,omitempty"`
	// State is "waiting" (asked to follow or to tap, no link yet) or "done"
	// (the link went out).
	State *string `json:"state,omitempty"`
	// AskedAt is when the follow ask went out (ISO 8601).
	AskedAt *string `json:"asked_at,omitempty"`
	// Taps counts the button taps. After 10 "not yet" answers the person's
	// taps get no answer.
	Taps int `json:"taps"`
	// Followed is true when a confirmed follower got the link, nil when the
	// link went out unchecked (Instagram gave no answer).
	Followed *bool `json:"followed,omitempty"`
	// Checked is true when Instagram answered the follow check.
	Checked bool `json:"checked"`
	// AfterAsk is true when the person followed after the ask; false with
	// Followed true means they already followed.
	AfterAsk bool `json:"after_ask"`
}

// AutomationEventsResponse is the Automations.ListEvents response. Note the
// shape is not the plain list envelope: next to Data it carries Counts, the
// number of events per outcome (e.g. {"sent": 12, "skipped": 3}; an outcome
// with no events is left out), and Pagination. Counts also carries
// "clicked" (people who tapped the DM's link button) and "answered" (people
// who wrote back within 7 days), counted over all events of the automation;
// they overlap the outcome counts, so do not add them up.
type AutomationEventsResponse struct {
	Data       []AutomationEvent `json:"data"`
	Counts     map[string]int    `json:"counts"`
	Pagination *Pagination       `json:"pagination,omitempty"`
}

// AutomationCreateParams is the request body for Automations.Create.
type AutomationCreateParams struct {
	// Platform is "instagram" (default), "facebook" (a Facebook Page; the
	// DM lands in Messenger) or "x" (the X account: Trigger.Kinds ["dm"]
	// only, no post fields). FacebookPostID implies "facebook". Facebook
	// has no story replies: "story_reply" in Trigger.Kinds is a 400
	// validation_error. An active X automation needs X DMs on for the
	// workspace (409 x_dms_off; Status "paused" always saves).
	Platform string `json:"platform,omitempty"`
	// Name, max 120 characters.
	Name string `json:"name,omitempty"`
	// PostID, for scope "post": an OmniSocials post that goes to the
	// automation's channel (scheduled or live). One automation per post and
	// platform: a post that goes to Instagram and Facebook can have one of
	// each. Pass at most one of PostID, InstagramMediaID and FacebookPostID.
	PostID string `json:"post_id,omitempty"`
	// InstagramMediaID, for scope "post": an Instagram post published
	// outside OmniSocials (numeric Instagram media id).
	InstagramMediaID string `json:"instagram_media_id,omitempty"`
	// FacebookPostID, for scope "post": a post published on the Facebook
	// Page outside OmniSocials, as "{page-id}_{post-id}" or the post id
	// alone (the Page id is put in front). Implies Platform "facebook". A
	// post of another Page is a 404 facebook_post_not_found.
	FacebookPostID string                  `json:"facebook_post_id,omitempty"`
	Trigger        *AutomationTriggerInput `json:"trigger,omitempty"`
	// Actions is required; Actions.DM.Text is the DM to send.
	Actions AutomationActions `json:"actions"`
	Limits  *AutomationLimits `json:"limits,omitempty"`
	// Status is "active" (default) or "paused" (create as paused).
	Status string `json:"status,omitempty"`
}

// AutomationUpdateParams is the request body for Automations.Update. Only
// set fields are sent; a body with nothing is a 400 no_fields.
type AutomationUpdateParams struct {
	// Platform cannot change: another platform (or InstagramMediaID on a
	// Facebook automation, FacebookPostID on an Instagram one) is a 400
	// platform_immutable.
	Platform string `json:"platform,omitempty"`
	Name     string `json:"name,omitempty"`
	// PostID / InstagramMediaID / FacebookPostID move the automation to
	// that post.
	PostID           string `json:"post_id,omitempty"`
	InstagramMediaID string `json:"instagram_media_id,omitempty"`
	FacebookPostID   string `json:"facebook_post_id,omitempty"`
	// Trigger is merged into the stored trigger: fields you leave out keep
	// their value, so new Keywords keep the kinds, the scope and the match.
	Trigger *AutomationTriggerInput `json:"trigger,omitempty"`
	// Actions is merged into the stored actions: a new DM.Text keeps the
	// public reply. PublicReply with Enabled omnisocials.Bool(false) turns
	// the public reply off. FollowGate merges too: Enabled
	// omnisocials.Bool(false) turns Follow first off and keeps its texts,
	// new texts keep the switch, and a nil FollowGate keeps the stored one.
	// FollowUp merges the same way: fields left out keep their value, Tap
	// merges field by field, RemoveButton removes the button, Enabled
	// omnisocials.Bool(false) turns it off and keeps the texts, and a nil
	// FollowUp keeps the stored one.
	Actions *AutomationActions `json:"actions,omitempty"`
	// Limits is merged into the stored limits: a *AutomationLimits with only
	// StopAt keeps MaxSends. To remove a limit send a map[string]any with
	// omnisocials.Null, e.g. map[string]any{"max_sends": omnisocials.Null}
	// (a nil pointer field is omitted, so it cannot express the null).
	Limits any `json:"limits,omitempty"`
	// Status "paused" pauses, "active" resumes (an X automation only while
	// X DMs are on for the workspace, else 409 x_dms_off).
	Status string `json:"status,omitempty"`
}

// AutomationListParams filters Automations.List.
type AutomationListParams struct {
	// Status is "active", "paused" or "completed".
	Status string
	// Platform is "instagram", "facebook" or "x": only that channel's
	// automations.
	Platform string
	// PostID returns only the automation bound to this OmniSocials post.
	PostID string
}

// AutomationEventListParams filters Automations.ListEvents.
type AutomationEventListParams struct {
	// Outcome is "sent", "skipped", "failed", "pending", "queued",
	// "opted_out", "waiting" or "not_sent" ("skipped" and "failed"
	// together: the people who got no DM).
	Outcome string
	// Filter is "clicked" (people who tapped the DM's link button) or
	// "answered" (people who wrote back within 7 days of the answer). It
	// combines with Outcome, Limit and Offset; another value is ignored.
	Filter string
	// Limit is 1 to 100 (default 25).
	Limit int
	// Offset is the number of events to skip.
	Offset int
}

// AutomationResultsParams sets the window of Automations.Results.
type AutomationResultsParams struct {
	// Period is "7d", "30d" (default) or "all" (since the automation was
	// made). Another value is a 400 validation_error.
	Period string
	// TimeZone is an IANA name such as "Europe/Amsterdam" (default UTC):
	// the days of Series are counted in it. An unknown zone falls back to
	// UTC; AutomationResults.TimeZone says which one was used.
	TimeZone string
}

// AutomationResults is the Automations.Results answer: what an automation
// did in a period.
type AutomationResults struct {
	// Period is "7d", "30d" or "all".
	Period string `json:"period"`
	// From is the start (ISO 8601): now minus 7 or 30 days, or the
	// automation's creation for "all".
	From string `json:"from"`
	// To is now (ISO 8601).
	To string `json:"to"`
	// Unit is "day", or "week" for "all" (each bucket starts on a Monday).
	Unit string `json:"unit"`
	// TimeZone is the zone the days were counted in.
	TimeZone string `json:"time_zone"`
	// Steps counts the events created in the period, step by step.
	Steps AutomationResultSteps `json:"steps"`
	// Comments is the number of comments on the automation's posts in the
	// period (from the inbox; for scope "any" every comment on the
	// account); nil without a comment trigger.
	Comments *int `json:"comments"`
	// NotSent says why people got no DM, most first.
	NotSent []AutomationNotSent `json:"not_sent"`
	// Series has one count per step per day (per week from Monday for
	// "all"); every day of the period is present.
	Series []AutomationSeriesPoint `json:"series"`
	// Posts are the posts that went live through OmniSocials on the
	// automation's channel in the period, oldest first, at most 9 (an
	// automation on one post lists that post only). Empty on X and for an
	// automation without a comment trigger. Compare a post's Day with
	// Series to see which post brought the comments.
	Posts []AutomationResultPost `json:"posts"`
}

// AutomationResultPost is one entry of AutomationResults.Posts.
type AutomationResultPost struct {
	// PostID is the OmniSocials post id.
	PostID string `json:"post_id"`
	// Day is the day it went live ("YYYY-MM-DD"), in
	// AutomationResults.TimeZone.
	Day string `json:"day"`
	// Platform is "instagram" or "facebook".
	Platform string `json:"platform"`
	// Kind is the post type ("post", "reel", "story", "carousel" and so on).
	Kind string `json:"kind"`
	// Title is the first line of the caption (80 characters); empty when
	// there is none.
	Title string `json:"title"`
	// Thumbnail is the first picture of the post, or the still of its first
	// video; nil when there is none.
	Thumbnail *string `json:"thumbnail"`
}

// AutomationResultSteps is AutomationResults.Steps.
type AutomationResultSteps struct {
	// Commented is every matched comment or message (not a STOP message).
	Commented int `json:"commented"`
	// GotDM is the first answer that went out (sent, or waiting for a tap).
	GotDM int `json:"got_dm"`
	// Tapped is the people who tapped the Follow first or tap step button.
	Tapped int `json:"tapped"`
	// GotLink is the link that went out after that tap.
	GotLink int `json:"got_link"`
	// Followed is the people who followed after the follow ask (Follow
	// first).
	Followed int `json:"followed"`
	// Linked is the answers with a link button that counts taps.
	Linked int `json:"linked"`
	// Clicked is those link buttons tapped (the first tap per answer).
	Clicked int `json:"clicked"`
	// FollowUps is the follow-ups that went out.
	FollowUps int `json:"follow_ups"`
	// FollowUpClicked is the follow-up link buttons tapped.
	FollowUpClicked int `json:"follow_up_clicked"`
	// Answered is the people who wrote back within 7 days of the answer.
	Answered int `json:"answered"`
	// Variants is the matches on another form of a keyword (see
	// AutomationEvent.Match).
	Variants int `json:"variants"`
	// PublicReplies is the public replies posted under comments.
	PublicReplies int `json:"public_replies"`
}

// AutomationNotSent is one entry of AutomationResults.NotSent: a reason in
// plain words (Label), its Outcome ("skipped" or "failed") and Count.
type AutomationNotSent struct {
	Label   string `json:"label"`
	Outcome string `json:"outcome"`
	Count   int    `json:"count"`
}

// AutomationSeriesPoint is one day (or week) of AutomationResults.Series:
// Day ("YYYY-MM-DD") and one count per step.
type AutomationSeriesPoint struct {
	Day string `json:"day"`
	// Sent is the answers that went out, by their send time.
	Sent int `json:"sent"`
	// Clicked is the first link taps, by the tap's time.
	Clicked int `json:"clicked"`
	// Answered is the people who wrote back, by the time of their first
	// message back.
	Answered int `json:"answered"`
	// Commented is the matched comments and messages, by their time (as
	// are NotSent, Tapped, GotLink and FollowUps).
	Commented int `json:"commented"`
	// NotSent is the people who got no DM.
	NotSent int `json:"not_sent"`
	// Tapped is the taps of the Follow first or tap step button.
	Tapped int `json:"tapped"`
	// GotLink is the links sent after that tap.
	GotLink int `json:"got_link"`
	// FollowUps is the follow-ups sent.
	FollowUps int `json:"follow_ups"`
}

// AutomationStory is the Automations.EventStory answer: one person's story
// with an automation.
type AutomationStory struct {
	// EventID is the event's id.
	EventID string `json:"event_id"`
	// Event is the event itself, the same object as one entry of
	// Automations.ListEvents (its outcome and the times of the tap, the
	// link, the follow-up and the answer).
	Event AutomationEvent `json:"event"`
	// Kind is "comment", "dm" or "story_reply".
	Kind string `json:"kind"`
	// Said is the comment or message (1000 characters). For "dm" and
	// "story_reply" only with the inbox:read scope; otherwise nil.
	Said *string `json:"said"`
	// Post is the post the comment is on, as the inbox stored it; nil for a
	// DM or story reply, or when the inbox has no copy.
	Post *AutomationStoryPost `json:"post"`
	// DM is what the automation sends now (its current DM text and button
	// label). What was really sent is in Messages.
	DM AutomationStoryDM `json:"dm"`
	// Messages is the DM conversation with the person from 5 minutes before
	// the comment to 8 days after it, oldest first, at most 60 messages, as
	// the social inbox stored it. nil (null) without the inbox:read scope:
	// DMs are private.
	Messages []AutomationStoryMessage `json:"messages"`
}

// AutomationStoryPost is AutomationStory.Post.
type AutomationStoryPost struct {
	// Caption is the first line of the caption (120 characters).
	Caption   *string `json:"caption"`
	Thumbnail *string `json:"thumbnail"`
}

// AutomationStoryDM is AutomationStory.DM: the automation's current DM.
type AutomationStoryDM struct {
	Text *string `json:"text"`
	// Button is the label of the link button, or nil.
	Button *string `json:"button"`
}

// AutomationStoryMessage is one message of AutomationStory.Messages.
type AutomationStoryMessage struct {
	// ID is the inbox message id.
	ID string `json:"id"`
	// Direction is "incoming" (the person wrote it) or "outgoing" (the
	// account sent it).
	Direction string `json:"direction"`
	// Text is the message (1000 characters).
	Text *string `json:"text"`
	// At is when it was sent (ISO 8601).
	At string `json:"at"`
	// Automation is true when an automation sent it (the answer, the link
	// or the follow-up), false for a reply a person typed.
	Automation bool `json:"automation"`
}

// CommentDMAutomationTrigger is the trigger of a CommentDMAutomationInput:
// the keywords and how they match (the post itself is the scope).
type CommentDMAutomationTrigger struct {
	// Keywords: up to 20, 60 characters each. Required unless Match is "any".
	Keywords []string `json:"keywords,omitempty"`
	// Match is "word" (default), "contains" or "any". "word": the keyword
	// as a whole word, in the forms people write it:
	// capitals, accents and fancy letters, longer letter runs ("guideee"), one common ending (-s, and -es, -ies, -ie, -y, -ey, -je,
	// -jes, -tje, -tjes when 4 or more letters stay) and the singular of a
	// plural keyword (LINKS catches "link"; NEWS does not catch "new").
	// Never part of another word ("linkedin" does not match "link"), no
	// typos. "contains" = anywhere in the text, "any" = every message, no
	// keywords needed.
	Match string `json:"match,omitempty"`
}

// CommentDMAutomationInput is PostCreateParams.CommentDMAutomation and
// PostUpdateParams.CommentDMAutomation: the comment-to-DM automation bound to
// that post (the Automations.Create body without post_id,
// instagram_media_id, facebook_post_id, platform, scope, kinds, name and
// status, plus Platforms; Instagram or Facebook must be one of the post's
// channels). Needs the automations:write scope on the key.
type CommentDMAutomationInput struct {
	Trigger *CommentDMAutomationTrigger `json:"trigger,omitempty"`
	Actions AutomationActions           `json:"actions"`
	Limits  *AutomationLimits           `json:"limits,omitempty"`
	// Platforms are the channels that get the automation ("instagram",
	// "facebook"): one automation per listed channel, each with the same
	// keywords, DM, public reply and limits. Each one must be a channel of
	// the post (else 400 validation_error). Leave it nil for Instagram when
	// the post goes there, else Facebook. On update a channel left out loses
	// its automation.
	Platforms []string `json:"platforms,omitempty"`
}

// ---- Misc shared types --------------------------------------------------------

// UserTag is an Instagram user tag. On a photo it sits at relative
// coordinates (0-1). A Reel, a single video or a carousel video slide takes
// the username only: X and Y are ignored there (send 0.5, 0.5).
type UserTag struct {
	Username string  `json:"username"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	// ImageIndex targets one image of a carousel (0-based).
	ImageIndex *int `json:"image_index,omitempty"`
}

// HealthResponse is the `GET /health` response.
type HealthResponse struct {
	Status    string `json:"status"`
	Version   string `json:"version"`
	Timestamp string `json:"timestamp"`
}
