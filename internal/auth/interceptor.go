// Package auth provides authentication and authorization middleware for gRPC.
package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/clitokens"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)

var (
	// ErrDecodePEM is returned when the PEM block cannot be decoded.
	ErrDecodePEM = errors.New("failed to decode PEM block")
	// ErrNotECDSA is returned when the public key is not ECDSA.
	ErrNotECDSA = errors.New("public key is not ECDSA")
	// ErrInvalidToken is returned when the token is not valid.
	ErrInvalidToken = errors.New("invalid token")
	// ErrTokenProcessing is returned when the token claims cannot be read.
	ErrTokenProcessing = errors.New("failed to process token")
	// ErrMissingUserID is returned when the token does not contain a user ID.
	ErrMissingUserID = errors.New("missing user ID in token")
)

// bumpLastUsedTimeout bounds the background update of a CLI token's last_used_at.
const bumpLastUsedTimeout = 2 * time.Second

//nolint:gochecknoglobals // noAuth defines routes that skip authentication, needed at package level
var noAuth = []string{
	"/api.SessionServ/Create",
	"/api.UserServ/CreateUser",
	"/api.VersionServ/GetVersion",
	"/grpc.health.v1.Health/Check",
}

// Interceptor holds configuration for gRPC authentication middleware.
type Interceptor struct {
	PublicKeyFile string
}

func requestIDFromMetadata(ctx context.Context) string {
	if meta, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := meta[keys.RequestIDMetadataKey]; len(vals) == 1 {
			return vals[0]
		}
	}

	return keys.GenerateRequestID()
}

// Unary is the unary middleware that checks authentication.
func (i *Interceptor) Unary(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	reqID := requestIDFromMetadata(ctx)
	ctx = context.WithValue(ctx, keys.RequestID{}, reqID)

	slog.InfoContext(ctx, "request started", "method", info.FullMethod)

	if isAuthRoute(info.FullMethod) {
		var err error

		ctx, err = i.authenticate(ctx)
		if err != nil {
			slog.WarnContext(ctx, "authentication failed", "method", info.FullMethod, "error", err)

			return nil, err
		}
	}

	resp, err := handler(ctx, req)
	if err != nil {
		slog.ErrorContext(ctx, "request failed", "method", info.FullMethod, "error", err)
	} else {
		slog.InfoContext(ctx, "request completed", "method", info.FullMethod)
	}

	return resp, err
}

// Stream is the stream middleware that checks authentication.
func (i *Interceptor) Stream(
	srv any,
	ss grpc.ServerStream,
	info *grpc.StreamServerInfo,
	handler grpc.StreamHandler,
) error {
	reqID := requestIDFromMetadata(ss.Context())
	ctx := context.WithValue(ss.Context(), keys.RequestID{}, reqID)

	slog.InfoContext(ctx, "stream started", "method", info.FullMethod)

	if isAuthRoute(info.FullMethod) {
		aCtx, err := i.authenticate(ctx)
		if err != nil {
			slog.WarnContext(ctx, "authentication failed", "method", info.FullMethod, "error", err)

			return err
		}

		ctx = aCtx
	}

	wrappedStream := &serverStreamWrapper{
		ServerStream: ss,
		ctx:          ctx,
	}

	err := handler(srv, wrappedStream)
	if err != nil {
		slog.ErrorContext(ctx, "stream failed", "method", info.FullMethod, "error", err)
	} else {
		slog.InfoContext(ctx, "stream completed", "method", info.FullMethod)
	}

	return err
}

func (i *Interceptor) parsePublicKey() (*ecdsa.PublicKey, error) {
	pemData, err := os.ReadFile(i.PublicKeyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read public key file: %w", err)
	}

	blockPub, _ := pem.Decode(pemData)
	if blockPub == nil {
		return nil, ErrDecodePEM
	}

	genericPublicKey, err := x509.ParsePKIXPublicKey(blockPub.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse the public key: %w", err)
	}

	publicKey, ok := genericPublicKey.(*ecdsa.PublicKey)
	if !ok {
		return nil, ErrNotECDSA
	}

	return publicKey, nil
}

func (i *Interceptor) authenticate(ctx context.Context) (context.Context, error) {
	meta, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ctx, status.Errorf(codes.Unauthenticated, "missing context metadata")
	}

	if len(meta["token"]) != 1 {
		return ctx, status.Errorf(codes.Unauthenticated, "invalid token")
	}

	raw := meta["token"][0]

	if strings.HasPrefix(raw, clitokens.TokenPrefix) {
		return i.authenticateOpaque(ctx, raw)
	}

	return i.authenticateJWT(ctx, raw)
}

func (i *Interceptor) authenticateJWT(ctx context.Context, raw string) (context.Context, error) {
	token, err := jwt.Parse(raw, func(token *jwt.Token) (any, error) {
		if _, isECDSA := token.Method.(*jwt.SigningMethodECDSA); !isECDSA {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"]) //nolint:err113 // dynamic error based on token header
		}

		return i.parsePublicKey()
	})
	if err != nil {
		return ctx, fmt.Errorf("failed to parse token: %w", err)
	}

	if !token.Valid {
		return ctx, ErrInvalidToken
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return ctx, ErrTokenProcessing
	}

	idX, ok := claims["user_id"]
	if !ok {
		return ctx, ErrMissingUserID
	}

	idStr, ok := idX.(string)
	if !ok {
		return ctx, fmt.Errorf("error parsing user ID as string: %v", idX) //nolint:err113 // dynamic error based on claim value
	}

	uid, parseErr := uuid.Parse(idStr)
	if parseErr != nil {
		return ctx, fmt.Errorf("parsing user UUID: %w", parseErr)
	}

	return context.WithValue(ctx, keys.UserID{}, uid), nil
}

func (i *Interceptor) authenticateOpaque(ctx context.Context, raw string) (context.Context, error) {
	hash := clitokens.HashPlaintext(raw)

	tok, err := clitokens.LookupByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, clitokens.ErrTokenNotFound) || errors.Is(err, clitokens.ErrTokenRevoked) {
			return ctx, status.Errorf(codes.Unauthenticated, "invalid cli token")
		}

		return ctx, fmt.Errorf("clitokens lookup: %w", err)
	}

	go func() {
		// Derive from the request context to keep its values (e.g. request_id)
		// but drop cancellation, since the bump outlives the request.
		bumpCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), bumpLastUsedTimeout)
		defer cancel()

		if bumpErr := clitokens.AdvanceLastUsed(bumpCtx, tok.ID); bumpErr != nil {
			slog.WarnContext(bumpCtx, "advancing cli token last_used_at", "cli_token_id", tok.ID, "error", bumpErr)
		}
	}()

	ctx = context.WithValue(ctx, keys.UserID{}, tok.UserID)
	ctx = context.WithValue(ctx, keys.CLITokenID{}, tok.ID)

	return ctx, nil
}

func isAuthRoute(route string) bool {
	return !slices.Contains(noAuth, route)
}

type serverStreamWrapper struct {
	grpc.ServerStream

	ctx context.Context //nolint:containedctx // required to override ServerStream.Context()
}

func (w *serverStreamWrapper) Context() context.Context {
	return w.ctx
}
