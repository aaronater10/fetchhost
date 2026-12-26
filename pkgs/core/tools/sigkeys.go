package tools

// DBPublicKeys are the ed25519 public keys (base64) that may sign the DB
// manifest. A manifest signed by any one of them is accepted.
//
// For now this holds only a throwaway development test key. The real DB key
// replaces it before the first release.
var DBPublicKeys = []string{
	"COF3g7LESmyokFPIqNxXC1vu+ScFRtucenjg4E5PUPs=", // development test key
}
