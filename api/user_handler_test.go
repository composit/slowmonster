package api //nolint:testpackage // tests need access to unexported conversion functions

import (
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
)

func TestUserToA(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    *auth.User
		expected *User
		name     string
	}{
		{
			name:     "complete user",
			input:    &auth.User{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Username: "testuser", Password: "hashedpassword"},
			expected: &User{Id: "00000000-0000-0000-0000-000000000001", Username: "testuser", Password: ""},
		},
		{
			name:     "user with empty username",
			input:    &auth.User{ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), Username: "", Password: "hashedpassword"},
			expected: &User{Id: "00000000-0000-0000-0000-000000000002", Username: "", Password: ""},
		},
		{
			name:     "user with nil ID",
			input:    &auth.User{ID: uuid.Nil, Username: "newuser", Password: "hashedpassword"},
			expected: &User{Id: uuid.Nil.String(), Username: "newuser", Password: ""},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := userToA(tt.input)

			if result.GetId() != tt.expected.GetId() {
				t.Errorf("Id mismatch: got %s, want %s", result.GetId(), tt.expected.GetId())
			}

			if result.GetUsername() != tt.expected.GetUsername() {
				t.Errorf("Username mismatch: got %s, want %s", result.GetUsername(), tt.expected.GetUsername())
			}

			// Verify password is not exposed
			if result.GetPassword() != "" {
				t.Error("Password should not be exposed in API response")
			}
		})
	}
}

func TestAToUser(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    *User
		expected *auth.User
		name     string
	}{
		{
			name:     "complete user with password",
			input:    &User{Id: "00000000-0000-0000-0000-000000000001", Username: "testuser", Password: "plainpassword"},
			expected: &auth.User{Username: "testuser", Password: "plainpassword"},
		},
		{
			name:     "new user without ID",
			input:    &User{Id: "", Username: "newuser", Password: "newpassword"},
			expected: &auth.User{Username: "newuser", Password: "newpassword"},
		},
		{
			name:     "user with empty fields",
			input:    &User{Id: "", Username: "", Password: ""},
			expected: &auth.User{Username: "", Password: ""},
		},
		{
			name:     "user with special characters",
			input:    &User{Id: "00000000-0000-0000-0000-000000000003", Username: "user@example.com", Password: "p@$$w0rd!"},
			expected: &auth.User{Username: "user@example.com", Password: "p@$$w0rd!"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := aToUser(tt.input)

			if result.ID != tt.expected.ID {
				t.Errorf("ID mismatch: got %s, want %s", result.ID, tt.expected.ID)
			}

			if result.Username != tt.expected.Username {
				t.Errorf("Username mismatch: got %s, want %s", result.Username, tt.expected.Username)
			}

			if result.Password != tt.expected.Password {
				t.Errorf("Password mismatch: got %s, want %s", result.Password, tt.expected.Password)
			}
		})
	}
}

func TestCreateUserValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input *User
		name  string
	}{
		{name: "valid user", input: &User{Username: "validuser", Password: "validpassword"}},
		{name: "empty username", input: &User{Username: "", Password: "validpassword"}},
		{name: "empty password", input: &User{Username: "validuser", Password: ""}},
		{name: "username too long", input: &User{Username: string(make([]byte, 256)), Password: "validpassword"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Test conversion doesn't panic with various inputs
			authUser := aToUser(tt.input)
			if authUser == nil {
				t.Error("Expected non-nil auth.User")
			}
		})
	}
}

func TestUserHandlerEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("very long username", func(t *testing.T) {
		t.Parallel()

		longUsername := make([]byte, 1000)
		for i := range longUsername {
			longUsername[i] = 'a'
		}

		user := &User{Id: "00000000-0000-0000-0000-000000000001", Username: string(longUsername), Password: "password"}

		result := aToUser(user)
		if len(result.Username) != len(user.GetUsername()) {
			t.Errorf("Username length mismatch: got %d, want %d",
				len(result.Username), len(user.GetUsername()))
		}
	})

	t.Run("unicode username", func(t *testing.T) {
		t.Parallel()

		user := &User{Id: "00000000-0000-0000-0000-000000000001", Username: "\u7528\u6237\u540d\U0001f389", Password: "password"}

		result := aToUser(user)
		if result.Username != user.GetUsername() {
			t.Errorf("Unicode username mismatch: got %s, want %s",
				result.Username, user.GetUsername())
		}
	})

	t.Run("empty user ID", func(t *testing.T) {
		t.Parallel()

		user := &User{Id: "", Username: "testuser", Password: "password"}

		result := aToUser(user)
		if result.ID != uuid.Nil {
			t.Errorf("Expected nil UUID ID, got %s", result.ID)
		}
	})

	t.Run("password security check", func(t *testing.T) {
		t.Parallel()

		authUser := &auth.User{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Username: "testuser", Password: "supersecretpassword"}

		apiUser := userToA(authUser)
		if apiUser.GetPassword() != "" {
			t.Error("Password must not be exposed through userToA conversion")
		}
	})
}
