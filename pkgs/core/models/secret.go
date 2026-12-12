package models

const secretMask = "***"

// Secret holds a password or passphrase. It always prints as "***".
// Copies share bytes, so Wipe clears them all.
type Secret struct {
	b []byte
}

// NewSecret wraps b. Do not reuse b after.
func NewSecret(b []byte) Secret {
	return Secret{b: b}
}

// Bytes returns the bytes (not a copy).
func (s Secret) Bytes() []byte { return s.b }

// Empty reports whether it is empty.
func (s Secret) Empty() bool { return len(s.b) == 0 }

// Wipe zeroes the bytes.
func (s *Secret) Wipe() {
	for i := range s.b {
		s.b[i] = 0
	}
	s.b = nil
}

func (s Secret) String() string   { return secretMask }
func (s Secret) GoString() string { return secretMask }

func (s Secret) MarshalJSON() ([]byte, error) {
	return []byte(`"` + secretMask + `"`), nil
}
