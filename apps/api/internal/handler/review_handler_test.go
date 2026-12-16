package handler

import (
	"strings"
	"testing"
	"time"

	"tiendas-multiples/api/internal/repository"
)

func TestValidateSubmitReviewsInput(t *testing.T) {
	validStore := &repository.StoreReviewInput{Rating: 5, Comment: "Excelente atención"}

	if msg := validateSubmitReviewsInput(repository.SubmitReviewsInput{}); msg == "" {
		t.Fatal("expected error when neither store_review nor product_reviews is provided")
	}

	if msg := validateSubmitReviewsInput(repository.SubmitReviewsInput{
		AuthorDisplayName: "A",
		StoreReview:       validStore,
	}); msg == "" {
		t.Fatal("expected error for 1-char author_display_name")
	}

	if msg := validateSubmitReviewsInput(repository.SubmitReviewsInput{
		StoreReview: &repository.StoreReviewInput{Rating: 6},
	}); msg == "" {
		t.Fatal("expected error for rating > 5")
	}

	if msg := validateSubmitReviewsInput(repository.SubmitReviewsInput{
		StoreReview: &repository.StoreReviewInput{Rating: 4, Comment: strings.Repeat("a", 1001)},
	}); msg == "" {
		t.Fatal("expected error for comment > 1000 runes")
	}

	if msg := validateSubmitReviewsInput(repository.SubmitReviewsInput{
		AuthorDisplayName: "María G.",
		StoreReview:       validStore,
		ProductReviews: []repository.ProductReviewInput{
			{ProductID: "prod-1", Rating: 5, Comment: "Muy bueno"},
		},
	}); msg != "" {
		t.Fatalf("expected valid input, got error: %s", msg)
	}
}

func TestBuildReviewAndWhatsAppURLs(t *testing.T) {
	url := buildReviewURL("https://tienda.example.com/", "", "abc_123")
	if url != "https://tienda.example.com/resena/abc_123" {
		t.Fatalf("unexpected review URL: %s", url)
	}

	fallback := buildReviewURL("", "https://fallback.example.com", "abc_123")
	if fallback != "https://fallback.example.com/resena/abc_123" {
		t.Fatalf("unexpected fallback review URL: %s", fallback)
	}

	wa := buildWhatsAppReviewURL("+54 9 11 5555-7890", "María González", "Mi Tienda", url)
	if !strings.HasPrefix(wa, "https://wa.me/5491155557890?text=") {
		t.Fatalf("unexpected WhatsApp URL: %s", wa)
	}
}

func TestIPRateLimiter(t *testing.T) {
	limiter := newIPRateLimiter(2, time.Minute)
	base := time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)

	if !limiter.Allow("192.0.2.1", base) {
		t.Fatal("expected first attempt to be allowed")
	}
	if !limiter.Allow("192.0.2.1", base.Add(10*time.Second)) {
		t.Fatal("expected second attempt to be allowed")
	}
	if limiter.Allow("192.0.2.1", base.Add(20*time.Second)) {
		t.Fatal("expected third attempt within window to be blocked")
	}
	if !limiter.Allow("192.0.2.2", base.Add(20*time.Second)) {
		t.Fatal("expected different IP to be allowed")
	}
	if !limiter.Allow("192.0.2.1", base.Add(61*time.Second)) {
		t.Fatal("expected first IP to be allowed after window expires")
	}
}

