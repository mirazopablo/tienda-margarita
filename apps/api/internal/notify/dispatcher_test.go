package notify

import (
	"context"
	"testing"

	"tiendas-multiples/api/internal/domain"
)

func TestChannelDispatcherAndDisabledFCM(t *testing.T) {
	tg := NewTelegramNotifier("", "")
	fcm := NewFCMNotifier("", "", "", nil)
	if fcm.Enabled() {
		t.Fatal("expected FCM to be disabled without credentials")
	}

	for _, ch := range []string{"telegram", "push", "both"} {
		d := NewChannelDispatcher(tg, fcm, func(_ context.Context) (string, error) {
			return ch, nil
		})
		// Must not panic when notifiers are disabled.
		d.NotifyNewOrder(domain.Order{OrderNumber: "ORD-1", Status: domain.OrderStatusFairPendingReview})
		d.NotifyReceiptUploaded(domain.Order{OrderNumber: "ORD-1"})
		d.NotifyNewReviews("ORD-1", "María G.", []domain.Review{{ID: "rev-1", Rating: 5, Comment: "Excelente"}})
	}
}

