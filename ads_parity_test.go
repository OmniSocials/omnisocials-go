package omnisocials

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

type parityRequest struct {
	method, path, query string
	body                map[string]any
	rawBody             string
}

func parityClient(t *testing.T, requests *[]parityRequest, answer string) *Client {
	t.Helper()
	return newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		if len(data) > 0 {
			if err := json.Unmarshal(data, &body); err != nil {
				t.Errorf("request body is not JSON: %s", data)
			}
		}
		*requests = append(*requests, parityRequest{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, body, string(data)})
		fmt.Fprint(w, answer)
	}), WithMaxRetries(0))
}

func TestAdsParityServicesAreWired(t *testing.T) {
	client, err := NewClient(WithAPIKey("omsk_test_key"))
	if err != nil {
		t.Fatal(err)
	}
	v := reflect.ValueOf(client.Ads).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if f.Kind() == reflect.Pointer && v.Type().Field(i).IsExported() && f.IsNil() {
			t.Fatalf("client.Ads.%s is nil", v.Type().Field(i).Name)
		}
	}
	// One method per route of backend/routes/api/v1/adsParity.js.
	counts := map[string]int{
		"Objects": 9, "CampaignAds": 5, "Comments": 4, "Targeting": 4, "Audiences": 8,
		"LeadForms": 6, "Leads": 3, "Conversions": 9, "Insights": 6, "Reports": 3,
		"Rules": 11, "Results": 5, "Media": 4, "Previews": 2, "Partnership": 3,
		"Accounts": 11, "ReachFrequency": 4, "Studies": 2, "BudgetSchedules": 3, "Google": 9,
	}
	total := 2 // Ads.BulkStatus and Ads.Duplicate
	for name, want := range counts {
		got := v.FieldByName(name).Type().NumMethod()
		if got != want {
			t.Fatalf("client.Ads.%s has %d methods, want %d", name, got, want)
		}
		total += got
	}
	if total != 113 {
		t.Fatalf("expected 113 parity methods, got %d", total)
	}
	if len(AdsWebhookEvents) != 13 {
		t.Fatalf("expected 13 ads webhook events, got %d", len(AdsWebhookEvents))
	}
}

