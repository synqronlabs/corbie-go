package admin_test

import (
	"testing"

	"github.com/synqronlabs/corbie-go/v2/admin"
	"github.com/synqronlabs/corbie-go/v2/admin/api"
)

func acceptAdminDomain(admin.Domain)                               {}
func acceptAPIDomain(api.Domain)                                   {}
func acceptAdminTenant(admin.Tenant)                               {}
func acceptAdminListener(admin.Listener)                           {}
func acceptAdminListenerCredential(admin.ListenerCredential)       {}
func acceptAdminAuditLog(admin.AuditLog)                           {}
func acceptAdminMailAnalyticsOverview(admin.MailAnalyticsOverview) {}
func acceptAdminScriptRevision(admin.ScriptRevision)               {}

func TestGeneratedAliases(t *testing.T) {
	acceptAPIDomain(admin.Domain{})
	acceptAdminDomain(api.Domain{})
	acceptAdminTenant(api.Tenant{})
	acceptAdminListener(api.Listener{})
	acceptAdminListenerCredential(api.ListenerCredential{})
	acceptAdminAuditLog(api.AuditLog{})
	acceptAdminMailAnalyticsOverview(api.MailAnalyticsOverview{})
	acceptAdminScriptRevision(api.ScriptRevision{})

	if admin.DomainStatusVerified != api.DomainStatusVerified {
		t.Errorf("DomainStatusVerified = %q, want %q", admin.DomainStatusVerified, api.DomainStatusVerified)
	}
	if admin.ConnectedAppInstallationStatusRevoked != api.ConnectedAppInstallationStatusRevoked {
		t.Errorf("ConnectedAppInstallationStatusRevoked = %q, want %q", admin.ConnectedAppInstallationStatusRevoked, api.ConnectedAppInstallationStatusRevoked)
	}
	if admin.ListenerTypeSubmission != api.ListenerTypeSubmission {
		t.Errorf("ListenerTypeSubmission = %q, want %q", admin.ListenerTypeSubmission, api.ListenerTypeSubmission)
	}
	if admin.ScriptRevisionStatusDraft != api.ScriptRevisionStatusDraft {
		t.Errorf("ScriptRevisionStatusDraft = %q, want %q", admin.ScriptRevisionStatusDraft, api.ScriptRevisionStatusDraft)
	}
	if admin.SuppressionReasonUnsubscribe != api.SuppressionReasonUnsubscribe {
		t.Errorf("SuppressionReasonUnsubscribe = %q, want %q", admin.SuppressionReasonUnsubscribe, api.SuppressionReasonUnsubscribe)
	}
}
