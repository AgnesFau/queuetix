#!/bin/sh
set -eu

main() {
  if [ "$(id -u)" -ne 0 ]; then
    echo "run as root: sudo sh setup-vps.sh <deploy user> '<ssh public key>'" >&2
    exit 1
  fi
  if [ $# -ne 2 ]; then
    echo "usage: setup-vps.sh <deploy user> '<ssh public key>'" >&2
    exit 2
  fi
  user=$1
  key=$2
  case "$key" in
    ssh-ed25519\ *|ssh-rsa\ *|ecdsa-sha2-*) ;;
    *) echo "that does not look like an SSH public key" >&2; exit 2 ;;
  esac
  os=$(sed -n 's/^ID=//p' /etc/os-release | tr -d '"')
  codename=$(sed -n 's/^VERSION_CODENAME=//p' /etc/os-release | tr -d '"')
  if [ "$os" != "ubuntu" ] && [ "$os" != "debian" ]; then
    echo "this script is written for Ubuntu or Debian, found ${os:-unknown}" >&2
    exit 1
  fi

  export DEBIAN_FRONTEND=noninteractive
  echo "== packages"
  apt-get update -q
  apt-get upgrade -yq
  apt-get install -yq ca-certificates curl git ufw fail2ban unattended-upgrades

  echo "== docker"
  if ! command -v docker >/dev/null 2>&1; then
    install -m 0755 -d /etc/apt/keyrings
    curl -fsSL "https://download.docker.com/linux/$os/gpg" -o /etc/apt/keyrings/docker.asc
    chmod a+r /etc/apt/keyrings/docker.asc
    echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/$os $codename stable" \
      > /etc/apt/sources.list.d/docker.list
    apt-get update -q
    apt-get install -yq docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  fi
  systemctl enable --now docker

  echo "== deploy user $user"
  if ! id "$user" >/dev/null 2>&1; then
    adduser --disabled-password --gecos "" "$user"
  fi
  getent group docker >/dev/null || groupadd docker
  usermod -aG docker "$user"
  install -d -m 700 -o "$user" -g "$user" "/home/$user/.ssh"
  touch "/home/$user/.ssh/authorized_keys"
  grep -qxF "$key" "/home/$user/.ssh/authorized_keys" || printf '%s\n' "$key" >> "/home/$user/.ssh/authorized_keys"
  chown "$user:$user" "/home/$user/.ssh/authorized_keys"
  chmod 600 "/home/$user/.ssh/authorized_keys"
  install -d -m 750 -o "$user" -g "$user" /opt/queuetix /opt/queuetix/backups

  echo "== ssh: keys only, no root login"
  cat > /etc/ssh/sshd_config.d/10-queuetix.conf <<EOF
PermitRootLogin no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
AllowUsers $user
MaxAuthTries 3
EOF
  sshd -t
  systemctl reload ssh 2>/dev/null || systemctl reload sshd

  echo "== firewall: 22, 80, 443"
  ufw default deny incoming
  ufw default allow outgoing
  ufw allow 22/tcp
  ufw allow 80/tcp
  ufw allow 443/tcp
  ufw --force enable

  echo "== fail2ban and automatic security updates"
  cat > /etc/fail2ban/jail.d/sshd.local <<EOF
[sshd]
enabled = true
maxretry = 5
bantime = 1h
EOF
  systemctl enable --now fail2ban
  systemctl restart fail2ban
  echo 'APT::Periodic::Update-Package-Lists "1";' > /etc/apt/apt.conf.d/20auto-upgrades
  echo 'APT::Periodic::Unattended-Upgrade "1";' >> /etc/apt/apt.conf.d/20auto-upgrades

  echo "== done"
  echo "Before closing this session, check in a NEW terminal that 'ssh $user@<server>' works."
  echo "Open ports:"
  ufw status verbose | sed -n '/^To/,$p'
}

main "$@"
