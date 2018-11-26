package auth

import (
	"context"
	"fmt"
	"log"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
)

//UnaryInterceptor is the unary middleware that checks authentication
func UnaryInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	fmt.Printf("###### req: %#v\n", req)
	fmt.Printf("###### info: %#v\n", info)
	fmt.Printf("###### handler: %#v\n", handler)
	if info.FullMethod != "/api.SessionServ/Create" {
		if err := authenticate(ctx); err != nil {
			return nil, err
		}
	}

	return handler(ctx, req)
}

//StreamInterceptor is the stream middleware that checks authentication
func StreamInterceptor(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	//TODO how secure is this? is the info.FullMethod actually
	//used for routing, or can it be specified by the client?
	if info.FullMethod != "/api.SessionServ/Create" {
		if err := authenticate(ss.Context()); err != nil {
			return err
		}
	}

	return handler(srv, ss)
}

func authenticate(ctx context.Context) error {
	fmt.Printf("###### ctx: %#v\n", ctx)
	meta, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return grpc.Errorf(codes.Unauthenticated, "missing context metadata")
	}

	log.Printf("###### token: %s", meta["token"])

	if len(meta["token"]) != 1 {
		return grpc.Errorf(codes.Unauthenticated, "invalid token")
	}

	if meta["token"][0] != "valid-token" {
		return grpc.Errorf(codes.Unauthenticated, "invalid token")
	}

	return nil

}
