package omnisocials

import (
	"context"
	"net/http"
	"testing"
)

func TestInboxReplyMentionAuthor(t *testing.T) {
	ctx := context.Background()
	reply := `{"data":{"id":"104970664","text":"Jamie Rivera Thanks!"},` +
		`"mention":{"status":"tagged","name":"Jamie Rivera","message":"Facebook shows the name as a clickable tag."}}`

	client, got := recordRequests(t, reply, http.StatusOK)
	res, err := client.Inbox.Reply(ctx, "fb_comment_1_2", &InboxReplyParams{
		Text:          "Thanks!",
		MessageID:     "104970331",
		MentionAuthor: true,
	})
	if err != nil {
		t.Fatalf("Inbox.Reply: %v", err)
	}
	req := (*got)[0]
	if req.method != http.MethodPost || req.path != "/inbox/conversations/fb_comment_1_2/reply" {
		t.Fatalf("unexpected request: %+v", req)
	}
	if req.body["mention_author"] != true || req.body["message_id"] != "104970331" {
		t.Fatalf("expected mention_author and message_id in body, got %v", req.body)
	}
	if res.Mention == nil || res.Mention.Status != MentionTagged || res.Mention.Name != "Jamie Rivera" {
		t.Fatalf("unexpected mention: %+v", res.Mention)
	}

	client, got = recordRequests(t, `{"data":{"id":"1"}}`, http.StatusOK)
	res, err = client.Inbox.Reply(ctx, "fb_comment_1_2", &InboxReplyParams{Text: "Thanks!"})
	if err != nil {
		t.Fatalf("Inbox.Reply: %v", err)
	}
	if _, ok := (*got)[0].body["mention_author"]; ok {
		t.Fatalf("mention_author must be left out when false, got %v", (*got)[0].body)
	}
	if res.Mention != nil {
		t.Fatalf("Mention must be nil without mention_author, got %+v", res.Mention)
	}
}
