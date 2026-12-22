//go:build integration

package notify

import (
	"context"
	"testing"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

func TestFeishuDelivery_LinkedChatIsDelivered(t *testing.T) {
	pool := testdb.Pool(t)
	queries := db.New(pool)
	ctx := context.Background()
	userID := insertNotifyIntegrationUser(t, pool, "feishu-delivered@example.test")
	savedSearchID := insertNotifySavedSearch(t, pool, userID, "Backend Engineer", "seniority=senior")
	subID := insertNotifySubscription(t, pool, userID, savedSearchID, ChannelFeishu)
	jobID := insertNotifyJob(t, pool, "feishu-delivered", "Backend Engineer", "acme-backend-engineer")
	insertNotifyPendingMatch(t, pool, subID, jobID)
	if err := queries.UpsertFeishuLink(ctx, db.UpsertFeishuLinkParams{UserID: userID, ChatID: "oc_chat"}); err != nil {
		t.Fatal(err)
	}

	info, err := queries.GetSubscriptionForDelivery(ctx, subID)
	if err != nil {
		t.Fatal(err)
	}
	if !info.FeishuChatID.Valid || info.FeishuChatID.String != "oc_chat" {
		t.Fatalf("FeishuChatID = %+v, want oc_chat", info.FeishuChatID)
	}
	state, err := queries.GetAlertChannelState(ctx, userID)
	if err != nil || !state.FeishuLinked {
		t.Fatalf("alert state = %+v, %v; want Feishu linked", state, err)
	}
	notifier := &recordingNotifier{}
	runner := New(queries, &fakeSearcher{}, Router[Message]{ChannelFeishu: notifier}, DefaultConfig())
	stats, err := runner.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Delivered != 1 || notifier.dest != "oc_chat" || len(notifier.sent) != 1 {
		t.Fatalf("stats = %+v, dest = %q, sends = %d", stats, notifier.dest, len(notifier.sent))
	}
	notified, _ := matchState(t, pool, subID, jobID)
	if !notified {
		t.Fatal("successful Feishu delivery did not retire its match")
	}
}

func TestFeishuDelivery_UnlinkedChatSoftSkipsAndMeasuresBacklog(t *testing.T) {
	pool := testdb.Pool(t)
	queries := db.New(pool)
	ctx := context.Background()
	userID := insertNotifyIntegrationUser(t, pool, "feishu-unlinked@example.test")
	savedSearchID := insertNotifySavedSearch(t, pool, userID, "Backend Engineer", "seniority=senior")
	subID := insertNotifySubscription(t, pool, userID, savedSearchID, ChannelFeishu)
	jobID := insertNotifyJob(t, pool, "feishu-unlinked", "Backend Engineer", "acme-backend-engineer")
	insertNotifyPendingMatch(t, pool, subID, jobID)

	notifier := &recordingNotifier{}
	runner := New(queries, &fakeSearcher{}, Router[Message]{ChannelFeishu: notifier}, DefaultConfig())
	stats, err := runner.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.SoftSkips != 1 || stats.Delivered != 0 || len(notifier.sent) != 0 {
		t.Fatalf("stats = %+v, sends = %d; want one soft skip", stats, len(notifier.sent))
	}
	metrics, err := queries.NotifyBacklogMetrics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(metrics) != 1 || metrics[0].Deliverable || metrics[0].PendingSubscriptions != 1 {
		t.Fatalf("backlog metrics = %+v, want one undeliverable subscription", metrics)
	}
	notified, claimed := matchState(t, pool, subID, jobID)
	if notified || claimed {
		t.Fatalf("match notified=%v claimed=%v, want a pending released match", notified, claimed)
	}
}
