package omnisocials

import (
	"context"
	"net/http"
	"net/url"
)

// CalendarNotesService covers the /calendar/notes endpoints: notes on a
// calendar day, and manual posts. A manual post (Kind "manual_post") is a
// placeholder for a post the team makes by hand in a network's own app, for
// a format or a network OmniSocials does not publish (a Story with a poll, a
// WhatsApp status). OmniSocials never publishes it: with a time the maker
// gets a notice in the app's bell, and someone marks it as posted with
// Update and Posted. Reads need the posts:read scope, writes posts:write.
type CalendarNotesService struct {
	client *Client
}

// CalendarNotePerson is the person who made a note or marked a manual post
// as posted.
type CalendarNotePerson struct {
	ID   string  `json:"id"`
	Name *string `json:"name"`
}

// CalendarNote is a note on a calendar day, or a manual post.
type CalendarNote struct {
	ID string `json:"id"`
	// Kind is "note" or "manual_post".
	Kind string `json:"kind"`
	// Title is the note's title, or what to post (at most 100 characters).
	Title string `json:"title"`
	// Description holds the details (at most 500 characters), or nil.
	Description *string `json:"description"`
	// Date is the calendar day (YYYY-MM-DD).
	Date string `json:"date"`
	// Time (manual posts) is HH:MM in the answer's Timezone, or nil for the
	// day only.
	Time *string `json:"time"`
	// DueAt (manual posts) is the same time as one instant (UTC, ISO 8601).
	DueAt *string `json:"due_at"`
	// Channels (manual posts) are 1 to 6 networks, also networks
	// OmniSocials does not publish to (whatsapp, snapchat, reddit, tumblr,
	// wordpress, slack, whop, other). Empty for a note.
	Channels []string `json:"channels"`
	// Format (manual posts) is free text, for example "Story with a poll".
	Format *string `json:"format"`
	// Remind (manual posts): the maker gets a notice in the app's bell at
	// the time.
	Remind bool `json:"remind"`
	// ReminderSentAt is when the bell rang for the current time.
	ReminderSentAt *string `json:"reminder_sent_at"`
	// State (manual posts) is "planned" (its time is still to come), "due"
	// (its time passed and nobody marked it as posted) or "posted". Nil for
	// a note.
	State    *string             `json:"state"`
	PostedAt *string             `json:"posted_at"`
	PostedBy *CalendarNotePerson `json:"posted_by"`
	// PostedURL is the https link to the live post, when someone gave it.
	PostedURL *string `json:"posted_url"`
	// Color (notes) is the paper colour (#RRGGBB). Nil for a manual post.
	Color     *string             `json:"color"`
	CreatedBy *CalendarNotePerson `json:"created_by"`
	CreatedAt string              `json:"created_at"`
	UpdatedAt string              `json:"updated_at"`
}

// CalendarNoteList is the answer of CalendarNotes.List: the notes and
// manual posts by day and time, the days asked for and the time zone used.
type CalendarNoteList struct {
	Data      []CalendarNote `json:"data"`
	StartDate string         `json:"start_date"`
	EndDate   string         `json:"end_date"`
	// Timezone is the IANA time zone the days and times are in.
	Timezone string `json:"timezone"`
	// HasMore is true when the list stopped at its 1000 items (manual posts
	// come first): more notes exist in the period. Ask for fewer days to
	// read the rest.
	HasMore bool `json:"has_more"`
}

// CalendarNoteResponse is the answer of Get, Create and Update: one note and
// the time zone its Time and State are in.
type CalendarNoteResponse struct {
	Data     CalendarNote `json:"data"`
	Timezone string       `json:"timezone"`
}

// CalendarNoteDeleted is the `data` of a CalendarNotes.Delete answer.
type CalendarNoteDeleted struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

// CalendarNoteListParams filters CalendarNotes.List. Every field is
// optional; a nil params value uses the defaults.
type CalendarNoteListParams struct {
	// StartDate is the first day (YYYY-MM-DD). Default today in Timezone.
	StartDate string
	// EndDate is the last day (YYYY-MM-DD). Default 30 days after
	// StartDate; at most 366 days.
	EndDate string
	// Kind is "note" or "manual_post".
	Kind string
	// State lists manual posts in this state only: "planned", "due" (what
	// still waits to be posted) or "posted".
	State string
	// Timezone is the IANA time zone of the days and times. Default: the
	// person's OmniSocials setting, else UTC.
	Timezone string
}

// CalendarNoteGetParams sets the time zone of CalendarNotes.Get. A nil
// params value uses the person's OmniSocials setting, else UTC.
type CalendarNoteGetParams struct {
	// Timezone is the IANA time zone of Time and State.
	Timezone string
}

// CalendarNoteCreateParams is the request body for CalendarNotes.Create.
type CalendarNoteCreateParams struct {
	// Kind is "note" (default) or "manual_post".
	Kind string `json:"kind,omitempty"`
	// Title is the note's title, or what to post (required, at most 100
	// characters).
	Title string `json:"title"`
	// Date is the day (required, YYYY-MM-DD).
	Date string `json:"date"`
	// Time (manual posts) is HH:MM on a 24-hour clock in Timezone. Leave it
	// empty for the day only.
	Time string `json:"time,omitempty"`
	// Timezone is the IANA time zone of Time. Default: the person's
	// OmniSocials setting, else UTC.
	Timezone string `json:"timezone,omitempty"`
	// Channels (manual posts, required there) are 1 to 6 of: instagram,
	// facebook, tiktok, youtube, linkedin, linkedin_page, x, threads,
	// pinterest, bluesky, mastodon, google_business, telegram, discord,
	// whatsapp, snapchat, reddit, tumblr, wordpress, slack, whop, other.
	Channels []string `json:"channels,omitempty"`
	// Format (manual posts) is free text, for example "Story with a poll"
	// (at most 60 characters).
	Format string `json:"format,omitempty"`
	// Description holds the details (at most 500 characters).
	Description string `json:"description,omitempty"`
	// Remind (manual posts): a notice in the maker's bell at the time.
	// Default true when there is a time; needs a time.
	Remind *bool `json:"remind,omitempty"`
	// Color (notes) is the paper colour (#RRGGBB), default #FFE895.
	Color string `json:"color,omitempty"`
}

