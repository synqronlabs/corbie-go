package admin

import (
	"context"

	"github.com/google/uuid"

	"github.com/synqronlabs/corbie-go/v2/admin/api"
)

// WebhookEventTypes is the list of notification event types a webhook
// subscription delivers. It is an alias for [api.WebhookEventTypes].
type WebhookEventTypes = api.WebhookEventTypes

// CreateSubscription is an alias for [WebhookSubscriptionsService.Create].
func (s *WebhookSubscriptionsService) CreateSubscription(ctx context.Context, listenerID uuid.UUID, request CreateWebhookSubscriptionRequest) (*WebhookSubscription, error) {
	return s.Create(ctx, listenerID, request)
}

// GetSubscription is an alias for [WebhookSubscriptionsService.Get].
func (s *WebhookSubscriptionsService) GetSubscription(ctx context.Context, listenerID, subscriptionID uuid.UUID) (*WebhookSubscription, error) {
	return s.Get(ctx, listenerID, subscriptionID)
}

// ReplaceSubscription is an alias for [WebhookSubscriptionsService.Replace].
func (s *WebhookSubscriptionsService) ReplaceSubscription(ctx context.Context, listenerID, subscriptionID uuid.UUID, request ReplaceWebhookSubscriptionRequest) (*WebhookSubscription, error) {
	return s.Replace(ctx, listenerID, subscriptionID, request)
}

// DeleteSubscription is an alias for [WebhookSubscriptionsService.Delete].
func (s *WebhookSubscriptionsService) DeleteSubscription(ctx context.Context, listenerID, subscriptionID uuid.UUID) error {
	return s.Delete(ctx, listenerID, subscriptionID)
}
