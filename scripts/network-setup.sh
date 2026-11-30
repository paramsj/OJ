#!/usr/bin/env bash
set -euo pipefail

CNI_VERSION="${CNI_VERSION:-v1.6.2}"
ARCH="${ARCH:-amd64}"
CNI_BIN_DIR="/opt/cni/bin"
CNI_CONF_DIR="/etc/cni/conf.d"

sudo mkdir -p "$CNI_BIN_DIR" "$CNI_CONF_DIR"

TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

if [[ ! -x "$CNI_BIN_DIR/ptp" || ! -x "$CNI_BIN_DIR/host-local" || ! -x "$CNI_BIN_DIR/firewall" ]]; then
  echo "==> 1. Installing standard CNI plugins (${CNI_VERSION})..."
  curl -sSL "https://github.com/containernetworking/plugins/releases/download/${CNI_VERSION}/cni-plugins-linux-${ARCH}-${CNI_VERSION}.tgz" \
    | sudo tar -C "$CNI_BIN_DIR" -xz
else
  echo "==> 1. Standard CNI plugins already installed, skipping."
fi

if [[ ! -x "$CNI_BIN_DIR/tc-redirect-tap" ]]; then
  echo "==> 2. Building awslabs/tc-redirect-tap..."
  git clone --depth 1 https://github.com/awslabs/tc-redirect-tap.git "$TMP_DIR/tc-redirect-tap"
  (
    cd "$TMP_DIR/tc-redirect-tap"
    go build -o "$TMP_DIR/tc-redirect-tap-bin" ./cmd/tc-redirect-tap
  )
  sudo install -m 0755 "$TMP_DIR/tc-redirect-tap-bin" "$CNI_BIN_DIR/tc-redirect-tap"
else
  echo "==> 2. tc-redirect-tap already installed, skipping."
fi

echo "==> 3. Writing ${CNI_CONF_DIR}/fcnet.conflist..."
sudo tee "$CNI_CONF_DIR/fcnet.conflist" > /dev/null <<'EOF'
{
  "name": "fcnet",
  "cniVersion": "0.4.0",
  "plugins": [
    {
      "type": "ptp",
      "ipMasq": false,
      "ipam": {
        "type": "host-local",
        "subnet": "192.168.127.0/24",
        "resolvConf": "/etc/resolv.conf"
      }
    },
    {
      "type": "firewall"
    },
    {
      "type": "tc-redirect-tap"
    }
  ]
}
EOF

echo "==> Done."