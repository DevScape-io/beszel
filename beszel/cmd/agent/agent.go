package main

import (
	"beszel"
	"beszel/internal/agent"
	"fmt"
	"log"
	"os"
	"strings"
)

func main() {
	// handle flags / subcommands
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-v", "--version", "version":
			fmt.Println(beszel.AppName+"-agent", beszel.Version)
		case "update":
			agent.Update()
		case "-h", "--help", "help":
			printUsage()
		default:
			fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
			printUsage()
			os.Exit(1)
		}
		os.Exit(0)
	}

	var pubKey []byte
	if pubKeyEnv, exists := os.LookupEnv("KEY"); exists && strings.TrimSpace(pubKeyEnv) != "" {
		pubKey = []byte(strings.TrimSpace(pubKeyEnv))
	} else {
		log.Fatal("KEY environment variable is not set")
	}

	addr := ":45876"
	if portEnvVar, exists := os.LookupEnv("PORT"); exists {
		// allow passing an address in the form of "127.0.0.1:45876"
		if !strings.Contains(portEnvVar, ":") {
			portEnvVar = ":" + portEnvVar
		}
		addr = portEnvVar
	}

	agent.NewAgent().Run(pubKey, addr)
}

func printUsage() {
	fmt.Printf(`Usage: %[1]s-agent [command]

Commands:
  update          Update to the latest version
  -v, --version   Print the version
  -h, --help      Show this help

Environment variables:
  KEY                 Public key of the hub (required)
  PORT                Port or address to listen on (default: 45876)
  LOG_LEVEL           debug, info, warn or error
  DOCKER_HOST         Docker / Podman API socket
  EXTRA_FILESYSTEMS   Comma separated list of extra filesystems to monitor
  FILESYSTEM          Device, partition or mount point of the root filesystem
  NICS                Comma separated list of network interfaces to monitor
  SENSORS             Comma separated list of temperature sensors to monitor
  MEM_CALC            Set to "htop" to use htop's memory calculation
  DOCKER_TIMEOUT      Timeout for Docker API requests (default: 2100ms)
  SYS_SENSORS         Override the sys location used for temperature sensors
`, beszel.AppName)
}
