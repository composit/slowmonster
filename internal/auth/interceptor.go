// Package auth provides authentication and authorization middleware for gRPC.
package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"log/slog"
	"os"
	"slices"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/pkg/errors"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)

//nolint:gochecknoglobals // noAuth defines routes that skip authentication, needed at package level
var noAuth = []string{"/api.SessionServ/Create", "/api.UserServ/CreateUser"}

const requestIDBytes = 8

// Interceptor holds configuration for gRPC authentication middleware.
type Interceptor struct {
	PublicKeyFile string
}

func generateRequestID() string {
	b := make([]byte, requestIDBytes)
	if _, err := rand.Read(b); err != nil {
		return "unknown"
	}

	return hex.EncodeToString(b)
}

// Unary is the unary middleware that checks authentication.
func (i *Interceptor) Unary(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	reqID := generateRequestID()
	ctx = context.WithValue(ctx, keys.RequestID{}, reqID)
	log := slog.With("request_id", reqID, "method", info.FullMethod)

	log.Info("request started")

	if isAuthRoute(info.FullMethod) {
		var err error

		ctx, err = i.authenticate(ctx)
		if err != nil {
			log.Warn("authentication failed", "error", err)

			return nil, err
		}
	}

	resp, err := handler(ctx, req)
	if err != nil {
		log.Error("request failed", "error", err)
	} else {
		log.Info("request completed")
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
	reqID := generateRequestID()
	ctx := context.WithValue(ss.Context(), keys.RequestID{}, reqID)
	log := slog.With("request_id", reqID, "method", info.FullMethod)

	log.Info("stream started")

	if isAuthRoute(info.FullMethod) {
		aCtx, err := i.authenticate(ctx)
		if err != nil {
			log.Warn("authentication failed", "error", err)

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
		log.Error("stream failed", "error", err)
	} else {
		log.Info("stream completed")
	}

	return err
}

func (i *Interceptor) parsePublicKey() (*ecdsa.PublicKey, error) {
	pemData, err := os.ReadFile(i.PublicKeyFile)
	if err != nil {
		return nil, errors.Wrap(err, "failed to read public key file")
	}

	blockPub, _ := pem.Decode(pemData)
	if blockPub == nil {
		return nil, errors.New("failed to decode PEM block")
	}

	genericPublicKey, err := x509.ParsePKIXPublicKey(blockPub.Bytes)
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse the public key")
	}

	publicKey, ok := genericPublicKey.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("public key is not ECDSA")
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

	token, err := jwt.Parse(meta["token"][0], func(token *jwt.Token) (any, error) {
		if _, isECDSA := token.Method.(*jwt.SigningMethodECDSA); !isECDSA {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"]) //nolint:err113 // dynamic error based on token header
		}

		return i.parsePublicKey()
	})
	if err != nil {
		return ctx, errors.Wrap(err, "failed to parse token")
	}

	if !token.Valid {
		return ctx, errors.New("invalid token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return ctx, errors.New("failed to process token")
	}

	idX, ok := claims["user_id"]
	if !ok {
		return ctx, errors.New("missing user ID in token")
	}

	idF, ok := idX.(float64)
	if !ok {
		return ctx, fmt.Errorf("error parsing user ID as a float64: %v", idX) //nolint:err113 // dynamic error based on claim value
	}

	return context.WithValue(ctx, keys.UserID{}, int64(idF)), nil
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
