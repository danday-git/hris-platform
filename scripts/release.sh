#!/usr/bin/env bash
set -euo pipefail
test -s app/build/web/index.html
test -r /etc/rukuno/runtime.env
test -r /etc/rukuno/migrate.env
compose=(docker compose -p rukuno --env-file /etc/rukuno/compose.env -f deploy/docker-compose.prod.yml)
"${compose[@]}" config -q
"${compose[@]}" build api proxy
"${compose[@]}" up -d --wait postgres redis
"${compose[@]}" run --rm --no-deps --env-from-file /etc/rukuno/migrate.env --entrypoint rukuno-migrate api up
"${compose[@]}" up -d --wait --wait-timeout 120 api
"${compose[@]}" up -d --no-deps --force-recreate proxy
domain=$(sed -n 's/^RUKUNO_DOMAIN=//p' /etc/rukuno/compose.env)
curl -fsS --retry 8 --retry-all-errors --max-time 10 "https://$domain/readyz" | grep -q '"ready"'
