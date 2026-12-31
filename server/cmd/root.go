package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/data"
	"github.com/root-gg/plik/server/metadata"
	"github.com/root-gg/plik/server/server"
)

var configPath string
var config *common.Configuration
var port int

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:     "plikd",
	Short:   "Plik server",
	Long:    `Plik server`,
	Version: common.GetBuildInfo().String(),
	Run:     startPlikServer,
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		exitWithError("%s", err)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	// Here you will define your flags and configuration settings.
	// Cobra supports persistent flags, which, if defined here,
	// will be global for your application.
	rootCmd.PersistentFlags().StringVar(&configPath, "config", "", "config file (default: ./plikd.cfg, /etc/plikd.cfg or /etc/plik/plikd.cfg, env: PLIKD_CONFIG)")

	// Cobra also supports local flags, which will only run
	// when this action is called directly.
	rootCmd.Flags().IntVar(&port, "port", 0, "Overrides plik listen port")
}

// exitWithError prints the error and exits with the status 1
func exitWithError(format string, args ...any) {
	fmt.Printf(format+"\n", args...)
	os.Exit(1)
}

// initConfig load configuration
func initConfig() {
	if configPath == "" {
		configPath = os.Getenv("PLIKD_CONFIG")
	}

	if configPath != "" {
		info, err := os.Stat(configPath)
		if err != nil {
			exitWithError("Unable to read config file %s : %s", configPath, err)
		}
		if info.IsDir() {
			exitWithError("Unable to read config file %s", configPath)
		}
	} else {
		// Use config file from default locations.
		for _, path := range []string{"plikd.cfg", "/etc/plikd.cfg", "/etc/plik/plikd.cfg"} {
			info, err := os.Stat(path)
			if err == nil && !info.IsDir() {
				configPath = path
				break
			}
		}
	}

	var err error
	config, err = common.LoadConfiguration(configPath)
	if err != nil {
		exitWithError("Unable to load config : %s", err)
	}
}

var metadataBackend *metadata.Backend

func initializeMetadataBackend() {
	var err error
	metadataBackend, err = server.NewMetadataBackend(config.MetadataBackendConfig, config.NewLogger())
	if err != nil {
		exitWithError("unable to initialize metadata backend : %s", err)
	}
}

var dataBackend data.Backend

func initializeDataBackend() {
	var err error
	dataBackend, err = server.NewDataBackend(config.DataBackend, config.DataBackendConfig)
	if err != nil {
		exitWithError("unable to initialize data backend : %s", err)
	}
}

// cleanBackends deletes the expired uploads, and the removed files from the data backend
func cleanBackends() {
	server.NewPlikServer(config).WithMetadataBackend(metadataBackend).WithDataBackend(dataBackend).Clean()
}

func startPlikServer(cmd *cobra.Command, args []string) {
	// Overrides port if provided in command line
	if port != 0 {
		config.ListenPort = port
	}

	plik := server.NewPlikServer(config)

	err := plik.Start()
	if err != nil {
		exitWithError("unable to start Plik server : %s", err)
	}

	// Wait for shutdown signal
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	<-c

	err = plik.Shutdown(time.Minute)
	if err != nil {
		exitWithError("error during shutdown : %s", err)
	}
}
