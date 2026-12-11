// Package platformaccess carries the platform-console access block shared by
// every /platform/* payload. It is a transport projection only.
//
// The provisional operator model is an email allowlist (ADR-004): every actor
// that reaches a platform handler is a platform administrator. The grants below
// therefore report the capabilities the payload's own endpoints actually
// enforce — never an unapproved role matrix. A read-only surface sets the
// write grants to false so the console disables an action instead of guessing.
// Authoritative authorization stays with httpauth.PlatformPolicy.
package platformaccess

// RolePlatformAdmin is the only platform role the provisional allowlist can
// produce. A separate support role needs the G1 role model.
const RolePlatformAdmin = "platform_admin"

// Grants mirrors the web PlatformAccessVM grant keys one-to-one so the client
// never has to translate a second vocabulary.
type Grants struct {
	TenantLifecycle  bool `json:"tenantLifecycle"`
	PlanPublish      bool `json:"planPublish"`
	WhiteLabelBuild  bool `json:"whiteLabelBuild"`
	ProviderVerify   bool `json:"providerVerify"`
	SupportCaseWrite bool `json:"supportCaseWrite"`
	SupportApproval  bool `json:"supportApproval"`
}

// Access is the platform role plus its effective grants.
type Access struct {
	Role   string `json:"role"`
	Grants Grants `json:"grants"`
}

// Operator builds the access block for an allowlisted platform operator.
func Operator(grants Grants) Access {
	return Access{Role: RolePlatformAdmin, Grants: grants}
}
