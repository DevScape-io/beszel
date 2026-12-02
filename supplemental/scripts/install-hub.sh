#!/bin/bash

# Check if running as root
if [ "$(id -u)" != "0" ]; then
    if command -v sudo >/dev/null 2>&1; then
        exec sudo "$0" "$@"
    else
        echo "This script must be run as root. Please either:"
        echo "1. Run this script as root (su root)"
        echo "2. Install sudo and run with sudo"
        exit 1
    fi
fi

version=0.0.1
PORT=8090 # Default port

# Read command line options
while getopts ":uhp:" opt; do
  case $opt in
    u) UNINSTALL="true";;
    h) printf "Beszel Hub installation script\n\n";
       printf "Usage: ./install-hub.sh [options]\n\n";
       printf "Options: \n"
       printf "  -u  : Uninstall the Beszel Hub\n";
       printf "  -p <port> : Specify a port number (default: 8090)\n";
       echo "  -h  : Display this help message";
       exit 0;;
    p) PORT=$OPTARG;;
    :) echo "Option -$OPTARG requires an argument"; exit 1;;
    \?) echo "Invalid option: -$OPTARG"; exit 1;;
  esac
done

if [ "$UNINSTALL" = "true" ]; then
  # Confirm before deleting the hub's data (database, ssh keys) when running interactively
  if [ -t 0 ]; then
    printf "This will permanently delete /opt/beszel, including all hub data. Continue? (y/N): "
    read -r CONFIRM
    case "$CONFIRM" in
      [Yy]*) ;;
      *) echo "Uninstall cancelled."; exit 0;;
    esac
  fi

  # Stop and disable the Beszel Hub service
  echo "Stopping and disabling the Beszel Hub service..."
  systemctl stop beszel-hub.service 2>/dev/null
  systemctl disable beszel-hub.service 2>/dev/null

  # Remove the systemd service file
  echo "Removing the systemd service file..."
  rm -f /etc/systemd/system/beszel-hub.service

  # Reload the systemd daemon
  echo "Reloading the systemd daemon..."
  systemctl daemon-reload

  # Remove the Beszel Hub binary and data
  echo "Removing the Beszel Hub binary and data..."
  rm -rf /opt/beszel

  # Remove the dedicated user
  echo "Removing the dedicated user..."
  userdel beszel

  echo "The Beszel Hub has been uninstalled successfully!"
  exit 0
fi

# Validate port before making any changes
case "$PORT" in
  ''|*[!0-9]*) echo "Invalid port: $PORT"; exit 1;;
esac
if [ "$PORT" -lt 1 ] || [ "$PORT" -gt 65535 ]; then
  echo "Invalid port: $PORT (must be between 1 and 65535)"
  exit 1
fi

# Function to check if a package is installed
package_installed() {
  command -v "$1" >/dev/null 2>&1
}

# Check for package manager and install necessary packages if not installed
if package_installed apt-get; then
  if ! package_installed tar || ! package_installed curl; then
    apt-get update
    apt-get install -y tar curl
  fi
elif package_installed yum; then
  if ! package_installed tar || ! package_installed curl; then
    yum install -y tar curl
  fi
elif package_installed pacman; then
  if ! package_installed tar || ! package_installed curl; then
    pacman -Sy --noconfirm tar curl
  fi
else
  echo "Warning: Please ensure 'tar' and 'curl' are installed."
fi

# Create a dedicated user for the service if it doesn't exist
if ! id -u beszel > /dev/null 2>&1; then
  echo "Creating a dedicated user for the Beszel Hub service..."
  useradd -M -s /bin/false beszel
fi

# Download and install the Beszel Hub
echo "Downloading and installing the Beszel Hub..."
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m | sed 's/x86_64/amd64/' | sed 's/armv7l/arm/' | sed 's/aarch64/arm64/')
FILE_NAME="beszel_${OS}_${ARCH}.tar.gz"
LATEST_VERSION=$(curl -fsSL "https://api.github.com/repos/henrygd/beszel/releases/latest" | grep -o '"tag_name": "v[^"]*"' | cut -d'"' -f4 | tr -d 'v')
if [ -z "$LATEST_VERSION" ]; then
  echo "Failed to get latest version"
  exit 1
fi
RELEASE_URL="https://github.com/henrygd/beszel/releases/download/v${LATEST_VERSION}"

if command -v sha256sum >/dev/null 2>&1; then
  CHECK_CMD="sha256sum"
elif command -v shasum >/dev/null 2>&1; then
  CHECK_CMD="shasum -a 256"
else
  echo "No SHA-256 checksum utility found (install sha256sum or shasum)"
  exit 1
fi

TEMP_DIR=$(mktemp -d)
trap 'rm -rf "$TEMP_DIR"' EXIT
CHECKSUM=$(curl -fsSL "$RELEASE_URL/beszel_${LATEST_VERSION}_checksums.txt" | grep " $FILE_NAME\$" | cut -d' ' -f1)
if [ -z "$CHECKSUM" ] || ! echo "$CHECKSUM" | grep -qE "^[a-fA-F0-9]{64}$"; then
  echo "Failed to get checksum or invalid checksum format"
  exit 1
fi
if ! curl -#fL "$RELEASE_URL/$FILE_NAME" -o "$TEMP_DIR/$FILE_NAME"; then
  echo "Failed to download $RELEASE_URL/$FILE_NAME"
  exit 1
fi
if [ "$($CHECK_CMD "$TEMP_DIR/$FILE_NAME" | cut -d' ' -f1)" != "$CHECKSUM" ]; then
  echo "Checksum verification failed"
  exit 1
fi
if ! tar -xzf "$TEMP_DIR/$FILE_NAME" -C "$TEMP_DIR" beszel; then
  echo "Failed to extract the hub"
  exit 1
fi
mkdir -p /opt/beszel/beszel_data
mv "$TEMP_DIR/beszel" /opt/beszel/beszel
chmod 755 /opt/beszel/beszel
chown -R beszel:beszel /opt/beszel

# Create the systemd service
printf "Creating the systemd service for the Beszel Hub...\n\n"
tee /etc/systemd/system/beszel-hub.service <<EOF
[Unit]
Description=Beszel Hub Service
After=network.target

[Service]
ExecStart=/opt/beszel/beszel serve --http "0.0.0.0:$PORT"
WorkingDirectory=/opt/beszel
User=beszel
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

# Load and start the service
printf "\nLoading and starting the Beszel Hub service...\n"
systemctl daemon-reload
systemctl enable beszel-hub.service
systemctl start beszel-hub.service

# Wait for the service to start or fail
sleep 2

# Check if the service is running
if [ "$(systemctl is-active beszel-hub.service)" != "active" ]; then
  echo "Error: The Beszel Hub service is not running."
  echo "$(systemctl status beszel-hub.service)"
  exit 1
fi

echo "The Beszel Hub has been installed and configured successfully! It is now accessible on port $PORT."
