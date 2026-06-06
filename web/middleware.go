package web

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"
)

const cookieName = "slowmo_session"

func (h *handlers) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			target := "/login"

			if r.Method == http.MethodGet {
				if n := r.URL.RequestURI(); n != "" && n != "/" {
					target = "/login?next=" + url.QueryEscape(n)
				}
			}

			http.Redirect(w, r, target, http.StatusSeeOther)

			return
		}

		userID, err := h.validateToken(cookie.Value)
		if err != nil {
			slog.Warn("invalid session token", "error", err)
			h.clearSessionCookie(w)

			target := "/login"

			if r.Method == http.MethodGet {
				if n := r.URL.RequestURI(); n != "" && n != "/" {
					target = "/login?next=" + url.QueryEscape(n)
				}
			}

			http.Redirect(w, r, target, http.StatusSeeOther)

			return
		}

		user, err := auth.GetUserByID(r.Context(), userID)
		if err != nil {
			//nolint:gosec // G706: structured slog attributes are escaped by the handler, not interpolated into the message.
			slog.Error("loading user", "user_id", userID, "error", err)
			http.Error(w, "Something went wrong", http.StatusInternalServerError)

			return
		}

		loc := timezones.Load(user.Timezone)

		ctx := context.WithValue(r.Context(), keys.UserID{}, userID)
		ctx = context.WithValue(ctx, keys.RequestID{}, keys.GenerateRequestID())
		ctx = context.WithValue(ctx, keys.Timezone{}, loc)
		ctx = context.WithValue(ctx, keys.TimezoneIsSet{}, user.Timezone != nil)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *handlers) validateToken(tokenStr string) (uuid.UUID, error) {
	token, err := jwt.Parse(tokenStr, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodECDSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"]) //nolint:err113 // dynamic error
		}

		return h.publicKey, nil
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("parsing token: %w", err)
	}

	if !token.Valid {
		return uuid.Nil, errors.New("invalid token") //nolint:err113 // simple validation error
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return uuid.Nil, errors.New("failed to read token claims") //nolint:err113 // simple validation error
	}

	idStr, ok := claims["user_id"].(string)
	if !ok {
		return uuid.Nil, errors.New("missing user_id in token") //nolint:err113 // simple validation error
	}

	uid, err := uuid.Parse(idStr)
	if err != nil {
		return uuid.Nil, fmt.Errorf("parsing user UUID: %w", err)
	}

	return uid, nil
}

func parsePublicKey(filename string) (*ecdsa.PublicKey, error) {
	pemData, err := os.ReadFile(filename) //nolint:gosec // G304: public key path comes from trusted server config.
	if err != nil {
		return nil, fmt.Errorf("reading public key: %w", err)
	}

	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, errors.New("failed to decode PEM block") //nolint:err113 // simple error
	}

	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parsing public key: %w", err)
	}

	ecKey, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("public key is not ECDSA") //nolint:err113 // simple error
	}

	return ecKey, nil
}

func (h *handlers) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookiesSecure,
	})
}

func (h *handlers) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookiesSecure,
		MaxAge:   -1,
	})
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		//nolint:gosec // G706: structured slog attributes are escaped by the handler, not interpolated into the message.
		slog.Info("http request", "method", r.Method, "path", r.URL.Path)
		next.ServeHTTP(w, r)
	})
}
