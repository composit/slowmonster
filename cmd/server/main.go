// Package main provides the gRPC server for slowmonster.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"

	"github.com/spf13/viper"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/logging"
	"git.sr.ht/~mr_mattr/slowmonster/web"
)

// defaultHTTPPort is the default port for the HTTP web frontend.
const defaultHTTPPort = 8080

// configFileEnv is the environment variable used to set an explicit config file path.
const configFileEnv = "SLOWMOSRV_CONFIG_FILE"

func main() {
	ctx := context.Background()

	slog.SetDefault(slog.New(logging.NewContextHandler(slog.NewTextHandler(os.Stdout, nil))))

	configFile := flag.String("config", "", "path to the config file (overrides the default search paths; falls back to $"+configFileEnv+")")

	flag.Parse()

	c, err := dbConfig(ctx, resolveConfigFile(*configFile))
	if err != nil {
		slog.ErrorContext(ctx, "failed to build database configuration", "error", err)
		os.Exit(1)
	}

	if errDB := database.SetPool(ctx, c); errDB != nil {
		slog.ErrorContext(ctx, "failed to set database connection", "error", errDB)
		os.Exit(1)
	}

	if errBind := viper.BindEnv("oauth.issuer", "SLOWMOSRV_OAUTH_ISSUER"); errBind != nil {
		slog.ErrorContext(ctx, "failed to bind oauth.issuer env", "error", errBind)
		os.Exit(1)
	}

	viper.SetDefault("oauth.scopes_supported", []string{"slowmo.read", "slowmo.write"})

	// If OAuth issuer is unset, default to the public HTTP base URL — and refuse
	// to start if THAT is also unset, since the AS cannot run without an issuer.
	if viper.GetString("oauth.issuer") == "" {
		base := viper.GetString("public_http_base_url")
		if base == "" {
			slog.ErrorContext(ctx, "neither SLOWMOSRV_OAUTH_ISSUER nor public_http_base_url is set; OAuth AS cannot start")
			os.Exit(1)
		}

		viper.Set("oauth.issuer", base)
		slog.WarnContext(ctx, "OAuth issuer not explicitly set; defaulting to public_http_base_url", "issuer", base)
	}

	if errServe := serve(
		ctx,
		viper.GetInt("grpc_port"),
		viper.GetInt("http_port"),
		viper.GetString("private_key_file"),
		viper.GetString("public_key_file"),
		viper.GetBool("cookies_secure"),
		viper.GetString("rp_display_name"),
		viper.GetString("rp_id"),
		viper.GetStringSlice("rp_origins"),
	); errServe != nil {
		slog.ErrorContext(ctx, "failed to serve", "error", errServe)
		os.Exit(1)
	}
}

func serve(ctx context.Context, grpcPort, httpPort int, privateKeyFile, publicKeyFile string, cookiesSecure bool, rpDisplayName, rpID string, rpOrigins []string) error {
	lc := net.ListenConfig{}

	lis, err := lc.Listen(ctx, "tcp", fmt.Sprintf(":%d", grpcPort))
	if err != nil {
		return fmt.Errorf("error listening on port %d: %w", grpcPort, err)
	}

	grpcServer := newGRPCServer(privateKeyFile, publicKeyFile)

	//nolint:contextcheck // web.NewServer manages its own lifecycle; its signature is owned by the web package.
	httpServer, err := web.NewServer(httpPort, web.Config{
		PublicKeyFile:       publicKeyFile,
		PrivateKeyFile:      privateKeyFile,
		CookiesSecure:       cookiesSecure,
		RPDisplayName:       rpDisplayName,
		RPID:                rpID,
		RPOrigins:           rpOrigins,
		PublicHTTPBaseURL:   viper.GetString("public_http_base_url"),
		PollIntervalSeconds: viper.GetInt("poll_interval_seconds"),
		IssuerURL:           viper.GetString("oauth.issuer"),
		OAuthScopes:         viper.GetStringSlice("oauth.scopes_supported"),
	})
	if err != nil {
		return fmt.Errorf("creating HTTP server: %w", err)
	}

	if err := runServers(ctx, grpcServer, lis, httpServer); err != nil {
		return fmt.Errorf("server group: %w", err)
	}

	return nil
}

