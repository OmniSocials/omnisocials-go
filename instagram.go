package omnisocials

import (
	"context"
	"net/url"
)

// InstagramService covers the /instagram endpoints (look up an account by its
// exact username).
type InstagramService struct {
	client *Client
}

// InstagramAccount is a public Instagram business or creator account.
type InstagramAccount struct {
	ID       *string `json:"id"`
	Username string  `json:"username"`
	Name     *string `json:"name"`
	// ProfilePictureURL is a temporary link of Instagram; copy the picture
	// when you want to keep it.
	ProfilePictureURL *string `json:"profile_picture_url"`
}

// InstagramLookup is the result of Instagram.Lookup.
type InstagramLookup struct {
	// Username is the username that was looked up, in small letters and
	// without "@".
	Username string `json:"username"`
	// Found is true when a public business or creator account has this
	// username.
	Found bool `json:"found"`
	// Account is nil when Found is false.
	Account *InstagramAccount `json:"account"`
	// Reason says why nothing was found; nil when Found is true.
	Reason *string `json:"reason"`
}

// InstagramLookupResponse is the Instagram.Lookup response.
type InstagramLookupResponse struct {
	Data InstagramLookup `json:"data"`
}

// Lookup calls `GET /instagram/lookup?username=`: check one exact Instagram
// username (with or without "@") before you tag it in `user_tags`.
// Found false does not prove that the username is free: Instagram gives the
// same answer for a personal, private or age-restricted account. A lookup that
// could not run returns an error (409 for a missing connection, 429 for a
// limit, 502 when Instagram did not answer). 100 lookups an hour per workspace.
func (s *InstagramService) Lookup(ctx context.Context, username string) (*InstagramLookupResponse, error) {
	var out InstagramLookupResponse
	if err := s.client.get(ctx, "/instagram/lookup", url.Values{"username": {username}}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
