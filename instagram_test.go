package omnisocials

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestInstagramLookup(t *testing.T) {
	var got string
	status, body := 200, `{"data":{"username":"natgeo","found":true,"account":{"id":"9","username":"natgeo","name":"National Geographic","profile_picture_url":null},"reason":null}}`
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path + " " + r.URL.Query().Get("username")
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))

	res, err := client.Instagram.Lookup(context.Background(), "@NatGeo")
	if err != nil {
		t.Fatalf("Instagram.Lookup: %v", err)
	}
	if got != "GET /instagram/lookup @NatGeo" {
		t.Fatalf("unexpected request: %s", got)
	}
	if !res.Data.Found || res.Data.Account == nil || *res.Data.Account.Name != "National Geographic" || res.Data.Account.ProfilePictureURL != nil {
		t.Fatalf("unexpected response: %+v", res.Data)
	}

	body = `{"data":{"username":"no.one","found":false,"account":null,"reason":"Check it by hand."}}`
	res, err = client.Instagram.Lookup(context.Background(), "no.one")
	if err != nil || res.Data.Found || res.Data.Account != nil || *res.Data.Reason != "Check it by hand." {
		t.Fatalf("unexpected not found answer: %+v, %v", res, err)
	}

	status, body = 409, `{"error":{"code":"facebook_not_connected","message":"Connect Facebook."}}`
	_, err = client.Instagram.Lookup(context.Background(), "natgeo")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "facebook_not_connected" {
		t.Fatalf("expected facebook_not_connected, got %v", err)
	}
}
