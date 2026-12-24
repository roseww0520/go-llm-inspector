#!/usr/bin/env bash
# Compatible with macOS Bash 3.2. Secrets never go into command arguments.
set -euo pipefail
set +x
cd "$(dirname "$0")/.."
umask 077
export MSYS_NO_PATHCONV=1
case "${1:-}" in
  ""|--password-stdin|--check) ;;
  *) echo 'Usage: bash scripts/setup.sh [--check|--password-stdin]' >&2; exit 2 ;;
esac
if [[ ${1:-} == --password-stdin ]]; then exec 3<&0 </dev/null; fi
fail() { echo "$1" >&2; exit 1; }
compose() { docker compose --env-file .env -f compose.yaml "$@"; }
command -v docker >/dev/null || fail 'Install Docker and Docker Compose first.'
[[ "$(docker info --format '{{.OSType}}')" == linux ]] || fail 'Start the Docker Linux engine.'
docker compose version
if [[ ! -e .env ]]; then
  [[ ${1:-} != --check ]] || fail 'Missing .env. Run setup first.'
  tmp=$(mktemp .env.setup.XXXXXX)
  trap 'rm -f -- "$tmp"' EXIT
  generated=0
  while IFS= read -r line || [[ -n "$line" ]]; do
    line=${line%$'\r'}
    case "$line" in
      DB_PASSWORD=|MYSQL_ROOT_PASSWORD=|JWT_SECRET=|REDIS_PASSWORD=)
        secret=$(od -An -N32 -tx1 /dev/urandom | tr -d '[:space:]')
        [[ ${#secret} == 64 ]] || fail 'Random generation failed.'
        line="$line$secret"
        generated=$((generated+1))
        ;;
    esac
    printf '%s\n' "$line"
  done < .env.example > "$tmp"
  [[ $generated == 4 ]] || fail 'Check .env.example.'
  ln "$tmp" .env || fail 'Could not create .env without overwriting an existing file.'
  echo 'Created .env with four independent secrets.'
else
  echo 'Keeping existing .env.'
fi
compose config --quiet
ports=' '
check_port() {
  local service=$1 key=$2 default=$3 inner=$4 port
  port=${!key:-}
  if [[ -z $port ]]; then
    port=$(awk -F= -v k="$key" '{gsub(/[[:space:]]/,"",$1); if($1==k){sub(/#.*/,"",$2);gsub(/[[:space:]"\047]/,"",$2);v=$2}} END{print v}' .env)
  fi
  port=${port:-$default}
  [[ $port =~ ^[1-9][0-9]{0,4}$ && $port -le 65535 ]] || fail "Invalid $key."
  [[ $ports != *" $port "* ]] || fail "Duplicate port $port ($key)."
  ports="$ports$port "
  if (exec 9<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
    [[ "$(compose port "$service" "$inner" 2>/dev/null || true)" == "127.0.0.1:$port" ]] || fail "Port $port in use. Change $key in .env."
  fi
  if [[ $service == web ]]; then web_port=$port; fi
}
check_port web WEB_PORT 8088 80
check_port api HTTP_PORT 8080 8080
check_port mysql MYSQL_HOST_PORT 3307 3306
check_port redis REDIS_HOST_PORT 6380 6379
check_port mock MOCK_PORT 9090 9090
echo 'Configuration and ports checked.'
[[ ${1:-} != --check ]] || exit 0
command -v curl >/dev/null || fail 'Install curl for the readiness check.'
compose build api web mock </dev/null
compose up -d --wait --wait-timeout 180 mysql redis mock </dev/null
compose run --rm --no-deps -T --entrypoint /migrate api up </dev/null
if [[ ${1:-} == --password-stdin ]]; then
  compose run --rm --no-deps -T --entrypoint /admin api setup <&3
else
  [[ -t 0 ]] || fail 'Use a terminal or --password-stdin.'
  compose run --rm --no-deps --entrypoint /admin api setup
fi
compose up -d --wait --wait-timeout 180 api web
url="http://127.0.0.1:$web_port"
curl --noproxy '*' -fsS --max-time 10 "$url/ready" >/dev/null
echo "Ready at $url. New installations use admin and your chosen password."
