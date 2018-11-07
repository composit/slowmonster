package main

import (
	"fmt"
	"log"
	"net"

	"github.com/composit/slowmo/api"
	"github.com/composit/slowmo/server/database"
	homedir "github.com/mitchellh/go-homedir"
	"github.com/pkg/errors"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
)

func main() {
	c, err := dbConfig()
	if err != nil {
		log.Fatalf("failed to build database configuration: %+v", err)
	}

	if err := database.SetDB(c); err != nil {
		log.Fatalf("failed to set database connection: %+v", err)
	}

	if err := serve(7777); err != nil {
		log.Fatalf("failed to serve: %+v", err)
	}
}

func serve(port int) error {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return errors.Wrapf(err, "error listening on port %d", port)
	}

	s := api.Server{}

	grpcServer := grpc.NewServer()

	api.RegisterTicketServServer(grpcServer, &s)

	if err := grpcServer.Serve(lis); err != nil {
		return errors.Wrap(err, "error starting GRPC server")
	}

	return nil
}

func dbConfig() (*database.Config, error) {
	if err := getConfig(); err != nil {
		return &database.Config{}, err
	}

	return &database.Config{
		Driver:   viper.GetString("driver"),
		User:     viper.GetString("user"),
		Password: viper.GetString("password"),
		DBName:   viper.GetString("dbname"),
		Host:     viper.GetString("host"),
		Port:     viper.GetInt("port"),
	}, nil
}

func getConfig() error {
	home, err := homedir.Dir()
	if err != nil {
		return errors.Wrap(err, "failed to get home dir")
	}

	viper.AddConfigPath(home)
	viper.AddConfigPath(".")
	viper.SetConfigName(".slowmosrv")
	viper.SetEnvPrefix("slowmo")
	viper.AutomaticEnv()

	//only use the config file if there was no error, otherwise, default to env vars
	if err := viper.ReadInConfig(); err == nil {
		fmt.Println("Using config file:", viper.ConfigFileUsed())
	}

	return nil
}
