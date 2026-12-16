package main

import "testing"

func TestMethodName(t *testing.T) {
	tests := []struct {
		operation string
		service   serviceDef
		want      string
	}{
		{operation: "ListMembers", service: tagServices["Members"], want: "List"},
		{operation: "ListAPITokens", service: tagServices["API tokens"], want: "List"},
		{operation: "CreateAPIToken", service: tagServices["API tokens"], want: "Create"},
		{operation: "RevokeAPIToken", service: tagServices["API tokens"], want: "Revoke"},
		{operation: "ListConnectedApps", service: tagServices["Connected apps"], want: "List"},
		{operation: "ListListenerCredentials", service: tagServices["Listener credentials"], want: "List"},
		{operation: "CreateListenerCredential", service: tagServices["Listener credentials"], want: "CreateCredential"},
		{operation: "ListRecipientSetMembers", service: tagServices["Recipient Sets"], want: "ListMembers"},
		{operation: "BatchAddRecipientSetMembers", service: tagServices["Recipient Sets"], want: "BatchAddMembers"},
		{operation: "GetAutoReplyTemplateContent", service: tagServices["Auto-reply Templates"], want: "GetContent"},
		{operation: "SetAutoReplyTemplateActive", service: tagServices["Auto-reply Templates"], want: "SetActive"},
		{operation: "GetWebhookEndpointByRef", service: tagServices["Webhook Endpoints"], want: "GetByRef"},
		{operation: "RotateWebhookEndpointSecret", service: tagServices["Webhook Endpoints"], want: "RotateSecret"},
		{operation: "ListWebhookSubscriptions", service: tagServices["Webhook Subscriptions"], want: "List"},
		{operation: "CreateWebhookSubscription", service: tagServices["Webhook Subscriptions"], want: "Create"},
		{operation: "GetWebhookSubscription", service: tagServices["Webhook Subscriptions"], want: "Get"},
		{operation: "ReplaceWebhookSubscription", service: tagServices["Webhook Subscriptions"], want: "Replace"},
		{operation: "DeleteWebhookSubscription", service: tagServices["Webhook Subscriptions"], want: "Delete"},
		{operation: "GetTenantMTARateLimitOverride", service: tagServices["MTA Rate Limits"], want: "GetOverride"},
		{operation: "GetListenerMTARateLimitOverride", service: tagServices["MTA Rate Limits"], want: "GetListenerOverride"},
		{operation: "GetTenantQuotas", service: tagServices["Quotas"], want: "Get"},
		{operation: "SearchTenantResources", service: tagServices["Resource Search"], want: "Search"},
		{operation: "ListTenantDedicatedIPPools", service: dedicatedIPPoolsService, want: "List"},
		{operation: "ListAuditLog", service: tagServices["Audit Log"], want: "List"},
		{operation: "ListInboundRoutingOutcomes", service: tagServices["Audit Log"], want: "ListInboundRoutingOutcomes"},
		{operation: "GetMailAnalyticsActivityHeatmap", service: tagServices["Mail Analytics"], want: "GetActivityHeatmap"},
	}
	for _, tt := range tests {
		t.Run(tt.operation, func(t *testing.T) {
			if got := methodName(tt.operation, tt.service); got != tt.want {
				t.Errorf("methodName(%q) = %q, want %q", tt.operation, got, tt.want)
			}
		})
	}
}

func TestPageMethodName(t *testing.T) {
	tests := map[string]string{
		"List":                       "Pages",
		"Search":                     "Pages",
		"ListMembers":                "MemberPages",
		"ListDeliveries":             "DeliveryPages",
		"ListListenerGrants":         "ListenerGrantPages",
		"ListInboundRoutingOutcomes": "InboundRoutingOutcomePages",
		"ListDedicatedIPPools":       "DedicatedIPPoolPages",
	}
	for input, want := range tests {
		if got := pageMethodName(input); got != want {
			t.Errorf("pageMethodName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestPascalFromSnake(t *testing.T) {
	tests := map[string]string{
		"api_key_id":       "APIKeyID",
		"idp_id":           "IDPID",
		"email_address":    "EmailAddress",
		"created_from":     "CreatedFrom",
		"recipient_domain": "RecipientDomain",
	}
	for input, want := range tests {
		if got := pascalFromSnake(input); got != want {
			t.Errorf("pascalFromSnake(%q) = %q, want %q", input, got, want)
		}
	}
}
