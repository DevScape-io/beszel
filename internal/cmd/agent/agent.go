package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"

	"github.com/henrygd/beszel"
	"github.com/henrygd/beszel/agent"
	"github.com/henrygd/beszel/agent/health"
	"github.com/henrygd/beszel/agent/utils"
	"github.com/henrygd/beszel/internal/ghupdate"
	"github.com/spf13/pflag"
	"golang.org/x/crypto/ssh"
)

type noKeyProvidedError struct{}

func (noKeyProvidedError) Error() string {
	return "no key provided: must set -key flag, KEY env var, or KEY_FILE env var. Use 'beszel-agent help' for usage"
}

// parseKeyOrFile parses inline SSH public key material, falling back to
// reading it as a file when inline parsing fails.
func parseKeyOrFile(value string) ([]ssh.PublicKey, error) {
	keys, parseErr := agent.ParseKeys(value)
	if parseErr == nil {
		return keys, nil
	}

	data, readErr := os.ReadFile(value)
	if readErr != nil {
		return nil, fmt.Errorf("invalid inline key or unreadable key file: %w", errors.Join(parseErr, readErr))
	}

	keys, err := agent.ParseKeys(string(data))
	if err != nil {
		return nil, fmt.Errorf("invalid key file %q: %w", value, err)
	}
	return keys, nil
}

// cli options
type cmdOptions struct {
	key    string // key is the public key(s) for SSH authentication.
	listen string // listen is the address or port to listen on.
	hubURL string // hubURL is the URL of the Beszel hub.
	token  string // token is the token to use for authentication.
}

// parse parses the command line flags and populates the config struct.
// It returns true if a subcommand was handled and the program should exit.
func (opts *cmdOptions) parse() bool {
	subcommand := ""
	if len(os.Args) > 1 {
		subcommand = os.Args[1]
	}

	// Subcommands that don't require any pflag parsing
	switch subcommand {
	case "health":
		err := health.Check()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Print("ok")
		return true
	case "fingerprint":
		handleFingerprint()
		return true
	}

	// pflag.CommandLine.ParseErrorsWhitelist.UnknownFlags = true
	pflag.StringVarP(&opts.key, "key", "k", "", "Public key(s) for SSH authentication: inline key material or path to a key file")
	pflag.StringVarP(&opts.listen, "listen", "l", "", "Address or port to listen on")
	pflag.StringVarP(&opts.hubURL, "url", "u", "", "URL of the Beszel hub")
	pflag.StringVarP(&opts.token, "token", "t", "", "Token to use for authentication")
	chinaMirrors := pflag.BoolP("china-mirrors", "c", false, "Use mirror for update (gh.beszel.dev) instead of GitHub")
	if ghupdate.SelfUpdateDisabled {
		_ = pflag.CommandLine.MarkHidden("china-mirrors")
	}
	version := pflag.BoolP("version", "v", false, "Show version information")
	help := pflag.BoolP("help", "h", false, "Show this help message")

	// Convert old single-dash long flags to double-dash for backward compatibility
	flagsToConvert := []string{"key", "listen", "url", "token"}
	for i, arg := range os.Args {
		for _, flag := range flagsToConvert {
			singleDash := "-" + flag
			doubleDash := "--" + flag
			if arg == singleDash {
				os.Args[i] = doubleDash
				break
			} else if strings.HasPrefix(arg, singleDash+"=") {
				os.Args[i] = doubleDash + arg[len(singleDash):]
				break
			}
		}
	}

	pflag.Usage = func() {
		builder := strings.Builder{}
		builder.WriteString("Usage: ")
		builder.WriteString(os.Args[0])
		builder.WriteString(" [command] [flags]\n")
		builder.WriteString("\nCommands:\n")
		builder.WriteString("  fingerprint  View or reset the agent fingerprint\n")
		builder.WriteString("  health       Check if the agent is running\n")
		if !ghupdate.SelfUpdateDisabled {
			builder.WriteString("  update       Update to the latest version\n")
		}
		builder.WriteString("\nFlags:\n")
		fmt.Print(builder.String())
		pflag.PrintDefaults()
		fmt.Print(envUsage())
	}

	// Parse all arguments with pflag
	pflag.Parse()

	// Must run after pflag.Parse()
	switch {
	case *version:
		fmt.Println(beszel.AppName+"-agent", beszel.Version)
		return true
	case *help || subcommand == "help":
		pflag.Usage()
		return true
	case subcommand == "update":
		agent.Update(*chinaMirrors)
		return true
	}

	// Set environment variables from CLI flags (if provided)
	if opts.hubURL != "" {
		os.Setenv("HUB_URL", opts.hubURL)
	}
	if opts.token != "" {
		os.Setenv("TOKEN", opts.token)
	}
	return false
}

