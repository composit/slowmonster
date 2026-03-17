package auth //nolint:testpackage // tests need access to unexported hashPassword method and userInsertStmt

import (
	"bytes"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

type hashPasswordTestCase struct {
	name          string
	password      string
	expectedError bool
}

func hashPasswordTestCases() []hashPasswordTestCase {
	return []hashPasswordTestCase{
		{
			name:          "valid password",
			password:      "***REMOVED***word123",
			expectedError: false,
		},
		{
			name:          "empty password",
			password:      "",
			expectedError: false, // bcrypt accepts empty passwords
		},
		{
			name:          "very long password",
			password:      string(make([]byte, 72)),
			expectedError: false,
		},
		{
			name:          "special characters",
			password:      "p@$$w0rd!#$%^&*()",
			expectedError: false,
		},
		{ //nolint:gosec // G101 false positive on unicode test data
			name:          "unicode input",
			password:      "\u043f\u0430\u0440\u043e\u043b\u044c\u5bc6\u7801\U0001f510",
			expectedError: false,
		},
		{
			name:          "password with spaces",
			password:      "this is a password",
			expectedError: false,
		},
		{
			name:          "password too long for bcrypt",
			password:      string(make([]byte, 73)), // bcrypt has a 72 byte limit
			expectedError: true,
		},
	}
}

func TestUserHashPassword(t *testing.T) {
	t.Parallel()

	for _, tt := range hashPasswordTestCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			user := &User{
				Username: "testuser",
				Password: tt.password,
			}

			err := user.hashPassword()

			if tt.expectedError && err == nil {
				t.Error("Expected error but got none")
			}

			if !tt.expectedError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}

			if !tt.expectedError {
				assertHashValid(t, user, tt.password)
			}
		})
	}
}

func assertHashValid(t *testing.T, user *User, password string) {
	t.Helper()

	// Verify hash was created
	if len(user.HashedPassword) == 0 {
		t.Error("Expected non-empty hashed password")
	}

	// Verify hash is valid
	if compareErr := bcrypt.CompareHashAndPassword(user.HashedPassword, []byte(password)); compareErr != nil {
		t.Errorf("Failed to verify hashed password: %v", compareErr)
	}

	// Verify original password is still there
	if user.Password != password {
		t.Error("Original password should not be modified")
	}
}

func TestUserStruct(t *testing.T) {
	t.Parallel()

	// Test User struct fields
	user := User{
		ID:             123,
		Username:       "testuser",
		Password:       "plaintext",
		HashedPassword: []byte("$2a$10$..."),
	}

	if user.ID != 123 {
		t.Errorf("Expected ID 123, got %d", user.ID)
	}

	if user.Username != "testuser" {
		t.Errorf("Expected username 'testuser', got %s", user.Username)
	}

	if user.Password != "plaintext" {
		t.Errorf("Expected password 'plaintext', got %s", user.Password)
	}

	if string(user.HashedPassword) != "$2a$10$..." {
		t.Errorf("Expected hashed password '$2a$10$...', got %s", string(user.HashedPassword))
	}
}

func TestHashPasswordIdempotency(t *testing.T) {
	t.Parallel()

	// Test that calling hashPassword multiple times creates different hashes
	user := &User{
		Username: "testuser",
		Password: "***REMOVED***word",
	}

	// First hash
	err := user.hashPassword()
	if err != nil {
		t.Fatalf("First hash failed: %v", err)
	}

	firstHash := make([]byte, len(user.HashedPassword))
	copy(firstHash, user.HashedPassword)

	// Second hash
	err = user.hashPassword()
	if err != nil {
		t.Fatalf("Second hash failed: %v", err)
	}

	// Hashes should be different (bcrypt uses random salt)
	if bytes.Equal(firstHash, user.HashedPassword) {
		t.Error("Expected different hashes for same password")
	}

	// Both should still verify correctly
	if firstErr := bcrypt.CompareHashAndPassword(firstHash, []byte(user.Password)); firstErr != nil {
		t.Errorf("First hash verification failed: %v", firstErr)
	}

	if secondErr := bcrypt.CompareHashAndPassword(user.HashedPassword, []byte(user.Password)); secondErr != nil {
		t.Errorf("Second hash verification failed: %v", secondErr)
	}
}

func TestHashPasswordDoesNotModifyOriginal(t *testing.T) {
	t.Parallel()

	originalPassword := "mySecretPassword123!"
	user := &User{
		Username: "testuser",
		Password: originalPassword,
	}

	err := user.hashPassword()
	if err != nil {
		t.Fatalf("Hash password failed: %v", err)
	}

	// Original password should remain unchanged
	if user.Password != originalPassword {
		t.Errorf("Password was modified: expected %s, got %s", originalPassword, user.Password)
	}
}

func TestUserInsertStatement(t *testing.T) {
	t.Parallel()

	// Test that the SQL statement is valid syntax
	expectedStmt := `INSERT INTO users (username, hashed_password)
	VALUES (:username, :hashed_password)
	RETURNING id`

	if userInsertStmt != expectedStmt {
		t.Errorf("Unexpected insert statement:\nGot: %s\nWant: %s", userInsertStmt, expectedStmt)
	}
}

// Note: GetUserByUsername and CreateUser require database connection,
// so they would need integration tests with a test database or mocking.
