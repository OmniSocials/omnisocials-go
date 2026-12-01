package omnisocials

import (
	"context"
	"net/url"
	"strconv"
)

// AutomationsService covers the /automations endpoints: comment-to-DM
// automations. An automation answers a keyword in an Instagram comment (or a
// DM, or a story reply) with a DM, once per person, with an optional public
// reply under the comment. On a Facebook Page it answers a keyword in a
// comment (or a Messenger message to the Page) in Messenger; a Page has no
// story replies. On X it answers a keyword in a DM to the X account only (no
// post, no public reply), while X DMs are on for the workspace; every X
// answer ends with "Reply STOP to stop automatic messages." and a person who
// replies STOP gets no automatic DM from the account again. Meta rules: one
// private reply per comment, within 7 days. OmniSocials caps sends at 700
// DMs an hour per account on Instagram and Facebook, and at 15 per 15
// minutes and 450 a day on X; an answer over a cap waits in a queue
// ("queued") for up to about a day on Instagram and Facebook (an hour on
// X). The scopes are opt-in on the API key: automations:read for List, Get,
// ListEvents, Results and EventStory, automations:write for Create, Update and Delete (and for
// PostCreateParams.CommentDMAutomation).
type AutomationsService struct {
	client *Client
}

// List calls `GET /automations`: the workspace's comment-to-DM automations,
// optionally filtered by Status ("active", "paused", "completed"), by
// Platform ("instagram", "facebook", "x") or by the OmniSocials PostID they are
// bound to. A nil params value lists them all. Requires the
// automations:read scope.
func (s *AutomationsService) List(ctx context.Context, params *AutomationListParams) (*ListResponse[Automation], error) {
	query := url.Values{}
	if params != nil {
		if params.Status != "" {
			query.Set("status", params.Status)
		}
		if params.Platform != "" {
			query.Set("platform", params.Platform)
		}
		if params.PostID != "" {
			query.Set("post_id", params.PostID)
		}
	}
	var out ListResponse[Automation]
	if err := s.client.get(ctx, "/automations", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get calls `GET /automations/:id`: fetch a single automation. Requires the
// automations:read scope.
func (s *AutomationsService) Get(ctx context.Context, id string) (*ItemResponse[Automation], error) {
	var out ItemResponse[Automation]
	if err := s.client.get(ctx, "/automations/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Create calls `POST /automations`: create a comment-to-DM automation.
// Platform "facebook" runs it on a Facebook Page (the DM lands in
// Messenger); Platform "x" answers DMs to the X account (Trigger.Kinds
// ["dm"], no post; an active one needs X DMs on, else 409 x_dms_off, while
// Status "paused" always saves). Bind it to one post with PostID (an OmniSocials post that goes
// to the channel, scheduled or live; one automation per post and platform),
// InstagramMediaID (an Instagram post published outside OmniSocials) or
// FacebookPostID (a Page post published outside OmniSocials; implies
// "facebook"), at most one; a Trigger with Scope "next_post" or "any" needs
// none. Actions.DM.Text is required. Actions.FollowGate (Instagram only)
// sends the link only to people who follow the account; a person who has
// not followed yet is an event with Outcome "waiting". Actions.FollowUp
// (Instagram and Facebook) sends one more DM DelayHours (1 to 23, default
// 23) after the answer; on an Instagram comment with Follow first off the
// first DM becomes a tap step and the event is "waiting" until the tap (see
// AutomationFollowUp). Actions.DM.Button (Instagram and Facebook) puts a
// link button under the DM (an https:// URL of at most 900 characters);
// with a button the DM text holds 640 characters (else 1000), and taps are
// counted through a short link on OmniSocials that forwards to the address
// (see AutomationDM). Requires the
// automations:write scope.
// Errors: 400 validation_error, 400 follow_gate_instagram_only, 400
// follow_up_not_supported (FollowUp.Enabled true on X), 400
// dm_button_not_supported (a DM.Button on X: X has no buttons in DMs, put
// the link in the DM text), 400 post_not_instagram, 400
// post_not_facebook, 400 post_required, 404 post_not_found, 404
// instagram_media_not_found, 404 facebook_post_not_found, 409
// instagram_not_connected, 409 instagram_needs_reauth, 409
// facebook_not_connected, 409 facebook_needs_reauth, 409 x_not_connected,
// 409 x_dms_off, 409 automation_exists (the error body also carries
// automation_id).
func (s *AutomationsService) Create(ctx context.Context, params *AutomationCreateParams) (*ItemResponse[Automation], error) {
	var out ItemResponse[Automation]
	if err := s.client.post(ctx, "/automations", jsonBody(params), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update calls `PATCH /automations/:id`: partial update. Each section
// (Trigger, Actions, Limits) is merged into the stored one, fields you leave
// out keep their value: new Trigger.Keywords keep the kinds, the scope and
// the match; a new Actions.DM.Text keeps the public reply; Limits with only
// StopAt keeps MaxSends. PublicReply.Enabled omnisocials.Bool(false) turns
// the public reply off; FollowGate.Enabled omnisocials.Bool(false) turns
// Follow first off and keeps its texts; a nil DM.Button keeps the stored
// link button, a new one replaces it (send Title and URL together) and
// DM.RemoveButton removes it; FollowUp merges the same way
// (FollowUp.RemoveButton removes the button, FollowUp.Enabled
// omnisocials.Bool(false) turns it off and keeps its texts); a Limits map
// with "max_sends": omnisocials.Null
// removes that limit (see AutomationUpdateParams.Limits). Status "paused"
// pauses and "active" resumes; another PostID / InstagramMediaID /
// FacebookPostID moves the automation to that post. The platform cannot
// change (400 platform_immutable). Status "active" on an X automation needs
// X DMs on for the workspace (409 x_dms_off). A "completed" automation
// starts again when its limits or trigger change. Requires the
// automations:write scope.
// 400 no_fields when the body is empty; 400 follow_up_not_supported for
// FollowUp.Enabled true on an X automation; 400 dm_button_not_supported for
// a DM.Button on an X automation.
func (s *AutomationsService) Update(ctx context.Context, id string, params *AutomationUpdateParams) (*ItemResponse[Automation], error) {
	var out ItemResponse[Automation]
	if err := s.client.patch(ctx, "/automations/"+url.PathEscape(id), jsonBody(params), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete calls `DELETE /automations/:id`: delete an automation (204 on
// success). Requires the automations:write scope.
func (s *AutomationsService) Delete(ctx context.Context, id string) error {
	return s.client.del(ctx, "/automations/"+url.PathEscape(id))
}

// ListEvents calls `GET /automations/:id/events`: the automation's activity,
// one event per person it answered, skipped or failed on. Filter by Outcome
// ("sent", "skipped", "failed", "pending", "queued", "opted_out",
// "waiting", or "not_sent" for "skipped" and "failed" together) and by Filter ("clicked": people who tapped the DM's link
// button; "answered": people who wrote back within 7 days of the answer);
// Limit is 1 to 100 (default 25), Offset skips. A nil params value uses the
// defaults. Requires the automations:read scope.
//
// Note the response shape (see AutomationEventsResponse): not the plain list
// envelope but Data, Counts (the number of events per outcome, plus
// "clicked" and "answered") and Pagination. Each event carries FollowUp
// (where the follow-up of that answer is, see AutomationEventFollowUp),
// FollowGate.Mode ("follow", or "tap" for the tap step of a follow-up),
// Linked, ClickedAt, RepliedAt and Match (the keyword matched in another
// form).
func (s *AutomationsService) ListEvents(ctx context.Context, id string, params *AutomationEventListParams) (*AutomationEventsResponse, error) {
	query := url.Values{}
	if params != nil {
		if params.Outcome != "" {
			query.Set("outcome", params.Outcome)
		}
		if params.Filter != "" {
			query.Set("filter", params.Filter)
		}
		if params.Limit > 0 {
			query.Set("limit", strconv.Itoa(params.Limit))
		}
		if params.Offset > 0 {
			query.Set("offset", strconv.Itoa(params.Offset))
		}
	}
	var out AutomationEventsResponse
	if err := s.client.get(ctx, "/automations/"+url.PathEscape(id)+"/events", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Results calls `GET /automations/:id/results`: what the automation did in
// a period, step by step (matched, got the DM, tapped, got the link,
// followed, link taps, follow-ups, people who wrote back, keyword forms,
// public replies), the comments on its posts, why people got no DM, a
// series per day with one count per step (per week from Monday for Period
// "all") and the posts that went live in the period (Posts, at most 9,
// oldest first). Period is "7d",
// "30d" (default) or "all"; TimeZone is an IANA name (default UTC) the days
// are counted in. A nil params value uses the defaults. Requires the
// automations:read scope; 404 not_found when the automation is not in the
// key's workspace, 400 validation_error for another Period.
func (s *AutomationsService) Results(ctx context.Context, id string, params *AutomationResultsParams) (*ItemResponse[AutomationResults], error) {
	query := url.Values{}
	if params != nil {
		if params.Period != "" {
			query.Set("period", params.Period)
		}
		if params.TimeZone != "" {
			query.Set("time_zone", params.TimeZone)
		}
	}
	var out ItemResponse[AutomationResults]
	if err := s.client.get(ctx, "/automations/"+url.PathEscape(id)+"/results", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// EventStory calls `GET /automations/:id/events/:event_id/story`: one
// person's whole story with the automation, the dashboard's person panel:
// the event (as in ListEvents), what they commented or wrote (Said), the
// post the comment is on, the DM the automation sends and the DM
// conversation with them after it (the answer, the link, the follow-up,
// their replies and the team's). Take eventID from ListEvents (Filter
// "clicked" or "answered" lists the people who tapped or wrote back).
// Requires the automations:read scope; Messages, and Said for a "dm" or
// "story_reply", are nil without the inbox:read scope. 400
// validation_error when eventID is not a number, 404 not_found when the
// automation is not in the key's workspace or the event is not one of its
// events.
func (s *AutomationsService) EventStory(ctx context.Context, id, eventID string) (*ItemResponse[AutomationStory], error) {
	var out ItemResponse[AutomationStory]
	path := "/automations/" + url.PathEscape(id) + "/events/" + url.PathEscape(eventID) + "/story"
	if err := s.client.get(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
