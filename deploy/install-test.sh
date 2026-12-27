#!/bin/sh
# Test of deploy/install.sh on a clean server: a container with its own Docker, so nothing on this machine changes.
# A taken port stops the script, then: install, setup, the server sends data, a second run keeps the key and the data,
# --smart and --actions give the agent more rights and later runs keep them.
# Usage: sh deploy/install-test.sh [hub image] [agent image]
set -eu

hub_image=${1:-kazami-hub:dev}
agent_image=${2:-kazami-agent:dev}
name=kazami-install-$$
export MSYS_NO_PATHCONV=1 # Git Bash must not change paths inside of the container

fail() { echo "FAIL: $*" >&2; docker exec "$name" sh -c 'docker logs --tail 30 kazami-hub; docker logs --tail 30 kazami-agent' >&2 2>/dev/null || true; exit 1; }
trap 'docker rm -f -v "$name" >/dev/null 2>&1 || true' EXIT

docker run -d --privileged --name "$name" --hostname web-01 docker:dind >/dev/null
in_server() { docker exec "$name" sh -c "$1"; }
in_server 'for _ in $(seq 60); do docker info >/dev/null 2>&1 && exit; sleep 1; done; exit 1' || fail "Docker in the container did not start"
in_server 'command -v curl >/dev/null || apk add -q curl' || fail "no curl in the container"
docker save "$hub_image" "$agent_image" | docker exec -i "$name" docker load -q >/dev/null
docker exec -i "$name" sh -c 'cat >/install.sh' <"$(dirname "$0")/install.sh"

# As people run it: the script comes through a pipe and nobody answers.
install() { in_server "cat /install.sh | KAZAMI_HUB_IMAGE=$hub_image KAZAMI_AGENT_IMAGE=$agent_image sh -s -- $*"; }

docker exec -d "$name" nc -lk -p 443
sleep 1
if out=$(install 2>&1); then fail "installed over a taken port"; fi
echo "$out" | grep -q 'port 443 is taken' || fail "a taken port is not explained: $out"
in_server '[ ! -e /opt/kazami ]' || fail "a failed check left files"
in_server 'pkill nc'

started=$(date +%s)
# In a cloud the script takes the public address and waits for Let's Encrypt, which cannot reach this container.
address=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$name")
out=$(install --address "$address") || fail "the installation failed: $out"
link=$(echo "$out" | sed -n 's|^ *\(https://.*/setup#.*\)$|\1|p')
[ -n "$link" ] || fail "no link with the code"
[ "$(in_server 'stat -c %a /opt/kazami/.env')" = 600 ] || fail ".env can be read by others"
echo "$out" | grep -qF "$(in_server 'sed -n s/^KAZAMI_SECRET_KEY=//p /opt/kazami/.env')" || fail "the key was not shown"
before=$(in_server 'md5sum /opt/kazami/.env')

in_server 'docker cp -q kazami-hub:/var/lib/kazami/certs/hub.crt /hub.crt' || fail "no file of the certificate"
base=${link%/setup#*}/api/v1
api() { in_server "curl -fsS --cacert /hub.crt -b /jar -c /jar -H 'Content-Type: application/json' -X $1 ${3:+-d '$3'} $base$2"; }
api POST /setup/verify "{\"code\":\"${link#*#}\"}" >/dev/null || fail "the code from the link does not work"
api POST /setup/apply '{"org":{"name":"Acme","slug":"acme","timezone":"UTC","timeFormat":"24"},"owner":{"name":"Olha","email":"olha@example.com","password":"install-test-password","lang":"en"}}' |
  grep -q '"type":"done"' || fail "the setup failed"

for _ in $(seq 60); do
  hosts=$(api GET /orgs/acme/hosts)
  case $hosts in *'"lastMetricsAt":"'*) break ;; esac
  sleep 1
done
case $hosts in *'"name":"web-01"'*'"lastMetricsAt":"'*) ;; *) fail "the server sends no metrics: $hosts" ;; esac
echo "from the command to the metrics of the server: $(($(date +%s) - started)) s"

out=$(install) || fail "the second run failed: $out"
[ "$before" = "$(in_server 'md5sum /opt/kazami/.env')" ] || fail "the second run changed .env"
echo "$out" | grep -q '^Done: https://' || fail "the second run did not say that the hub is ready: $out"
api GET /orgs/acme/hosts | grep -q '"name":"web-01"' || fail "the second run lost the data"

rights() { in_server "docker inspect -f '{{.HostConfig.CapAdd}} {{.HostConfig.DeviceCgroupRules}} {{.Config.Env}}' kazami-agent"; }
case $(rights) in *SYS_ADMIN* | *KAZAMI_SMART* | *KAZAMI_ACTIONS*) fail "the agent has rights that nobody gave: $(rights)" ;; esac
in_server 'echo KAZAMI_LOGS_ALLOW=/srv/shop/logs >>/opt/kazami/.env'
for option in '--smart --actions' ''; do
  out=$(install $option) || fail "the run with '$option' failed: $out"
  case $(rights) in *SYS_ADMIN*SYS_RAWIO*'b 259:* r'*KAZAMI_SMART=true*) ;; *) fail "no rights to ask disks after '$option': $(rights)" ;; esac
  case $(rights) in *KAZAMI_ACTIONS=true*) ;; *) fail "no permission to control containers after '$option': $(rights)" ;; esac
  case $(rights) in *KAZAMI_LOGS_ALLOW=/srv/shop/logs*) ;; *) fail "the folder of logs from .env is lost after '$option': $(rights)" ;; esac
  [ "$(in_server 'docker inspect -f {{.State.Running}} kazami-agent')" = true ] || fail "the agent does not run with these rights"
done
echo "OK"
