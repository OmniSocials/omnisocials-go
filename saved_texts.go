package omnisocials

import (
	"context"
	"encoding/json"
	"net/url"
)

// SavedTextsService covers the /saved-texts endpoints: a first comment or a
// DM the workspace saved once under a name, to pick again next to the field
// in the app (the Saved menu). A pick copies the text, nothing points at the
// saved text: pass Text as a channel's first_comment on Posts.Create, or as
// an automation's Actions.DM.Text (and Button as Actions.DM.Button). Uses
// the posts:read / posts:write scopes; reading also needs a role that may
// create and schedule posts or use the social inbox (403
// insufficient_permission). Errors carry invalid_kind, name_required,
// text_required, text_too_long, invalid_button, duplicate_name, no_fields,
// kind_cannot_change (400), not_found (404) and saved_text_limit (409, 200
// per kind per workspace).
type SavedTextsService struct {
	client *Client
}

// SavedText is a first comment or a DM the workspace saved once under a
// name.
type SavedText struct {
	ID string `json:"id"`
	// Kind is "first_comment" or "dm" and never changes.
	Kind string `json:"kind"`
	// Name is unique per kind in the workspace (case-insensitive), at most
	// 120 characters.
	Name string `json:"name"`
	// Text keeps its line breaks.
	Text string `json:"text"`
	// Button is the DM's link button, nil when there is none (always nil on
	// a first comment).
	Button    *SavedTextButton `json:"button"`
	CreatedAt string           `json:"created_at,omitempty"`
	UpdatedAt string           `json:"updated_at,omitempty"`
}

// SavedTextButton is the link button under a saved DM: Title 1 to 20
// characters, URL starting with https:// (at most 900 characters). The URL
// is stored as the parsed address ("https://example.com" becomes
// "https://example.com/").
type SavedTextButton struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// SavedTextListParams filters SavedTexts.List.
type SavedTextListParams struct {
	// Kind lists only "first_comment" or only "dm". Empty lists both kinds,
	// ordered by kind, then name.
	Kind string
}

// SavedTextCreateParams is the request body for SavedTexts.Create.
type SavedTextCreateParams struct {
	// Kind is "first_comment" or "dm".
	Kind string `json:"kind"`
	// Name is at most 120 characters; white space folds to one space.
	Name string `json:"name"`
	// Text: a first comment holds 1 to 2,200 characters, a DM 1 to 1,000
	// (640 with a Button). A longer text is refused, never cut.
	Text string `json:"text"`
	// Button is a link button under a DM ("dm" only).
	Button *SavedTextButton `json:"button,omitempty"`
}

// SavedTextUpdateParams is the request body for SavedTexts.Update. A field
// left empty keeps its value. The kind never changes.
type SavedTextUpdateParams struct {
	// Name renames the saved text.
	Name string `json:"name,omitempty"`
	// Text replaces the text (the limits of the saved text's kind).
	Text string `json:"text,omitempty"`
	// Button replaces the stored button; nil keeps it.
	Button *SavedTextButton `json:"button,omitempty"`
	// RemoveButton sends "button": null, which removes the stored button (a
	// nil Button is left out and keeps it). It is ignored when Button is
	// set.
	RemoveButton bool `json:"-"`
}

// MarshalJSON sends "button": null when RemoveButton is set and Button is
// nil; otherwise the plain fields.
func (p SavedTextUpdateParams) MarshalJSON() ([]byte, error) {
	type plain SavedTextUpdateParams
	if !p.RemoveButton || p.Button != nil {
		return json.Marshal(plain(p))
	}
	return json.Marshal(struct {
		plain
		Button json.RawMessage `json:"button"`
	}{plain(p), Null})
}

// List calls `GET /saved-texts`: the workspace's saved texts, optionally
// only one Kind. A nil params value lists both kinds.
func (s *SavedTextsService) List(ctx context.Context, params *SavedTextListParams) (*ListResponse[SavedText], error) {
	query := url.Values{}
	if params != nil && params.Kind != "" {
		query.Set("kind", params.Kind)
	}
	var out ListResponse[SavedText]
	if err := s.client.get(ctx, "/saved-texts", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get calls `GET /saved-texts/:id`: one saved text.
func (s *SavedTextsService) Get(ctx context.Context, id string) (*ItemResponse[SavedText], error) {
	var out ItemResponse[SavedText]
	if err := s.client.get(ctx, "/saved-texts/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Create calls `POST /saved-texts`: save a text. The name is unique per kind
// in the workspace (case-insensitive).
func (s *SavedTextsService) Create(ctx context.Context, params *SavedTextCreateParams) (*ItemResponse[SavedText], error) {
	var out ItemResponse[SavedText]
	if err := s.client.post(ctx, "/saved-texts", jsonBody(params), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update calls `PATCH /saved-texts/:id`: change the name, the text or the
// button (RemoveButton removes it).
func (s *SavedTextsService) Update(ctx context.Context, id string, params *SavedTextUpdateParams) (*ItemResponse[SavedText], error) {
	var out ItemResponse[SavedText]
	if err := s.client.patch(ctx, "/saved-texts/"+url.PathEscape(id), jsonBody(params), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete calls `DELETE /saved-texts/:id`: delete a saved text (204 on
// success).
func (s *SavedTextsService) Delete(ctx context.Context, id string) error {
	return s.client.del(ctx, "/saved-texts/"+url.PathEscape(id))
}