// loadPublicKeys loads the public keys from the command line flag, environment variable, or key file.
func (opts *cmdOptions) loadPublicKeys() ([]ssh.PublicKey, error) {
	// Try command line flag first
	if opts.key != "" {
		return parseKeyOrFile(opts.key)
	}

	// Try environment variable
	if key, ok := utils.GetEnv("KEY"); ok && key != "" {
		return agent.ParseKeys(key)
	}

	// Try key file
	keyFile, ok := utils.GetEnv("KEY_FILE")
	if !ok {
		return nil, noKeyProvidedError{}
	}

	pubKey, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read key file: %w", err)
	}
	return agent.ParseKeys(string(pubKey))
}

// webSocketConfigured reports whether any WebSocket (outbound hub) configuration is present.
func webSocketConfigured() bool {
	for _, name := range []string{"HUB_URL", "TOKEN", "TOKEN_FILE"} {
		if v, _ := utils.GetEnv(name); strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

// checkKeysOrWebSocket returns an error when no public keys were loaded (e.g. KEY contains
// only whitespace or comments) and no WebSocket configuration is present, since such an
// agent would reject every hub connection.
func checkKeysOrWebSocket(keys []ssh.PublicKey) error {
	if len(keys) > 0 || webSocketConfigured() {
		return nil
	}
	return errors.New("no valid public keys found in KEY / KEY_FILE / --key (only blank lines or comments?) and no HUB_URL/TOKEN configured; the agent would reject every hub connection")
}

func (opts *cmdOptions) getAddress() string {
	return agent.GetAddress(opts.listen)
}

func isBenignStartupError(err error, goos string) bool {
	if goos != "windows" {
		return false
	}
	var noKeyErr noKeyProvidedError
	return errors.As(err, &noKeyErr)
}

// handleFingerprint handles the "fingerprint" command with subcommands "view" and "reset".
func handleFingerprint() {
	subCmd := ""
	if len(os.Args) > 2 {
		subCmd = os.Args[2]
	}

	switch subCmd {
	case "", "view":
		dataDir, _ := agent.GetDataDir()
		fp := agent.GetFingerprint(dataDir, "", "")
		fmt.Println(fp)
	case "help", "-h", "--help":
		fmt.Print(fingerprintUsage())
	case "reset":
		dataDir, err := agent.GetDataDir()
		if err != nil {
			log.Fatal(err)
		}
		if err := agent.DeleteFingerprint(dataDir); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Fingerprint reset. A new one will be generated on next start.")
	default:
		log.Fatalf("Unknown command: %q\n\n%s", subCmd, fingerprintUsage())
	}
}

func fingerprintUsage() string {
	return fmt.Sprintf("Usage: %s fingerprint [view|reset]\n\nCommands:\n  view   Print fingerprint (default)\n  reset  Reset saved fingerprint\n", os.Args[0])
}

func main() {
	var opts cmdOptions
	subcommandHandled := opts.parse()

	if subcommandHandled {
		return
	}

	var serverConfig agent.ServerOptions
	var err error
	serverConfig.Keys, err = opts.loadPublicKeys()
	if err != nil {
		if isBenignStartupError(err, runtime.GOOS) {
			// WinGet launches the executable without configuration during validation.
			// Exit successfully in that case while retaining the error on other platforms.
			log.Print("Failed to load public keys:", err)
			return
		}
		log.Fatal("Failed to load public keys:", err)
	}
	if err := checkKeysOrWebSocket(serverConfig.Keys); err != nil {
		log.Fatal(err)
	}

	addr := opts.getAddress()
	serverConfig.Addr = addr
	serverConfig.Network = agent.GetNetwork(addr)

	a, err := agent.NewAgent()
	if err != nil {
		log.Fatal("Failed to create agent: ", err)
	}

	if err := a.Start(context.Background(), serverConfig); err != nil {
		log.Fatal("Failed to start: ", err)
	}
}

// envVars lists the environment variables read by the agent via utils.GetEnv.
// Each may also be set with a BESZEL_AGENT_ prefix, which takes precedence.
var envVars = [][2]string{
	{"KEY", "Public key(s) for SSH authentication (same as --key)"},
	{"KEY_FILE", "Path to a file containing public key(s)"},
	{"LISTEN", "Address or port to listen on (same as --listen)"},
	{"PORT", "Port to listen on (legacy; LISTEN takes precedence)"},
	{"NETWORK", "Listener network type: tcp, tcp4, tcp6, or unix"},
	{"HUB_URL", "URL of the Beszel hub for WebSocket connection (same as --url)"},
	{"TOKEN", "Registration token for WebSocket connection (same as --token)"},
	{"TOKEN_FILE", "Path to a file containing the registration token"},
	{"CA_CERT_FILE", "Path to a PEM CA certificate used to verify the hub's TLS certificate"},
	{"HUB_HEADERS", "Extra HTTP headers sent to the hub (\"Name: value, Name2: value2\")"},
	{"DISABLE_SSH", "Set to true to disable the SSH server (WebSocket only)"},
	{"EXIT_ON_DNS_ERROR", "Set to true to exit on DNS resolution errors"},
	{"SYSTEM_NAME", "System name reported to the hub on registration"},
	{"DATA_DIR", "Directory for persistent agent data (e.g. fingerprint)"},
	{"LOG_LEVEL", "Log level: debug, info, warn, or error"},
	{"MEM_CALC", "Memory calculation method (\"htop\" to match htop)"},
	{"USE_CGROUP", "Set to true to force cgroup-based CPU/memory metrics"},
	{"DISK_USAGE_CACHE", "Cache duration for disk usage (e.g. 15m) to avoid waking disks"},
	{"FILESYSTEM", "Root filesystem device or partition to monitor"},
	{"EXTRA_FILESYSTEMS", "Comma-separated additional filesystems to monitor"},
	{"NICS", "Network interfaces to include or exclude"},
	{"SENSORS", "Temperature sensors to include or exclude (empty disables)"},
	{"FAN_SENSORS", "Fan sensors to include or exclude (empty disables)"},
	{"PRIMARY_SENSOR", "Sensor used as the primary temperature"},
	{"SYS_SENSORS", "Alternate /sys path for sensor readings"},
	{"SENSORS_TIMEOUT", "Timeout for reading sensors (duration)"},
	{"SKIP_GPU", "Set to true to disable GPU monitoring"},
	{"GPU_COLLECTOR", "Comma-separated GPU collectors to use, in priority order"},
	{"NVML", "Set to true to use NVML for NVIDIA GPUs"},
	{"AMD_SYSFS", "Set to true to read AMD GPU stats from sysfs"},
	{"INTEL_GPU_DEVICE", "Intel GPU device passed to intel_gpu_top"},
	{"SMART_DEVICES", "SMART devices to monitor (path[:type], comma-separated)"},
	{"SMART_DEVICES_SEPARATOR", "Separator for SMART_DEVICES entries (default \",\")"},
	{"EXCLUDE_SMART", "Comma-separated SMART devices to exclude"},
	{"SMART_INTERVAL", "Interval for refreshing SMART data (duration)"},
	{"ZFS_INTERVAL", "Interval for refreshing storage pool details (duration)"},
	{"DOCKER_HOST", "Docker/Podman API endpoint"},
	{"DOCKER_TIMEOUT", "Timeout for Docker API requests (duration)"},
	{"DOCKER_IMAGE_CHECK", "Set to false to disable container image update checks"},
	{"EXCLUDE_CONTAINERS", "Comma-separated container name patterns to exclude"},
	{"CONTAINER_NAME_LABEL", "Container label(s) used as the display name"},
	{"SKIP_SYSTEMD", "Set to true to disable systemd service monitoring"},
	{"SKIP_SYSTEMD_LOGS", "Set to true to disable systemd journal log retrieval"},
	{"SERVICE_PATTERNS", "Comma-separated systemd service patterns to monitor"},
	{"PACKAGE_UPDATES_INTERVAL", "Interval for package update checks (duration; 0 disables)"},
	{"SKIP_WIFI", "Set to true to disable WiFi monitoring"},
}

// envUsage returns the help section describing supported environment variables.
func envUsage() string {
	var b strings.Builder
	b.WriteString("\nEnvironment variables (may be prefixed with BESZEL_AGENT_):\n")
	for _, v := range envVars {
		fmt.Fprintf(&b, "  %-25s %s\n", v[0], v[1])
	}
	return b.String()
}
