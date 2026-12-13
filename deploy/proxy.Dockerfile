FROM caddy:2-alpine
COPY deploy/Caddyfile /etc/caddy/Caddyfile
COPY app/build/web /srv/rukuno-web
