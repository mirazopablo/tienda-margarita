package notify

import (
	"context"
	"log"
	"time"

	"tiendas-multiples/api/internal/domain"
)

// DailyReminderClaimer atomically checks and claims today's reminder slot in store local time.
type DailyReminderClaimer func(ctx context.Context, minLocalHour int) (*domain.CurrentAccountReminderSummary, bool, error)

// StartCurrentAccountReminderWorker runs a lightweight background loop that checks periodically
// whether the store's daily current-account reminder summary should be dispatched.
func StartCurrentAccountReminderWorker(
	ctx context.Context,
	claimer DailyReminderClaimer,
	notifier CurrentAccountNotifier,
	minLocalHour int,
	checkInterval time.Duration,
) {
	if claimer == nil || notifier == nil {
		return
	}
	if checkInterval <= 0 {
		checkInterval = 15 * time.Minute
	}

	runOnce := func() {
		checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()

		summary, shouldSend, err := claimer(checkCtx, minLocalHour)
		if err != nil {
			log.Printf("current account reminder check error: %v", err)
			return
		}
		if shouldSend && summary != nil {
			notifier.NotifyCurrentAccountReminders(*summary)
		}
	}

	go func() {
		// Short initial delay so server startup completes cleanly before checking.
		initialTimer := time.NewTimer(15 * time.Second)
		defer initialTimer.Stop()

		select {
		case <-ctx.Done():
			return
		case <-initialTimer.C:
			runOnce()
		}

		ticker := time.NewTicker(checkInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runOnce()
			}
		}
	}()
}

