#!/bin/sh
# Installs Kazami on this server: the hub and an agent that watches the server itself.
#
#   curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
#
# Run it again to update: the key and the data stay, only the images change.
# Everything it creates is in one directory (/opt/kazami) and in two Docker volumes.
# The same steps by hand are in the help: src/docs/en/11-install.md.
set -eu

usage='Usage: install.sh [options]

  --address ADDRESS   domain or IP address that people and agents open; without it the script asks
  --self-signed       the hub signs its certificate itself, for a network without the internet
  --no-agent          do not watch this server
  --smart             ask the disks about their health; the agent gets the rights of an administrator
  --actions           let people start, stop and restart containers of this server from Kazami
  --dir DIR           where to keep the settings, /opt/kazami by default
  --yes               ask nothing and take the default answers
'

hub_image=docker.io/mihashiradev/kazami-hub:0
agent_image=docker.io/mihashiradev/kazami-agent:0
marker='# Made by install.sh of Kazami.'
wait_ready=60
wait_certificate=90

say() { printf '%s\n' "$*"; }
fail() {
  printf '\nKazami: %s\n' "$1" >&2
  shift
  for line in "$@"; do printf '  %s\n' "$line" >&2; done
  exit 1
}

# The script itself comes through stdin, so answers are read from the terminal.
interactive() { [ -z "$yes" ] && (: </dev/tty) 2>/dev/null; }
ask() {
  printf '%s' "$1" >/dev/tty
  answer=
  read -r answer </dev/tty || true
}

# ——— Addresses ———

is_ip() { case $1 in *:*) return 0 ;; *[!0-9.]*) return 1 ;; *.*.*.*) return 0 ;; esac; return 1; }

# Let's Encrypt cannot reach these, so the hub has to sign its certificate itself.
is_private() {
  case $1 in
    10.* | 127.* | 169.254.* | 192.168.*) return 0 ;;
    172.1[6-9].* | 172.2[0-9].* | 172.3[01].*) return 0 ;;
    100.6[4-9].* | 100.[7-9][0-9].* | 100.1[01][0-9].* | 100.12[0-7].*) is_ip "$1" ;;
    [fF][cCdD]*:* | [fF][eE][89abAB]*:* | ::1) return 0 ;;
    localhost | *.local | *.lan | *.home | *.internal | *.home.arpa) return 0 ;;
    *.* | *:*) return 1 ;;
    *) return 0 ;; # a name without a dot
  esac
}

normalize() {
  address=$(printf '%s' "$1" | sed 's|^https://||; s|/*$||; s|^\[\(.*\)\]$|\1|' | tr '[:upper:]' '[:lower:]')
  case $address in
    http://*) say "The hub works only over HTTPS, write the address without http://"; return 1 ;;
    '' | *[!a-z0-9.:-]* | -* | .*) say "It must look like hub.example.com or 203.0.113.7"; return 1 ;;
    *.*:* | localhost:*) say "The port cannot be changed here: the hub takes 80 and 443"; return 1 ;;
  esac
}

