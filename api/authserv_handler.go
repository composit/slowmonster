package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/clitokens"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)

func userIDFromCtx(ctx context.Context) (uuid.UUID, error) {
	id, ok := ctx.Value(keys.UserID{}).(uuid.UUID)
	if !ok {
		return uuid.Nil, status.Errorf(codes.Unauthenticated, "missing user id in context")
	}

	return id, nil
}

func cliTokenIDFromCtx(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(keys.CLITokenID{}).(uuid.UUID)

	return id, ok
}

// Whoami returns the authenticated user plus a summary of the
// authenticating token (if it was a CLI token).
func (s *Server) Whoami(ctx context.Context, _ *Empty) (*WhoamiResponse, error) {
	userID, err := userIDFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	user, err := auth.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("loading user: %w", err)
	}

	resp := &WhoamiResponse{Username: user.Username}

	if tokenID, ok := cliTokenIDFromCtx(ctx); ok {
		toks, listErr := clitokens.List(ctx, userID)
		if listErr != nil {
			return nil, fmt.Errorf("listing cli tokens: %w", listErr)
		}

		for i := range toks {
			if toks[i].ID != tokenID {
				continue
			}

			resp.CurrentTokenId = toks[i].ID.String()
			resp.CurrentTokenName = toks[i].Name
			resp.CurrentTokenCreatedAt = toks[i].CreatedAt.UnixNano()
			resp.CurrentTokenLastUsedAt = toks[i].LastUsedAt.UnixNano()

			break
		}
	}

	return resp, nil
}

// ListTokens returns all CLI tokens for the authenticated user,
// marking the one used for this request (if any).
func (s *Server) ListTokens(ctx context.Context, _ *Empty) (*ListTokensResponse, error) {
	userID, err := userIDFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	toks, err := clitokens.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listing cli tokens: %w", err)
	}

	currentID, hasCurrent := cliTokenIDFromCtx(ctx)

	out := make([]*Token, 0, len(toks))
	for i := range toks {
		out = append(out, &Token{
			Id:         toks[i].ID.String(),
			Name:       toks[i].Name,
			CreatedAt:  toks[i].CreatedAt.UnixNano(),
			LastUsedAt: toks[i].LastUsedAt.UnixNano(),
			Revoked:    toks[i].RevokedAt != nil,
			IsCurrent:  hasCurrent && toks[i].ID == currentID,
		})
	}

	return &ListTokensResponse{Tokens: out}, nil
}

// RevokeToken revokes the named or identified token. Exactly one of
// id/name must be set.
func (s *Server) RevokeToken(ctx context.Context, req *RevokeTokenRequest) (*Empty, error) {
	userID, err := userIDFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	idStr := req.GetId()
	name := req.GetName()

	switch {
	case idStr != "" && name != "":
		return nil, status.Errorf(codes.InvalidArgument, "specify id or name, not both")
	case idStr == "" && name == "":
		return nil, status.Errorf(codes.InvalidArgument, "id or name is required")
	case idStr != "":
		if err := revokeTokenByID(ctx, userID, idStr); err != nil {
			return nil, err
		}
	default:
		if err := revokeTokenByName(ctx, userID, name); err != nil {
			return nil, err
		}
	}

	return &Empty{}, nil
}

func revokeTokenByID(ctx context.Context, userID uuid.UUID, idStr string) error {
	id, err := uuid.Parse(idStr)
	if err != nil {
		return status.Errorf(codes.InvalidArgument, "bad token id: %s", err)
	}

	if err := clitokens.RevokeByID(ctx, userID, id); err != nil {
		if errors.Is(err, clitokens.ErrTokenNotFound) {
			return status.Errorf(codes.NotFound, "token not found")
		}

		return fmt.Errorf("revoking token by id: %w", err)
	}

	return nil
}

func revokeTokenByName(ctx context.Context, userID uuid.UUID, name string) error {
	if err := clitokens.RevokeByName(ctx, userID, name); err != nil {
		switch {
		case errors.Is(err, clitokens.ErrTokenNotFound):
			return status.Errorf(codes.NotFound, "token not found")
		case errors.Is(err, clitokens.ErrAmbiguousName):
			return status.Errorf(codes.FailedPrecondition, "multiple tokens share that name; specify by id")
		}

		return fmt.Errorf("revoking token by name: %w", err)
	}

	return nil
}

// RevokeCurrentToken revokes the token authenticating this request.
// Errors with FailedPrecondition if the request used a JWT (web cookie)
// rather than an opaque CLI token.
func (s *Server) RevokeCurrentToken(ctx context.Context, _ *Empty) (*Empty, error) {
	userID, err := userIDFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	tokenID, ok := cliTokenIDFromCtx(ctx)
	if !ok {
		return nil, status.Errorf(codes.FailedPrecondition, "current request did not use a CLI token")
	}

	if revErr := clitokens.RevokeByID(ctx, userID, tokenID); revErr != nil {
		if errors.Is(revErr, clitokens.ErrTokenNotFound) {
			return nil, status.Errorf(codes.NotFound, "token not found")
		}

		return nil, fmt.Errorf("revoking current token: %w", revErr)
	}

	return &Empty{}, nil
}
