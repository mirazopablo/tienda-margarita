package notify

import (
	"context"
	"time"

	"tiendas-multiples/api/internal/domain"
)

// OrderNotifier abstracts order lifecycle notifications across channels (Telegram, FCM Push).
type OrderNotifier interface {
	NotifyNewOrder(order domain.Order)
	NotifyReceiptUploaded(order domain.Order)
}

// ReviewNotifier abstracts verified review notifications across channels (Telegram, FCM Push).
type ReviewNotifier interface {
	NotifyNewReviews(orderNumber, authorName string, reviews []domain.Review)
}

// CurrentAccountNotifier abstracts daily reminder alerts for current account installments.
type CurrentAccountNotifier interface {
	NotifyCurrentAccountReminders(summary domain.CurrentAccountReminderSummary)
}

// ChannelProvider resolves the configured notification_channel ('telegram', 'push', or 'both').
type ChannelProvider func(ctx context.Context) (string, error)

// ChannelDispatcher routes notifications based on the store's configured notification_channel.
type ChannelDispatcher struct {
	telegram        *TelegramNotifier
	fcm             *FCMNotifier
	channelProvider ChannelProvider
}

func NewChannelDispatcher(
	telegram *TelegramNotifier,
	fcm *FCMNotifier,
	channelProvider ChannelProvider,
) *ChannelDispatcher {
	return &ChannelDispatcher{
		telegram:        telegram,
		fcm:             fcm,
		channelProvider: channelProvider,
	}
}

func (d *ChannelDispatcher) NotifyNewOrder(order domain.Order) {
	ch := d.resolveChannel()
	if (ch == "telegram" || ch == "both") && d.telegram != nil {
		d.telegram.NotifyNewOrder(order)
	}
	if (ch == "push" || ch == "both") && d.fcm != nil {
		d.fcm.NotifyNewOrder(order)
	}
}

func (d *ChannelDispatcher) NotifyReceiptUploaded(order domain.Order) {
	ch := d.resolveChannel()
	if (ch == "telegram" || ch == "both") && d.telegram != nil {
		d.telegram.NotifyReceiptUploaded(order)
	}
	if (ch == "push" || ch == "both") && d.fcm != nil {
		d.fcm.NotifyReceiptUploaded(order)
	}
}

func (d *ChannelDispatcher) NotifyNewReviews(orderNumber, authorName string, reviews []domain.Review) {
	if len(reviews) == 0 {
		return
	}
	ch := d.resolveChannel()
	if (ch == "telegram" || ch == "both") && d.telegram != nil {
		d.telegram.NotifyNewReviews(orderNumber, authorName, reviews)
	}
	if (ch == "push" || ch == "both") && d.fcm != nil {
		d.fcm.NotifyNewReviews(orderNumber, authorName, reviews)
	}
}

func (d *ChannelDispatcher) NotifyCurrentAccountReminders(summary domain.CurrentAccountReminderSummary) {
	if summary.OverdueCount == 0 && summary.DueTodayCount == 0 && summary.DueTomorrowCount == 0 {
		return
	}
	ch := d.resolveChannel()
	if (ch == "telegram" || ch == "both") && d.telegram != nil {
		d.telegram.NotifyCurrentAccountReminders(summary)
	}
	if (ch == "push" || ch == "both") && d.fcm != nil {
		d.fcm.NotifyCurrentAccountReminders(summary)
	}
}

func (d *ChannelDispatcher) resolveChannel() string {
	if d.channelProvider == nil {
		return "telegram"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	ch, err := d.channelProvider(ctx)
	if err != nil || ch == "" {
		return "telegram"
	}
	return ch
}

