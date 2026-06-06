package devicecodes

// Test hooks exposing unexported identifiers to the external test package.

func GenerateDeviceCode() (string, []byte, error) { //nolint:gocritic // unnamedResult: (plaintext, hash, error) result types are self-evident
	return generateDeviceCode()
}

func GenerateUserCode() (string, error) { return generateUserCode() }

// UserCodeAlphabet exposes the unexported user-code alphabet for tests.
const UserCodeAlphabet = userCodeAlphabet