func TestAdsParityRequests(t *testing.T) {
	var requests []parityRequest
	client := parityClient(t, &requests, `{"data":{}}`)
	ctx := context.Background()
	last := func() parityRequest { return requests[len(requests)-1] }

	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	must(client.Ads.Objects.Tree(ctx, 3, &AdTreeParams{From: "2026-10-01", Status: []string{"active", "paused"}, Limit: 10}))
	if r := last(); r.method != http.MethodGet || r.path != "/ads/accounts/3/tree" ||
		r.query != "from=2026-10-01&limit=10&status=active%2Cpaused" {
		t.Fatalf("Objects.Tree sent %s %s?%s", r.method, r.path, r.query)
	}

	must(client.Ads.Objects.Update(ctx, 3, "ad_set", "238", &AdObjectUpdateParams{Name: "Autumn", EndAt: Null}))
	if r := last(); r.method != http.MethodPatch || r.path != "/ads/accounts/3/objects/ad_set/238" ||
		r.rawBody != `{"name":"Autumn","end_at":null}` {
		t.Fatalf("Objects.Update sent %s %s %s", r.method, r.path, r.rawBody)
	}

	must(client.Ads.Objects.SetStatus(ctx, 3, "ad", "77", &AdStatusParams{Status: "paused"}))
	if r := last(); r.method != http.MethodPut || r.path != "/ads/accounts/3/objects/ad/77/status" || r.rawBody != `{"status":"paused"}` {
		t.Fatalf("Objects.SetStatus sent %s %s %s", r.method, r.path, r.rawBody)
	}

	must(client.Ads.Audiences.RemoveMembers(ctx, "aud 1", &AdAudienceMembersParams{
		AdAccountID: 3, Schema: []string{"email"}, Rows: [][]string{{"fake-hash-1"}},
	}))
	if r := last(); r.method != http.MethodDelete || r.path != "/ads/audiences/aud%201/members" ||
		r.rawBody != `{"ad_account_id":3,"schema":["email"],"rows":[["fake-hash-1"]]}` {
		t.Fatalf("Audiences.RemoveMembers sent %s %s %s", r.method, r.path, r.rawBody)
	}

	must(client.Ads.Audiences.AddMembers(ctx, "aud 1", &AdAudienceMembersParams{
		AdAccountID: 3, Schema: []string{"email"}, Rows: [][]string{{"fake-hash-1"}}, ConsentConfirmed: Bool(true),
	}))
	if r := last(); r.method != http.MethodPost || r.path != "/ads/audiences/aud%201/members" ||
		r.rawBody != `{"ad_account_id":3,"schema":["email"],"rows":[["fake-hash-1"]],"consent_confirmed":true}` {
		t.Fatalf("Audiences.AddMembers sent %s %s %s", r.method, r.path, r.rawBody)
	}

	must(client.Ads.Audiences.Create(ctx, &AdAudienceCreateParams{
		AdAccountID: 3, Name: "Buyers", Kind: "customer_list", CustomerFileSource: "user_provided",
		Schema: []string{"email"}, Rows: [][]string{{"fake-hash-2"}}, ConsentConfirmed: Bool(true),
	}))
	if r := last(); r.body["customer_file_source"] != "user_provided" || r.body["schema"] == nil || r.body["rows"] == nil ||
		r.body["consent_confirmed"] != true {
		t.Fatalf("Audiences.Create sent %s", r.rawBody)
	}

	must(client.Ads.Conversions.SendEvents(ctx, &AdConversionEventsParams{
		AdAccountID: 3, DestinationID: "px1", Events: []map[string]any{{"event_name": "Purchase"}}, Test: true,
	}))
	if r := last(); r.method != http.MethodPost || r.path != "/ads/conversions/events" ||
		r.rawBody != `{"ad_account_id":3,"destination_id":"px1","events":[{"event_name":"Purchase"}],"test":true}` {
		t.Fatalf("Conversions.SendEvents sent %s %s %s", r.method, r.path, r.rawBody)
	}

	must(client.Ads.Conversions.SendRouted(ctx, &AdConversionSendParams{
		Events: []map[string]any{{"event_name": "Purchase", "event_id": "o-1"}},
	}))
	if r := last(); r.method != http.MethodPost || r.path != "/ads/conversions/send" ||
		r.rawBody != `{"events":[{"event_id":"o-1","event_name":"Purchase"}]}` {
		t.Fatalf("Conversions.SendRouted sent %s %s %s", r.method, r.path, r.rawBody)
	}
	must(client.Ads.Conversions.SendRouted(ctx, &AdConversionSendParams{
		Events: []map[string]any{{"event_name": "Purchase"}}, Test: true,
	}))
	if r := last(); r.rawBody != `{"events":[{"event_name":"Purchase"}],"test":true}` {
		t.Fatalf("Conversions.SendRouted with Test sent %s", r.rawBody)
	}
	must(client.Ads.Conversions.ListRoutes(ctx))
	if r := last(); r.method != http.MethodGet || r.path != "/ads/conversions/routes" || r.query != "" {
		t.Fatalf("Conversions.ListRoutes sent %s %s?%s", r.method, r.path, r.query)
	}
	must(client.Ads.Conversions.SetRoute(ctx, &AdConversionRouteParams{EventName: "Purchase", AdAccountID: 3, DestinationID: "px1"}))
	if r := last(); r.method != http.MethodPut || r.path != "/ads/conversions/routes" ||
		r.rawBody != `{"event_name":"Purchase","ad_account_id":3,"destination_id":"px1"}` {
		t.Fatalf("Conversions.SetRoute sent %s %s %s", r.method, r.path, r.rawBody)
	}
	must(client.Ads.Conversions.SetRoute(ctx, &AdConversionRouteParams{EventName: "Purchase", AdAccountID: 3, DestinationID: "px1", NetworkEvent: "CompletePayment"}))
	if r := last(); r.body["network_event"] != "CompletePayment" {
		t.Fatalf("Conversions.SetRoute with NetworkEvent sent %s", r.rawBody)
	}
	must(client.Ads.Conversions.DeleteRoute(ctx, 42))
	if r := last(); r.method != http.MethodDelete || r.path != "/ads/conversions/routes/42" || r.rawBody != "" {
		t.Fatalf("Conversions.DeleteRoute sent %s %s %q", r.method, r.path, r.rawBody)
	}
	must(client.Ads.Conversions.Log(ctx, &AdConversionLogParams{Limit: 20, Before: 900}))
	if r := last(); r.method != http.MethodGet || r.path != "/ads/conversions/log" || r.query != "before=900&limit=20" {
		t.Fatalf("Conversions.Log sent %s %s?%s", r.method, r.path, r.query)
	}
	must(client.Ads.Conversions.Log(ctx, nil))
	if r := last(); r.query != "" {
		t.Fatalf("Conversions.Log(nil) sent ?%s", r.query)
	}

	// The answers decode into their types.
	var sendReqs []parityRequest
	sendClient := parityClient(t, &sendReqs, `{"data":{"received":2,"sent":1,"failed":1,"held":0,"events":[{"index":0,"event_name":"Purchase","event_id":"o-1","deliveries":[{"network":"meta","ad_account_id":"7","destination_id":"1234567890","status":"accepted"},{"network":"google","ad_account_id":9,"destination_id":"987654321","status":"failed","reason":"no_match_key","message":"No Google click id, email, phone or IP address: Google cannot match this event to a person."}]},{"index":1,"event_name":"Newsletter","deliveries":[]}],"unrouted":["Newsletter"]}}`)
	sent, err := sendClient.Ads.Conversions.SendRouted(ctx, &AdConversionSendParams{Events: []map[string]any{{"event_name": "Purchase"}}})
	if err != nil {
		t.Fatal(err)
	}
	if d := sent.Data; d.Sent != 1 || d.Failed != 1 || len(d.Events) != 2 || len(d.Unrouted) != 1 ||
		d.Events[0].Deliveries[0].AdAccountID != 7 || d.Events[0].Deliveries[1].Reason != "no_match_key" {
		t.Fatalf("SendRouted answer decoded as %+v", d)
	}
	var logReqs []parityRequest
	logClient := parityClient(t, &logReqs, `{"data":{"next_before":41,"events":[{"id":42,"received_at":"2026-12-10T09:12:01.000Z","event_time":null,"event_name":"Purchase","event_id":"o-1","value":49.5,"currency":"EUR","source":"api","test":false,"deliveries":[{"network":"meta","status":"accepted"}]}]}}`)
	logged, err := logClient.Ads.Conversions.Log(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d := logged.Data; d.NextBefore == nil || *d.NextBefore != 41 || len(d.Events) != 1 || d.Events[0].Value == nil ||
		*d.Events[0].Value != 49.5 || d.Events[0].EventTime != nil || d.Events[0].Deliveries[0].Status != "accepted" {
		t.Fatalf("Log answer decoded as %+v", d)
	}

	must(client.Ads.Media.Delete(ctx, "v9", &AdMediaRefParams{AdAccountID: 3, Type: "video"}))
	if r := last(); r.method != http.MethodDelete || r.path != "/ads/media/v9" ||
		r.query != "ad_account_id=3&type=video" || r.rawBody != "" {
		t.Fatalf("Media.Delete sent %s %s?%s %q", r.method, r.path, r.query, r.rawBody)
	}

	must(client.Ads.LeadForms.Create(ctx, &AdLeadFormCreateParams{
		AdAccountID: 3, Name: "Quote", PrivacyPolicyURL: "https://example.com/privacy",
		Questions: []AdLeadFormQuestion{{Type: "email"}}, ThankYou: AdLeadFormThankYou{Title: "Thanks"},
		AcceptTerms: Bool(true),
	}))
	if r := last(); r.path != "/ads/lead-forms" || r.body["accept_terms"] != true {
		t.Fatalf("LeadForms.Create sent %s", r.rawBody)
	}

	must(client.Ads.ReachFrequency.Create(ctx, &AdReachFrequencyParams{
		AdAccountID: 3, Objective: "awareness", Targeting: AdCampaignTargeting{Countries: []string{"NL"}},
		StartAt: "2026-12-01T00:00:00Z", EndAt: "2026-12-14T00:00:00Z", Reach: 200000, FrequencyCap: 2,
	}))
	if r := last(); r.path != "/ads/reach-frequency" || r.rawBody != `{"ad_account_id":3,"objective":"awareness",`+
		`"targeting":{"countries":["NL"]},"start_at":"2026-12-01T00:00:00Z","end_at":"2026-12-14T00:00:00Z",`+
		`"reach":200000,"frequency_cap":2}` {
		t.Fatalf("ReachFrequency.Create sent %s", r.rawBody)
	}

	must(client.Ads.Insights.Query(ctx, &AdInsightsQueryParams{AdAccountID: 3, Level: "ad", Breakdowns: []string{"country"}, From: "2026-10-01"}))
	if r := last(); r.rawBody != `{"ad_account_id":3,"level":"ad","breakdowns":["country"],"from":"2026-10-01"}` {
		t.Fatalf("Insights.Query sent %s", r.rawBody)
	}

	must(client.Ads.Accounts.UpdateSettings(ctx, 3, &AdAccountSettingsParams{SpendCap: Null, ConfirmBudgetAmount: "remove"}))
	if r := last(); r.path != "/ads/accounts/3/settings" || r.rawBody != `{"spend_cap":null,"confirm_budget_amount":"remove"}` {
		t.Fatalf("Accounts.UpdateSettings sent %s %s", r.path, r.rawBody)
	}

	must(client.Ads.Google.AdSchedule(ctx, 3, "987"))
	if r := last(); r.path != "/ads/google/ad-schedule" || r.query != "ad_account_id=3&external_campaign_id=987" {
		t.Fatalf("Google.AdSchedule sent %s?%s", r.path, r.query)
	}

	must(client.Ads.Update(ctx, 7, &AdCampaignUpdateParams{
		Name: "Leads", Objective: "lead_generation",
		Settings: &AdNetworkSettings{LeadFormID: "lf-1", Optimization: &AdOptimizationSettings{
			Bidding: &AdBiddingSetting{Strategy: "cost_cap", Amount: 4},
		}},
	}))
	if r := last(); r.method != http.MethodPatch || r.path != "/ads/campaigns/7" || !reflect.DeepEqual(r.body["settings"], map[string]any{
		"optimization": map[string]any{"bidding": map[string]any{"strategy": "cost_cap", "amount": float64(4)}},
		"lead_form_id": "lf-1",
	}) {
		t.Fatalf("Ads.Update sent %s %s %s", r.method, r.path, r.rawBody)
	}

	draft := testAdDraftParams()
	draft.Platforms = []AdDraftPlatform{{Platform: "meta", Settings: &AdNetworkSettings{LeadFormID: "lf-1"}}}
	draft.Targeting.Networks = map[string]AdNetworkTargeting{
		"meta": {Include: map[string][]AdTargetingItem{"interest": {{ID: "6003", Name: "Running"}}}},
	}
	must(client.Ads.Drafts.Create(ctx, draft))
	r := last()
	platforms, _ := r.body["platforms"].([]any)
	targeting, _ := r.body["targeting"].(map[string]any)
	if len(platforms) != 1 || platforms[0].(map[string]any)["settings"] == nil || targeting["networks"] == nil {
		t.Fatalf("Drafts.Create did not send platform settings and network targeting: %s", r.rawBody)
	}
}

// Every parity call that can start or raise spend is sent exactly once after
// a 5xx: the first attempt may have gone through.
// Results per ad: ad_id and utm_content on a row, the ad_id filter, and
// main on a metric.
func TestAdResultsPerAd(t *testing.T) {
	var requests []parityRequest
	client := parityClient(t, &requests, `{"data":{}}`)
	ctx := context.Background()

	rows := []AdResultRow{
		{Day: "2026-12-09", Metric: "booked_calls", Value: 3, UTMContent: "1042"},
		{Day: "2026-12-09", Metric: "revenue", Value: 1200, AdID: 1042},
	}
	if _, err := client.Ads.Results.Upload(ctx, rows); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(requests[0].rawBody, `"utm_content":"1042"`) || !strings.Contains(requests[0].rawBody, `"ad_id":1042`) {
		t.Fatalf("unexpected upload body: %s", requests[0].rawBody)
	}
	if strings.Count(requests[0].rawBody, `"ad_id"`) != 1 {
		t.Fatalf("a row without an ad must leave ad_id out: %s", requests[0].rawBody)
	}
	if _, err := client.Ads.Results.List(ctx, &AdResultListParams{AdID: 1042}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Ads.Results.Totals(ctx, &AdResultListParams{AdID: 1042, From: "2026-12-01"}); err != nil {
		t.Fatal(err)
	}
	if requests[1].query != "ad_id=1042" || requests[2].query != "ad_id=1042&from=2026-12-01" {
		t.Fatalf("unexpected queries: %q, %q", requests[1].query, requests[2].query)
	}
	if _, err := client.Ads.Results.PutMetric(ctx, "booked_calls", &AdResultMetricParams{Label: "Booked calls", Main: Bool(true)}); err != nil {
		t.Fatal(err)
	}
	if got := requests[3].rawBody; got != `{"label":"Booked calls","main":true}` {
		t.Fatalf("unexpected metric body: %s", got)
	}
}

// Second chance: copies of ads with little spend in a new draft. The body
// leaves the optional fields out, and the answers decode into their types.
func TestAdsSecondChance(t *testing.T) {
	var requests []parityRequest
	client := parityClient(t, &requests, `{"data":{"group_id":"g-2","name":"Spring · second chance","objective":"traffic","status":"draft","can_launch":true,"budget":{"type":"daily","amount":10,"currency":"EUR"},"schedule":{"duration_days":7},"second_chance":{"from_campaign_id":"7","from_name":"Spring","ad_count":2,"keep_engagement":true,"originals_paused_at":null},"targeting":{},"ads":[],"campaigns":[],"review_url":"https://app.omnisocials.com/ads/create?group=g-2"}}`)
	ctx := context.Background()

	res, err := client.Ads.SecondChance(ctx, 7, &AdSecondChanceParams{AdIDs: []AdID{812, 815}, DailyAmount: 10, KeepEngagement: true})
	if err != nil {
		t.Fatal(err)
	}
	if r := requests[0]; r.method != http.MethodPost || r.path != "/ads/campaigns/7/second-chance" ||
		r.rawBody != `{"ad_ids":[812,815],"daily_amount":10,"keep_engagement":true}` {
		t.Fatalf("SecondChance sent %s %s %s", r.method, r.path, r.rawBody)
	}
	if sc := res.Data.SecondChance; sc == nil || sc.FromCampaignID != 7 || sc.AdCount != 2 || !sc.KeepEngagement ||
		sc.OriginalsPausedAt != nil || res.Data.ReviewURL == "" {
		t.Fatalf("SecondChance answer decoded as %+v", res.Data)
	}
	if _, err := client.Ads.SecondChance(ctx, 7, &AdSecondChanceParams{
		AdIDs: []AdID{812}, DailyAmount: 12.5, StartAt: "2026-12-12T08:00:00Z", DurationDays: 7,
	}); err != nil {
		t.Fatal(err)
	}
	if r := requests[1]; r.rawBody != `{"ad_ids":[812],"daily_amount":12.5,"start_at":"2026-12-12T08:00:00Z","duration_days":7}` {
		t.Fatalf("SecondChance with StartAt sent %s", r.rawBody)
	}

	// GET /ads/campaigns/{id} carries the hint and the copies; each ad its mark.
	var campaign AdCampaign
	if err := json.Unmarshal([]byte(`{"id":"7","name":"Spring","platform":"meta","campaign_type":"campaign","status":"active","second_chance":null,
		"second_chance_hint":{"days":4,"share":0.05,"total_spend":120.5,"currency":"EUR","ad_ids":[812,813],"ads":[{"pair_key":"k1","ad_ids":[812,813],"name":"Hook B","spend":2.1,"share":0.017}]},
		"second_chances":[{"campaign_id":"9","group_id":"g-2","name":"Spring · second chance","status":"active","started":true,"ad_ids":[815],"paused_at":"2026-12-11T09:00:00.000Z"}]}`), &campaign); err != nil {
		t.Fatal(err)
	}
	if h := campaign.SecondChanceHint; campaign.SecondChance != nil || h == nil || h.Days != 4 || len(h.AdIDs) != 2 ||
		h.Ads[0].PairKey != "k1" || h.Ads[0].Share != 0.017 || len(campaign.SecondChances) != 1 ||
		campaign.SecondChances[0].CampaignID != 9 || !campaign.SecondChances[0].Started || campaign.SecondChances[0].PausedAt == nil {
		t.Fatalf("campaign decoded as %+v", campaign)
	}
	var ad AdCampaignAd
	if err := json.Unmarshal([]byte(`{"id":"815","kind":"creative","status":"paused","review":{"status":null,"reasons":[]},"second_chance":{"group_id":"g-2","campaign_id":9,"paused_at":null}}`), &ad); err != nil {
		t.Fatal(err)
	}
	if sc := ad.SecondChance; sc == nil || sc.GroupID != "g-2" || sc.CampaignID == nil || *sc.CampaignID != 9 || sc.PausedAt != nil {
		t.Fatalf("ad decoded as %+v", ad)
	}
}

func TestAdsParityMoneyCallsAreNotRetriedAfter5xx(t *testing.T) {
	var calls atomic.Int32
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, `{"error":{"code":"bad_gateway","message":"upstream"}}`)
	}), WithMaxRetries(2))
	ctx := context.Background()
	call := func(_ any, err error) error { return err }

	cases := map[string]func() error{
		"Objects.Update": func() error {
			return call(client.Ads.Objects.Update(ctx, 3, "ad_set", "238", &AdObjectUpdateParams{
				Budget: &AdBudget{Amount: 40, Currency: "EUR"}, ConfirmBudgetAmount: 40,
			}))
		},
		"Objects.SetStatus": func() error {
			return call(client.Ads.Objects.SetStatus(ctx, 3, "campaign", "120", &AdStatusParams{Status: "active", ConfirmBudgetAmount: 20}))
		},
		"BulkStatus": func() error {
			return call(client.Ads.BulkStatus(ctx, &AdBulkStatusParams{CampaignIDs: []AdID{7, 8}, Status: "active", ConfirmBudgetAmount: 25}))
		},
		"CampaignAds.SetStatus": func() error {
			return call(client.Ads.CampaignAds.SetStatus(ctx, 7, 51, &AdStatusParams{Status: "active", ConfirmBudgetAmount: 25}))
		},
		"Rules.Create": func() error {
			return call(client.Ads.Rules.Create(ctx, &AdRuleParams{
				Name:                  "Scale winners",
				Conditions:            []AdRuleCondition{{Metric: "ctr", Op: "gt", Value: 2}},
				Action:                &AdRuleAction{Type: "adjust_budget", Percent: 20, MaxDailyBudget: 50},
				ConfirmMaxDailyBudget: 50,
			}))
		},
		"Rules.Update": func() error { return call(client.Ads.Rules.Update(ctx, 4, &AdRuleParams{Enabled: Bool(true)})) },
		"Rules.Undo":   func() error { return call(client.Ads.Rules.Undo(ctx, 9, 25)) },
		"Accounts.UpdateSettings": func() error {
			return call(client.Ads.Accounts.UpdateSettings(ctx, 3, &AdAccountSettingsParams{SpendCap: 500, ConfirmBudgetAmount: 500}))
		},
		"ReachFrequency.Reserve": func() error {
			return call(client.Ads.ReachFrequency.Reserve(ctx, "rf-1", &AdReachFrequencyReserveParams{AdAccountID: 3, ConfirmBudgetAmount: 1000}))
		},
		"BudgetSchedules.Create": func() error {
			return call(client.Ads.BudgetSchedules.Create(ctx, 7, &AdBudgetScheduleParams{
				StartAt: "2026-11-27T00:00:00Z", EndAt: "2026-11-30T00:00:00Z",
				BudgetIncrease: AdBudgetIncrease{Type: "absolute", Value: 30}, ConfirmBudgetAmount: 30,
			}))
		},
	}
	for name, fn := range cases {
		calls.Store(0)
		assertErrorAs[*ServerError](t, fn())
		if got := calls.Load(); got != 1 {
			t.Fatalf("%s must be sent once after a 502, got %d attempts", name, got)
		}
	}

	// A parity read keeps the normal retries.
	calls.Store(0)
	if _, err := client.Ads.Objects.Tree(ctx, 3, nil); err == nil {
		t.Fatal("expected an error")
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("Objects.Tree (a read) should be tried 3 times, got %d", got)
	}
}

