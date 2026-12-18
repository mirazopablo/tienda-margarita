package notify

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"tiendas-multiples/api/internal/domain"
	"tiendas-multiples/api/internal/repository"
)

const (
	fcmOAuthTokenURL = "https://oauth2.googleapis.com/token"
	fcmScope         = "https://www.googleapis.com/auth/firebase.messaging"
)

// FCMNotifier sends push notifications via Firebase Cloud Messaging HTTP v1 API.
type FCMNotifier struct {
	projectID   string
	clientEmail string
	privateKey  *rsa.PrivateKey
	tokenRepo   *repository.PushTokenRepository
	client      *http.Client

	mu          sync.Mutex
	cachedToken string
	tokenExpiry time.Time
}

// NewFCMNotifier creates an FCMNotifier. If credentials are incomplete or invalid, it stays disabled.
func NewFCMNotifier(
	projectID, clientEmail, privateKeyPEM string,
	tokenRepo *repository.PushTokenRepository,
) *FCMNotifier {
	n := &FCMNotifier{
		projectID:   strings.TrimSpace(projectID),
		clientEmail: strings.TrimSpace(clientEmail),
		tokenRepo:   tokenRepo,
		client:      &http.Client{Timeout: 8 * time.Second},
	}
	if n.projectID == "" || n.clientEmail == "" || strings.TrimSpace(privateKeyPEM) == "" {
		return n
	}

	parsed, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(privateKeyPEM))
	if err != nil {
		log.Printf("FCM disabled: invalid private key: %v", err)
		return n
	}
	n.privateKey = parsed
	return n
}

func (n *FCMNotifier) Enabled() bool {
	return n.projectID != "" && n.clientEmail != "" && n.privateKey != nil && n.tokenRepo != nil
}

func (n *FCMNotifier) NotifyNewOrder(order domain.Order) {
	if !n.Enabled() {
		return
	}
	title := fmt.Sprintf("Nuevo pedido %s", order.OrderNumber)
	if order.Status == domain.OrderStatusFairPendingReview {
		title = fmt.Sprintf("Pedido en Modo Feria %s", order.OrderNumber)
	}
	body := fmt.Sprintf("%s • $%.2f", order.CustomerName, float64(order.TotalCents)/100.0)

	go n.broadcast(title, body, map[string]string{
		"event":        "order_created",
		"order_id":     order.ID,
		"order_number": order.OrderNumber,
		"status":       string(order.Status),
	})
}

func (n *FCMNotifier) NotifyReceiptUploaded(order domain.Order) {
	if !n.Enabled() {
		return
	}
	title := fmt.Sprintf("Comprobante recibido %s", order.OrderNumber)
	body := fmt.Sprintf("%s • $%.2f", order.CustomerName, float64(order.TotalCents)/100.0)

	go n.broadcast(title, body, map[string]string{
		"event":        "receipt_uploaded",
		"order_id":     order.ID,
		"order_number": order.OrderNumber,
		"status":       string(order.Status),
	})
}

func (n *FCMNotifier) NotifyNewReviews(orderNumber, authorName string, reviews []domain.Review) {
	if !n.Enabled() || len(reviews) == 0 {
		return
	}
	first := reviews[0]
	title := fmt.Sprintf("Nueva reseña %d★ (%s)", first.Rating, orderNumber)
	body := fmt.Sprintf("%s dejó %d reseña(s) verificada(s)", authorName, len(reviews))
	if comment := strings.TrimSpace(first.Comment); comment != "" {
		if len(comment) > 100 {
			comment = comment[:97] + "..."
		}
		body = fmt.Sprintf("%s: \"%s\"", authorName, comment)
	}

	go n.broadcast(title, body, map[string]string{
		"event":        "review_created",
		"order_number": orderNumber,
		"review_id":    first.ID,
	})
}

func (n *FCMNotifier) NotifyCurrentAccountReminders(summary domain.CurrentAccountReminderSummary) {
	if !n.Enabled() {
		return
	}
	if summary.OverdueCount == 0 && summary.DueTodayCount == 0 && summary.DueTomorrowCount == 0 {
		return
	}

	var parts []string
	if summary.OverdueCount > 0 {
		parts = append(parts, fmt.Sprintf("%d vencida(s) ($%.2f)", summary.OverdueCount, float64(summary.OverdueCents)/100.0))
	}
	if summary.DueTodayCount > 0 {
		parts = append(parts, fmt.Sprintf("%d hoy ($%.2f)", summary.DueTodayCount, float64(summary.DueTodayCents)/100.0))
	}
	if summary.DueTomorrowCount > 0 {
		parts = append(parts, fmt.Sprintf("%d mañana ($%.2f)", summary.DueTomorrowCount, float64(summary.DueTomorrowCents)/100.0))
	}

	title := "Cuentas corrientes: vencimientos"
	body := strings.Join(parts, " • ")

	go n.broadcast(title, body, map[string]string{
		"event":              "current_account_reminders",
		"reference_date":     summary.ReferenceDate,
		"overdue_count":      strconv.Itoa(summary.OverdueCount),
		"due_today_count":    strconv.Itoa(summary.DueTodayCount),
		"due_tomorrow_count": strconv.Itoa(summary.DueTomorrowCount),
	})
}

func (n *FCMNotifier) broadcast(title, body string, data map[string]string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	tokens, err := n.tokenRepo.ListAllActiveTokens(ctx)
	if err != nil {
		log.Printf("FCM list tokens error: %v", err)
		return
	}
	if len(tokens) == 0 {
		return
	}

	accessToken, err := n.getAccessToken(ctx)
	if err != nil {
		log.Printf("FCM oauth token error: %v", err)
		return
	}

	endpoint := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", n.projectID)
	for _, tok := range tokens {
		if err := n.sendToDevice(ctx, endpoint, accessToken, tok, title, body, data); err != nil {
			log.Printf("FCM send error: %v", err)
		}
	}
}

func (n *FCMNotifier) sendToDevice(
	ctx context.Context,
	endpoint, accessToken, deviceToken, title, body string,
	data map[string]string,
) error {
	payload := map[string]any{
		"message": map[string]any{
			"token": deviceToken,
			"notification": map[string]string{
				"title": title,
				"body":  body,
			},
			"data": data,
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	respBytes, _ := io.ReadAll(resp.Body)
	respStr := string(respBytes)
	if resp.StatusCode == http.StatusNotFound || strings.Contains(respStr, "UNREGISTERED") {
		_ = n.tokenRepo.DeleteTokenValue(ctx, deviceToken)
		return nil
	}
	return fmt.Errorf("fcm status %d: %s", resp.StatusCode, respStr)
}

func (n *FCMNotifier) getAccessToken(ctx context.Context) (string, error) {
	n.mu.Lock()
	if n.cachedToken != "" && time.Now().Add(60*time.Second).Before(n.tokenExpiry) {
		tok := n.cachedToken
		n.mu.Unlock()
		return tok, nil
	}
	n.mu.Unlock()

	now := time.Now()
	claims := jwt.MapClaims{
		"iss":   n.clientEmail,
		"scope": fcmScope,
		"aud":   fcmOAuthTokenURL,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	assertion, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(n.privateKey)
	if err != nil {
		return "", err
	}

	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fcmOAuthTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := n.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("oauth token status %d: %s", resp.StatusCode, string(b))
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", err
	}

	n.mu.Lock()
	n.cachedToken = tokenResp.AccessToken
	n.tokenExpiry = now.Add(time.Duration(tokenResp.ExpiresIn) * time.Second)
	n.mu.Unlock()

	return tokenResp.AccessToken, nil
}

