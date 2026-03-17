package auth

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestUserHashPassword(t *testing.T) {
	tests := []struct {
		name          string
		password      string
		expectedError bool
	}{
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
			password:      string(make([]byte, 100)),
			expectedError: false,
		},
		{
			name:          "special characters",
			password:      "p@$$w0rd!#$%^&*()",
			expectedError: false,
		},
		{
			name:          "unicode password",
			password:      "пароль密码🔐",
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
			expectedError: false,                    // bcrypt will truncate, not error
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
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
				// Verify hash was created
				if len(user.HashedPassword) == 0 {
					t.Error("Expected non-empty hashed password")
				}

				// Verify hash is valid
				err := bcrypt.CompareHashAndPassword(user.HashedPassword, []byte(tt.password))
				if err != nil {
					t.Errorf("Failed to verify hashed password: %v", err)
				}

				// Verify original password is still there
				if user.Password != tt.password {
					t.Error("Original password should not be modified")
				}
			}
		})
	}
}

func TestUserStruct(t *testing.T) {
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
	if string(firstHash) == string(user.HashedPassword) {
		t.Error("Expected different hashes for same password")
	}

	// Both should still verify correctly
	if err := bcrypt.CompareHashAndPassword(firstHash, []byte(user.Password)); err != nil {
		t.Errorf("First hash verification failed: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword(user.HashedPassword, []byte(user.Password)); err != nil {
		t.Errorf("Second hash verification failed: %v", err)
	}
}

func TestHashPasswordDoesNotModifyOriginal(t *testing.T) {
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