func TestAdsParityCapabilitiesAndTreeDecode(t *testing.T) {
	var requests []parityRequest
	client := parityClient(t, &requests, `{"data":{"networks":[{"key":"meta","label":"Meta","runs_on":"","identity":"",
		"goals":{"lead_generation":{"ok":true,"apiOnly":true,"needs":["lead_form"]}},"media":{},"text":{},"ctas":[],
		"no_cta":false,"extra_fields":[],"min_daily_budget":{"default":1},"review":"",
		"bid_strategies":["lowest_cost","cost_cap"],"settings":{"lead_form_id":"Meta instant form id"},
		"ad_fields":{"media_ref":"from the library"}}],"goals":[],"ctas":[],"create_networks":["meta"],
		"features":{"meta":["tree","audiences"]},"feature_labels":{"tree":"Campaigns"},
		"targeting_types":{"meta":["interest","location"]},"api_goals":["lead_generation","conversions","messages","calls"]}}`)
	caps, err := client.Ads.Capabilities(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	meta := caps.Data.Networks[0]
	if !meta.Goals["lead_generation"].APIOnly || meta.Goals["lead_generation"].Needs[0] != "lead_form" ||
		len(meta.BidStrategies) != 2 || meta.Settings["lead_form_id"] == "" || meta.AdFields["media_ref"] == "" ||
		caps.Data.Features["meta"][1] != "audiences" || caps.Data.TargetingTypes["meta"][0] != "interest" ||
		len(caps.Data.APIGoals) != 4 || caps.Data.FeatureLabels["tree"] != "Campaigns" {
		t.Fatalf("unexpected capabilities: %+v", caps.Data)
	}

	var treeRequests []parityRequest
	treeClient := parityClient(t, &treeRequests, `{"data":{"ad_account_id":"3","platform":"meta","currency":"EUR",
		"from":"2026-10-01","to":"2026-10-31","next_cursor":null,"campaigns":[{"level":"campaign","external_id":"120",
		"name":"Outside","status":"active","budget":{"type":"daily","amount":20,"currency":"EUR"},"objective":null,
		"start_at":null,"end_at":null,"metrics":{"spend":12.5,"impressions":4000,"reach":null},"source":"external",
		"campaign_id":null,"children":[{"level":"ad_set","external_id":"238","name":"Set","status":"paused",
		"budget":null,"objective":null,"start_at":null,"end_at":null,"metrics":null}]}]}}`)
	tree, err := treeClient.Ads.Objects.Tree(context.Background(), 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := tree.Data.Campaigns[0]
	if tree.Data.AdAccountID != 3 || c.Source != "external" || c.Metrics == nil || *c.Metrics.Spend != 12.5 ||
		c.Metrics.Reach != nil || len(c.Children) != 1 || c.Children[0].Budget != nil || treeRequests[0].query != "" {
		t.Fatalf("unexpected tree: %+v", tree.Data)
	}
}