// CalendarNoteUpdateParams is the request body for CalendarNotes.Update.
// Send at least one field. Kind cannot change.
type CalendarNoteUpdateParams struct {
	Title string `json:"title,omitempty"`
	// Description: leave nil to keep, set a string to change, or set
	// omnisocials.Null to clear.
	Description any `json:"description,omitempty"`
	// Date moves the note to another day (YYYY-MM-DD); a manual post keeps
	// its time of day in Timezone.
	Date string `json:"date,omitempty"`
	// Time (manual posts): leave nil to keep, set "HH:MM" to change (the
	// bell rings again), or set omnisocials.Null for the day only.
	Time any `json:"time,omitempty"`
	// Timezone is the IANA time zone of Date and Time. It only reads Time
	// and a move: send it with Time or Date (alone it answers no_fields).
	Timezone string `json:"timezone,omitempty"`
	// Channels replaces the full list of networks (manual posts).
	Channels []string `json:"channels,omitempty"`
	// Format (manual posts): leave nil to keep, set a string to change, or
	// set omnisocials.Null to clear.
	Format any `json:"format,omitempty"`
	// Remind (manual posts) turns the bell at the time on or off.
	Remind *bool `json:"remind,omitempty"`
	// Color (notes) is the paper colour (#RRGGBB): leave nil to keep, set
	// "#RRGGBB" to change, or set omnisocials.Null to put the default
	// #FFE895 back.
	Color any `json:"color,omitempty"`
	// Posted (manual posts): Bool(true) marks it as posted now (a second
	// true changes nothing), Bool(false) undoes it.
	Posted *bool `json:"posted,omitempty"`
	// PostedURL (manual posts) is the https link to the live post, with
	// Posted true or on a posted one: leave nil to keep, set a string to
	// change, or set omnisocials.Null to clear.
	PostedURL any `json:"posted_url,omitempty"`
}

// List calls `GET /calendar/notes`: the notes and manual posts of the key's
// workspace, by day, from StartDate to EndDate (default today and the next
// 30 days, at most 366 days). Posts OmniSocials publishes are listed by
// Posts.List.
func (s *CalendarNotesService) List(ctx context.Context, params *CalendarNoteListParams) (*CalendarNoteList, error) {
	query := url.Values{}
	if params != nil {
		if params.StartDate != "" {
			query.Set("start_date", params.StartDate)
		}
		if params.EndDate != "" {
			query.Set("end_date", params.EndDate)
		}
		if params.Kind != "" {
			query.Set("kind", params.Kind)
		}
		if params.State != "" {
			query.Set("state", params.State)
		}
		if params.Timezone != "" {
			query.Set("timezone", params.Timezone)
		}
	}
	var out CalendarNoteList
	if err := s.client.get(ctx, "/calendar/notes", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get calls `GET /calendar/notes/:id`: one note or manual post of the key's
// workspace (404 not_found for one of another workspace).
func (s *CalendarNotesService) Get(ctx context.Context, id string, params *CalendarNoteGetParams) (*CalendarNoteResponse, error) {
	query := url.Values{}
	if params != nil && params.Timezone != "" {
		query.Set("timezone", params.Timezone)
	}
	var out CalendarNoteResponse
	if err := s.client.get(ctx, "/calendar/notes/"+url.PathEscape(id), query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Create calls `POST /calendar/notes`: add a note, or a manual post (Kind
// "manual_post", with 1 to 6 Channels). With a Time the maker gets a notice
// in the app's bell at that time (turn it off with Remind Bool(false)).
func (s *CalendarNotesService) Create(ctx context.Context, params *CalendarNoteCreateParams) (*CalendarNoteResponse, error) {
	var out CalendarNoteResponse
	if err := s.client.post(ctx, "/calendar/notes", jsonBody(params), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update calls `PATCH /calendar/notes/:id`: change a note or a manual post,
// move it to another Date, or mark a manual post as posted (Posted
// Bool(true), with an optional PostedURL) or back (Bool(false)). Anyone who
// may create posts changes a manual post; a plain note only its maker (403
// forbidden).
func (s *CalendarNotesService) Update(ctx context.Context, id string, params *CalendarNoteUpdateParams) (*CalendarNoteResponse, error) {
	var out CalendarNoteResponse
	if err := s.client.patch(ctx, "/calendar/notes/"+url.PathEscape(id), jsonBody(params), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete calls `DELETE /calendar/notes/:id`: delete a note or a manual post
// (a queued bell does not ring). Anyone who may create posts deletes a
// manual post; a plain note only its maker (403 forbidden).
func (s *CalendarNotesService) Delete(ctx context.Context, id string) (*ItemResponse[CalendarNoteDeleted], error) {
	var out ItemResponse[CalendarNoteDeleted]
	if err := s.client.do(ctx, http.MethodDelete, "/calendar/notes/"+url.PathEscape(id), nil, nil, "", &out); err != nil {
		return nil, err
	}
	return &out, nil
}
