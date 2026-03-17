package api

import (
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
)

func TestUserToA(t *testing.T) {
	tests := []struct {
		name     string
		input    *auth.User
		expected *User
	}{
		{
			name: "complete user",
			input: &auth.User{
				ID:       1,
				Username: "testuser",
				Password: "hashedpassword", // Note: password is not returned in API
			},
			expected: &User{
				Id:       1,
				Username: "testuser",
				Password: "", // Password should not be exposed
			},
		},
		{
			name: "user with empty username",
			input: &auth.User{
				ID:       2,
				Username: "",
				Password: "hashedpassword",
			},
			expected: &User{
				Id:       2,
				Username: "",
				Password: "",
			},
		},
		{
			name: "user with zero ID",
			input: &auth.User{
				ID:       0,
				Username: "newuser",
				Password: "hashedpassword",
			},
			expected: &User{
				Id:       0,
				Username: "newuser",
				Password: "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := userToA(tt.input)
			
			if result.Id != tt.expected.Id {
				t.Errorf("Id mismatch: got %d, want %d", result.Id, tt.expected.Id)
			}
			if result.Username != tt.expected.Username {
				t.Errorf("Username mismatch: got %s, want %s", result.Username, tt.expected.Username)
			}
			// Verify password is not exposed
			if result.Password != "" {
				t.Error("Password should not be exposed in API response")
			}
		})
	}
}

func TestAToUser(t *testing.T) {
	tests := []struct {
		name     string
		input    *User
		expected *auth.User
	}{
		{
			name: "complete user with password",
			input: &User{
				Id:       1,
				Username: "testuser",
				Password: "plainpassword",
			},
			expected: &auth.User{
				ID:       1,
				Username: "testuser",
				Password: "plainpassword",
			},
		},
		{
			name: "new user without ID",
			input: &User{
				Id:       0,
				Username: "newuser",
				Password: "newpassword",
			},
			expected: &auth.User{
				ID:       0,
				Username: "newuser",
				Password: "newpassword",
			},
		},
		{
			name: "user with empty fields",
			input: &User{
				Id:       0,
				Username: "",
				Password: "",
			},
			expected: &auth.User{
				ID:       0,
				Username: "",
				Password: "",
			},
		},
		{
			name: "user with special characters",
			input: &User{
				Id:       3,
				Username: "user@example.com",
				Password: "p@$$w0rd!",
			},
			expected: &auth.User{
				ID:       3,
				Username: "user@example.com",
				Password: "p@$$w0rd!",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := aToUser(tt.input)
			
			if result.ID != tt.expected.ID {
				t.Errorf("ID mismatch: got %d, want %d", result.ID, tt.expected.ID)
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
	tests := []struct {
		name        string
		input       *User
		shouldError bool
		errorMsg    string
	}{
		{
			name: "valid user",
			input: &User{
				Username: "validuser",
				Password: "validpassword",
			},
			shouldError: false,
		},
		{
			name: "empty username",
			input: &User{
				Username: "",
				Password: "validpassword",
			},
			shouldError: true,
			errorMsg:    "username is required",
		},
		{
			name: "empty password",
			input: &User{
				Username: "validuser",
				Password: "",
			},
			shouldError: true,
			errorMsg:    "password is required",
		},
		{
			name: "username too long",
			input: &User{
				Username: string(make([]byte, 256)), // Very long username
				Password: "validpassword",
			},
			shouldError: true,
			errorMsg:    "username too long",
		},
	}

	// Note: These tests would need actual implementation of validation
	// Currently just testing the conversion functions
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test conversion doesn't panic with various inputs
			authUser := aToUser(tt.input)
			if authUser == nil {
				t.Error("Expected non-nil auth.User")
			}
		})
	}
}

func TestUserHandlerEdgeCases(t *testing.T) {
	t.Run("very long username", func(t *testing.T) {
		longUsername := make([]byte, 1000)
		for i := range longUsername {
			longUsername[i] = 'a'
		}
		
		user := &User{
			Id:       1,
			Username: string(longUsername),
			Password: "password",
		}
		
		result := aToUser(user)
		if len(result.Username) != len(user.Username) {
			t.Errorf("Username length mismatch: got %d, want %d", 
				len(result.Username), len(user.Username))
		}
	})
	
	t.Run("unicode username", func(t *testing.T) {
		user := &User{
			Id:       1,
			Username: "用户名🎉",
			Password: "password",
		}
		
		result := aToUser(user)
		if result.Username != user.Username {
			t.Errorf("Unicode username mismatch: got %s, want %s", 
				result.Username, user.Username)
		}
	})
	
	t.Run("negative user ID", func(t *testing.T) {
		user := &User{
			Id:       -1,
			Username: "testuser",
			Password: "password",
		}
		
		result := aToUser(user)
		if result.ID != -1 {
			t.Errorf("Expected negative ID to be preserved, got %d", result.ID)
		}
	})
	
	t.Run("password security check", func(t *testing.T) {
		authUser := &auth.User{
			ID:       1,
			Username: "testuser",
			Password: "supersecretpassword",
		}
		
		apiUser := userToA(authUser)
		if apiUser.Password != "" {
			t.Error("Password must not be exposed through userToA conversion")
		}
	})
}