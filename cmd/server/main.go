// Package main provides the gRPC server for slowmonster.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"

	homedir "github.com/mitchellh/go-homedir"
	"github.com/spf13/viper"
	"google.golang.org/grpc"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/logging"
)

func main() {
	ctx := context.Background()

	slog.SetDefault(slog.New(logging.NewContextHandler(slog.NewTextHandler(os.Stdout, nil))))

	c, err := dbConfig(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "failed to build database configuration", "error", err)
		os.Exit(1)
	}

	if errDB := database.SetPool(ctx, c); errDB != nil {
		slog.ErrorContext(ctx, "failed to set database connection", "error", errDB)
		os.Exit(1)
	}

	if errServe := serve(ctx, viper.GetInt("listen_port"), viper.GetString("private_key_file")); errServe != nil {
		slog.ErrorContext(ctx, "failed to serve", "error", errServe)
		os.Exit(1)
	}
}

func serve(ctx context.Context, port int, keyFile string) error {
	lc := net.ListenConfig{}

	lis, err := lc.Listen(ctx, "tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return fmt.Errorf("error listening on port %d: %w", port, err)
	}

	s := api.Server{
		PrivateKeyFile: keyFile,
		Auth:           api.RealAuth{},
	}

	interceptor := &auth.Interceptor{
		PublicKeyFile: viper.GetString("public_key_file"),
	}

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(interceptor.Unary),
		grpc.StreamInterceptor(interceptor.Stream),
	)

	api.RegisterAmountServServer(grpcServer, &s)
	api.RegisterReportServServer(grpcServer, &s)
	api.RegisterSessionServServer(grpcServer, &s)
	api.RegisterTicketServServer(grpcServer, &s)
	api.RegisterTimeServServer(grpcServer, &s)
	api.RegisterUserServServer(grpcServer, &s)

	slog.InfoContext(ctx, "gRPC server ready for incoming connections", "address", lis.Addr().String())

	if errGRPC := grpcServer.Serve(lis); errGRPC != nil {
		return fmt.Errorf("error starting GRPC server: %w", errGRPC)
	}

	return nil
}

func dbConfig(ctx context.Context) (*database.Config, error) {
	if err := getConfig(ctx); err != nil {
		return &database.Config{}, err
	}

	return &database.Config{
		User:     viper.GetString("db_user"),
		Password: viper.GetString("db_password"),
		DBName:   viper.GetString("db_dbname"),
		Host:     viper.GetString("db_host"),
		Port:     viper.GetInt("db_port"),
		SSLMode:  viper.GetString("db_sslmode"),
		Schema:   viper.GetString("db_schema"),
	}, nil
}

func getConfig(ctx context.Context) error {
	home, err := homedir.Dir()
	if err != nil {
		return fmt.Errorf("failed to get home dir: %w", err)
	}

	viper.AddConfigPath(home)
	viper.AddConfigPath(".")
	viper.SetConfigName(".slowmosrv")
	viper.SetEnvPrefix("slowmosrv")
	viper.AutomaticEnv()

	// only use the config file if there was no error, otherwise, default to env vars
	if errRead := viper.ReadInConfig(); errRead == nil {
		slog.InfoContext(ctx, "using config file", "path", viper.ConfigFileUsed())
	}

	return nil
}