own_ip() { ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n1; }
outer_ip() {
  found=$(curl -4 -fsS --max-time 5 https://api.ipify.org 2>/dev/null || true)
  is_ip "$found" && printf '%s' "$found" || true
}
in_cloud() { grep -qiE 'amazon|google|microsoft|alibaba|oracle|openstack|digitalocean|hetzner' /sys/class/dmi/id/sys_vendor /sys/class/dmi/id/chassis_asset_tag 2>/dev/null; }

choose_address() {
  inner=$(own_ip)
  outer=
  # A public address on the machine itself is what others see. Otherwise somebody outside has to tell.
  if [ -z "$inner" ] || is_private "$inner"; then outer=$(outer_ip); fi
  default=$inner
  if [ -n "$outer" ] && { [ -z "$inner" ] || in_cloud; }; then default=$outer; fi
  if ! interactive; then
    [ -n "$default" ] || fail "the address of this server is unknown" "Run it again with --address ADDRESS"
    address=$default
    return
  fi
  say ""
  say "What address will people and agents open?"
  say "  A domain that leads to this server is the best: hub.example.com"
  if [ -n "$outer" ]; then
    say "  $outer is seen from the internet, if ports 80 and 443 are open"
    [ -z "$inner" ] || say "  $inner works only inside of this network"
  fi
  while :; do
    ask "Address${default:+ [$default]}: "
    normalize "${answer:-$default}" >/dev/tty && return
  done
}

# ——— Checks before anything is changed ———

# Listening sockets are in state 0A, ports are hexadecimal.
taken() { cat /proc/net/tcp /proc/net/tcp6 2>/dev/null | awk -v p=":$(printf '%04X' "$1")\$" '$4 == "0A" && $2 ~ p { f = 1 } END { exit !f }'; }

check_system() {
  [ "$(uname -s)" = Linux ] || fail "this script works only on Linux"
  command -v curl >/dev/null || fail "curl is not installed" "Install it with the package manager and run the script again"
  command -v docker >/dev/null || fail "Docker is not installed" "Install it: https://docs.docker.com/engine/install/" "Then run this script again"
  docker info >/dev/null 2>&1 || fail "Docker does not answer" "Check that it runs, and that you may use it: try the script with sudo"
  docker compose version >/dev/null 2>&1 || fail "Docker has no compose plugin" "Install it: https://docs.docker.com/compose/install/linux/"
  if [ -e "$dir/docker-compose.yml" ] && ! grep -qF "$marker" "$dir/docker-compose.yml"; then
    fail "$dir/docker-compose.yml is not from this script" "Choose another place with --dir"
  fi
  [ -z "$again" ] || return 0
  if docker container inspect kazami-hub >/dev/null 2>&1; then
    fail "there already is a container kazami-hub" "If the hub was installed in another directory, run the script with --dir"
  fi
  if [ -n "$agent" ] && docker container inspect kazami-agent >/dev/null 2>&1; then
    fail "there already is a container kazami-agent" "Run the script with --no-agent, or remove that agent first"
  fi
  if docker volume inspect kazami_kazami-data >/dev/null 2>&1; then
    fail "Docker has the data of a hub (volume kazami_kazami-data), but $dir/.env with its key is gone" \
      "Put the old .env back, or remove the volume if you do not need the data"
  fi
  for port in 80 443; do
    ! taken "$port" || fail "port $port is taken by another program" \
      "The hub needs 80 and 443 to get a certificate." \
      "If this is a web server, put the hub behind it: see \"Your own proxy\" in" \
      "https://github.com/mihashiradev/kazami/blob/main/src/docs/en/11-install.md"
  done
}

# ——— Files ———

env_of() { sed -n "s/^$1=//p" "$dir/.env" | tail -n1; }
set_env() {
  (umask 077 && { grep -v "^$1=" "$dir/.env" || true; printf '%s=%s\n' "$1" "$2"; } >"$dir/.env.new")
  mv "$dir/.env.new" "$dir/.env"
}

write_env() {
  key=$(head -c 32 /dev/urandom | base64 | tr -d '\n')
  token=kz_ing_$(head -c 4096 /dev/urandom | LC_ALL=C tr -dc 'A-Za-z0-9' | cut -c1-32)
  [ ${#key} = 44 ] && [ ${#token} = 39 ] || fail "could not make a key: /dev/urandom, base64 or tr do not work as expected"
  (
    umask 077
    cat >"$dir/.env" <<END
# Encrypts passwords, tokens and backups. Keep a copy somewhere else.
KAZAMI_SECRET_KEY=$key
KAZAMI_PUBLIC_URL=$url
KAZAMI_TLS=$tls
END
    if [ -n "$agent" ]; then
      cat >>"$dir/.env" <<END
# The agent of this server. Remove COMPOSE_PROFILES to turn it off.
COMPOSE_PROFILES=agent
KAZAMI_AGENT_TOKEN=$token
END
    fi
  )
}

write_compose() {
  # Only a program with these rights may ask a disk. The rules let it read disks (SATA, NVMe) and ZFS, not write.
  caps= rules= health= control=
  if [ -n "$smart" ]; then
    caps=', SYS_RAWIO, SYS_ADMIN'
    rules="
    device_cgroup_rules: ['b 8:* r', 'b 259:* r', 'c 10:249 r']"
    health='
      KAZAMI_SMART: "true"'
  fi
  [ -z "$actions" ] || control='
      KAZAMI_ACTIONS: "true"'
  cat >"$dir/docker-compose.yml.new" <<END
$marker It is replaced by every update: your own changes belong
# to docker-compose.override.yml next to it.
name: kazami

services:
  hub:
    image: \${KAZAMI_HUB_IMAGE:-$hub_image}
    container_name: kazami-hub
    restart: unless-stopped
    # OTLP over gRPC and syslog have no encryption, so they are off. The help tells how to turn them on.
    command: serve \${KAZAMI_TLS} --https-addr=:8443 --otlp-grpc-addr= --otlp-http-addr= --syslog-addr=
    environment:
      KAZAMI_SECRET_KEY: \${KAZAMI_SECRET_KEY}
      KAZAMI_PUBLIC_URL: \${KAZAMI_PUBLIC_URL}
      KAZAMI_AGENT_TOKEN: \${KAZAMI_AGENT_TOKEN:-}
    volumes:
      - kazami-data:/var/lib/kazami
    ports:
      - "80:8080"
      - "443:8443"
    # Writing everything to the disk after a stop may take a while.
    stop_grace_period: 2m
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]

  # Watches this server.
  agent:
    profiles: [agent]
    image: \${KAZAMI_AGENT_IMAGE:-$agent_image}
    container_name: kazami-agent
    restart: unless-stopped
    pid: host
    network_mode: host
    read_only: true
    cap_drop: [ALL]
    cap_add: [DAC_READ_SEARCH$caps]$rules
    environment:
      KAZAMI_HUB: \${KAZAMI_PUBLIC_URL}
      KAZAMI_TOKEN: \${KAZAMI_AGENT_TOKEN:-}
      # A server often cannot reach itself through its outer address.
      KAZAMI_HUB_CONNECT: 127.0.0.1:443
      KAZAMI_HUB_PIN: \${KAZAMI_HUB_PIN:-}
      # Other folders with logs, set it in .env: KAZAMI_LOGS_ALLOW=/srv/shop/logs,/opt/app/logs
      KAZAMI_LOGS_ALLOW: \${KAZAMI_LOGS_ALLOW:-}
      # Other private networks the agent may ask for checks, set it in .env: KAZAMI_CHECKS_ALLOW=10.0.5.0/24
      KAZAMI_CHECKS_ALLOW: \${KAZAMI_CHECKS_ALLOW:-}
      # off sends nothing about processes, args sends their arguments too, set it in .env: KAZAMI_PROCESSES=args
      KAZAMI_PROCESSES: \${KAZAMI_PROCESSES:-}$health$control
    volumes:
      - /:/host:ro
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - kazami-agent:/var/lib/kazami-agent

volumes:
  kazami-data:
  kazami-agent:
END
  mv "$dir/docker-compose.yml.new" "$dir/docker-compose.yml"
}

compose() { (cd "$dir" && docker compose "$@"); }

# Images that were built here exist only here.
fetch() {
  for service in hub ${agent:+agent}; do
    image=$(compose config --images "$service" | head -n1)
    say "Getting $image"
    if ! reason=$(compose pull -q "$service" 2>&1); then
      docker image inspect "$image" >/dev/null 2>&1 || fail "could not get the image $image" "$reason" "Check the connection to the internet and run the script again"
      say "  could not, so the one that is already here is used"
    fi
  done
}

# ——— Waiting ———

wait_for() { # seconds, command
  left=$1
  shift
  until "$@" >/dev/null 2>&1; do
    left=$((left - 1))
    [ "$left" -gt 0 ] || return 1
    sleep 1
  done
}

hub_ready() { curl -fsS --max-time 3 http://127.0.0.1/readyz; }
certificate_ready() { curl -fsS --max-time 5 --noproxy '*' --connect-to ::127.0.0.1:443 "$url/readyz"; }

main() {
  dir=/opt/kazami address='' own='' agent=1 smart='' actions='' yes='' again='' wanted=''
  while [ $# -gt 0 ]; do
    case $1 in
      --address) [ $# -gt 1 ] || fail "--address needs a value"; wanted=$2; shift ;;
      --address=*) wanted=${1#*=} ;;
      --dir) [ $# -gt 1 ] || fail "--dir needs a value"; dir=$2; shift ;;
      --dir=*) dir=${1#*=} ;;
      --self-signed) own=1 ;;
      --no-agent) agent= ;;
      --smart) smart=1 ;;
      --actions) actions=1 ;;
      --yes | -y) yes=1 ;;
      --help | -h) printf '%s' "$usage"; exit 0 ;;
      *) printf '%s' "$usage" >&2; fail "unknown option $1" ;;
    esac
    shift
  done
  [ ! -f "$dir/.env" ] || again=1

  check_system
  if [ -n "$again" ]; then
    [ -n "$(env_of KAZAMI_SECRET_KEY)" ] || fail "$dir/.env has no KAZAMI_SECRET_KEY" "Put the old key back: the data cannot be read without it"
    url=$(env_of KAZAMI_PUBLIC_URL)
    tls=$(env_of KAZAMI_TLS)
    [ -z "$own" ] || tls=--tls-self-signed
    agent=$(env_of COMPOSE_PROFILES)
    [ "$(env_of KAZAMI_SMART)" != true ] || smart=1
    [ "$(env_of KAZAMI_ACTIONS)" != true ] || actions=1
    say "Kazami is already here, updating it. The key and the data stay."
  fi
  if [ -n "$wanted" ]; then
    normalize "$wanted" || fail "wrong address: $wanted"
  elif [ -z "$again" ]; then
    choose_address
  fi
  if [ -n "$address" ]; then
    case $address in *:*) url="https://[$address]" ;; *) url="https://$address" ;; esac
    if [ -n "$own" ] || is_private "$address"; then tls=--tls-self-signed; else tls=--tls-autocert; fi
  fi

  mkdir -p "$dir" 2>/dev/null && [ -w "$dir" ] || fail "no right to write to $dir" "Run the script with sudo, or choose another place with --dir"
  if [ -z "$again" ]; then
    write_env
    # Images of one's own stay for the next runs.
    [ -z "${KAZAMI_HUB_IMAGE:-}" ] || set_env KAZAMI_HUB_IMAGE "$KAZAMI_HUB_IMAGE"
    [ -z "${KAZAMI_AGENT_IMAGE:-}" ] || set_env KAZAMI_AGENT_IMAGE "$KAZAMI_AGENT_IMAGE"
  else
    [ "$url" = "$(env_of KAZAMI_PUBLIC_URL)" ] || set_env KAZAMI_PUBLIC_URL "$url"
    [ "$tls" = "$(env_of KAZAMI_TLS)" ] || set_env KAZAMI_TLS "$tls"
  fi
  [ -z "$smart" ] || [ "$(env_of KAZAMI_SMART)" = true ] || set_env KAZAMI_SMART true
  [ -z "$actions" ] || [ "$(env_of KAZAMI_ACTIONS)" = true ] || set_env KAZAMI_ACTIONS true
  write_compose
  fetch

  say "Starting the hub at $url"
  compose up -d hub --quiet-pull >/dev/null 2>&1 || compose up -d hub || fail "the hub did not start"
  wait_for "$wait_ready" hub_ready || {
    compose logs --tail 20 hub >&2 || true
    fail "the hub does not answer, its last messages are above" "Run the script again when the reason is gone: nothing is lost"
  }
  pin=
  if [ "$tls" = --tls-self-signed ]; then pin=$(compose exec -T hub kazami-hub tls-pin | tr -d '\r'); fi
  [ "$pin" = "$(env_of KAZAMI_HUB_PIN)" ] || set_env KAZAMI_HUB_PIN "$pin"
  compose up -d >/dev/null 2>&1 || compose up -d || fail "the agent did not start"

  trouble=
  if [ "$tls" = --tls-autocert ]; then
    say "Waiting for a certificate from Let's Encrypt"
    wait_for "$wait_certificate" certificate_ready || trouble=1
  fi

  link=$(compose exec -T hub kazami-hub setup-code 2>/dev/null | tr -d '\r' | sed -n 's/.*\(https:\/\/[^ ]*\/setup#[^ ]*\).*/\1/p' | head -n1 || true)
  say ""
  if [ -z "$again" ]; then
    say "────────────────────────────────────────────────────────────────"
    say "Save this key somewhere else, for example in a password manager:"
    say ""
    say "  $(env_of KAZAMI_SECRET_KEY)"
    say ""
    say "Passwords, tokens and backups cannot be read without it. It is also"
    say "in $dir/.env and will not be shown again."
    say "────────────────────────────────────────────────────────────────"
    if interactive; then ask "Press Enter when it is saved "; fi
    say ""
  fi
  if [ -n "$trouble" ]; then
    say "There is no certificate yet, browsers will not open the hub."
    say "Check that $url leads to this server and that ports 80 and 443 are open to the"
    say "internet, also in the firewall of your provider. The hub keeps trying itself."
    say "What it says: cd $dir && docker compose logs hub"
    say ""
  fi
  if [ "$tls" = --tls-self-signed ]; then
    say "The hub has signed its certificate itself, so the browser will warn you once."
    say ""
  fi
  if [ -n "$link" ]; then
    say "Open this link to finish. It works for 24 hours:"
    say ""
    say "  $link"
  else
    say "Done: $url"
  fi
  say ""
}

# The last line: a script that was cut on the way does nothing.
main "$@"
