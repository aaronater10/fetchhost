package tools

// AppPublicKeys are the ed25519 public keys (base64) that may sign app
// releases (SHA256SUMS). A release is accepted when any one of them verifies.
//
// For now this holds only a throwaway development test key. The real app key
// replaces it before the first release.
var AppPublicKeys = []string{
	"z88msmtVzNWhOzPGSOFNyd1h57G4qeGeGeWbPwWwq0E=", // development test key
}
