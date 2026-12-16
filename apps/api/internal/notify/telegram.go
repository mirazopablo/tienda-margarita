package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"tiendas-multiples/api/internal/domain"
)

// TelegramNotifier sends async store alerts via Telegram Bot API.
type TelegramNotifier struct {
	botToken string
	chatID   string
	client   *http.Client
}

// NewTelegramNotifier creates a notifier. If token or chatID is empty, notifications are no-ops.
func NewTelegramNotifier(botToken, chatID string) *TelegramNotifier {
	return &TelegramNotifier{
		botToken: strings.TrimSpace(botToken),
		chatID:   strings.TrimSpace(chatID),
		client:   &http.Client{Timeout: 6 * time.Second},
	}
}

func (n *TelegramNotifier) Enabled() bool {
	return n.botToken != "" && n.chatID != ""
}

func (n *TelegramNotifier) NotifyNewOrder(order domain.Order) {
	if !n.Enabled() {
		return
	}

	var lines []string
	lines = append(lines, fmt.Sprintf("🛒 *Nuevo pedido %s*", order.OrderNumber))
	lines = append(lines, fmt.Sprintf("• Cliente: %s (%s)", order.CustomerName, order.CustomerPhone))
	lines = append(lines, fmt.Sprintf("• Entrega: %s", order.DeliveryType))
	lines = append(lines, fmt.Sprintf("• Total: $%.2f", float64(order.TotalCents)/100.0))
	for _, item := range order.Items {
		lines = append(lines, fmt.Sprintf("  - %dx %s", item.Quantity, item.ProductNameSnapshot))
	}
	if order.Status == domain.OrderStatusFairPendingReview {
		lines = append(lines, "Estado: pendiente de revisión (Modo Feria).")
	} else {
		lines = append(lines, "Estado: pendiente de transferencia.")
	}

	go n.send(strings.Join(lines, "\n"))
}

func (n *TelegramNotifier) NotifyReceiptUploaded(order domain.Order) {
	if !n.Enabled() {
		return
	}

	sender := order.TransferSenderName
	if sender == "" {
		sender = "No declarado"
	}

	text := fmt.Sprintf(
		"🧾 *Comprobante recibido: %s*\n• Cliente: %s\n• Titular transferencia: %s\n• Monto: $%.2f\nRevisar y confirmar en el backoffice.",
		order.OrderNumber,
		order.CustomerName,
		sender,
		float64(order.TotalCents)/100.0,
	)

	go n.send(text)
}

func (n *TelegramNotifier) NotifyNewReviews(orderNumber, authorName string, reviews []domain.Review) {
	if !n.Enabled() || len(reviews) == 0 {
		return
	}

	var lines []string
	lines = append(lines, fmt.Sprintf("⭐ *Nueva reseña verificada (%s)*", orderNumber))
	lines = append(lines, fmt.Sprintf("• Cliente: %s", authorName))
	for _, rev := range reviews {
		scope := "Tienda"
		if rev.ProductID != nil {
			if rev.ProductName != "" {
				scope = rev.ProductName
			} else {
				scope = "Producto"
			}
		}
		stars := strings.Repeat("★", rev.Rating) + strings.Repeat("☆", 5-rev.Rating)
		line := fmt.Sprintf("• %s: %s (%d/5)", scope, stars, rev.Rating)
		if comment := strings.TrimSpace(rev.Comment); comment != "" {
			if len(comment) > 160 {
				comment = comment[:157] + "..."
			}
			line += fmt.Sprintf("\n  \"%s\"", comment)
		}
		lines = append(lines, line)
	}

	go n.send(strings.Join(lines, "\n"))
}

func (n *TelegramNotifier) send(text string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	payload, err := json.Marshal(map[string]any{
		"chat_id":    n.chatID,
		"text":       text,
		"parse_mode": "Markdown",
	})
	if err != nil {
		return
	}

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", n.botToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		log.Printf("telegram notify error: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		log.Printf("telegram notify status: %d", resp.StatusCode)
	}
}