// newGRPCServer builds the gRPC server with all services and the health check registered.
func newGRPCServer(privateKeyFile, publicKeyFile string) *grpc.Server {
	s := api.Server{
		PrivateKeyFile: privateKeyFile,
		Auth:           api.RealAuth{},
	}

	interceptor := &auth.Interceptor{
		PublicKeyFile: publicKeyFile,
	}

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(interceptor.Unary),
		grpc.StreamInterceptor(interceptor.Stream),
	)

	api.RegisterAmountServServer(grpcServer, &s)
	api.RegisterAuthServServer(grpcServer, &s)
	api.RegisterInvoiceServServer(grpcServer, &s)
	api.RegisterReportServServer(grpcServer, &s)
	api.RegisterSessionServServer(grpcServer, &s)
	api.RegisterTicketServServer(grpcServer, &s)
	api.RegisterTimeServServer(grpcServer, &s)
	api.RegisterUserServServer(grpcServer, &s)

	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, healthSrv)
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	return grpcServer
}

// runServers runs the gRPC and HTTP servers until the context is canceled, then shuts them down.
func runServers(ctx context.Context, grpcServer *grpc.Server, lis net.Listener, httpServer *http.Server) error {
	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		slog.InfoContext(ctx, "gRPC server ready", "address", lis.Addr().String())

		if errGRPC := grpcServer.Serve(lis); errGRPC != nil {
			return fmt.Errorf("gRPC server error: %w", errGRPC)
		}

		return nil
	})

	g.Go(func() error {
		slog.InfoContext(ctx, "HTTP server ready", "address", httpServer.Addr)

		if errHTTP := httpServer.ListenAndServe(); errHTTP != nil {
			return fmt.Errorf("HTTP server error: %w", errHTTP)
		}

		return nil
	})

	g.Go(func() error {
		<-gctx.Done()
		slog.InfoContext(ctx, "shutting down servers")
		grpcServer.GracefulStop()

		if errShutdown := httpServer.Shutdown(context.WithoutCancel(ctx)); errShutdown != nil {
			return fmt.Errorf("shutting down HTTP server: %w", errShutdown)
		}

		return nil
	})

	if err := g.Wait(); err != nil {
		return fmt.Errorf("waiting for servers: %w", err)
	}

	return nil
}

func dbConfig(ctx context.Context, configFile string) (*database.Config, error) {
	if err := getConfig(ctx, configFile); err != nil {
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

// resolveConfigFile picks the explicit config file path: the -config flag takes
// precedence, falling back to the SLOWMOSRV_CONFIG_FILE env var.
func resolveConfigFile(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}

	return os.Getenv(configFileEnv)
}

func getConfig(ctx context.Context, configFile string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to get home dir: %w", err)
	}

	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = home + "/.config"
	}

	viper.SetDefault("http_port", defaultHTTPPort)
	viper.SetDefault("private_key_file", configHome+"/slowmonster/keys/private.pem")
	viper.SetDefault("public_key_file", configHome+"/slowmonster/keys/public.pem")

	viper.SetEnvPrefix("slowmosrv")
	viper.AutomaticEnv()

	if configFile != "" {
		// An explicit config file was requested; a read failure is fatal because
		// the operator clearly intended to load this file.
		viper.SetConfigFile(configFile)

		if errRead := viper.ReadInConfig(); errRead != nil {
			return fmt.Errorf("failed to read config file %q: %w", configFile, errRead)
		}

		slog.InfoContext(ctx, "using config file", "path", viper.ConfigFileUsed())

		return nil
	}

	viper.AddConfigPath(home)
	viper.AddConfigPath(".")
	viper.SetConfigName(".slowmosrv")

	// only use the config file if there was no error, otherwise, default to env vars
	if errRead := viper.ReadInConfig(); errRead == nil {
		slog.InfoContext(ctx, "using config file", "path", viper.ConfigFileUsed())
	}

	return nil
}
