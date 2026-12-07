# Deployment Rules (`deploy/`)

- Keep `deploy/Caddyfile` and `deploy/nginx.conf` functionally identical and tested in CI.
- Physical port isolation on single-NIC hosts: publish public webhooks on `0.0.0.0:8443:8443` (sole router port forward from WAN `:443`, allowing ONLY `POST /webhooks/bitbucket/{uuid}`), internal UI/API on `<LAN-IP>:443:443` (never forwarded), and metrics on `127.0.0.1:9090:9090`.
- Internal LAN TLS uses ACME DNS-01 (`xcaddy` / `certbot` DNS plugin), a company internal CA cert mount, or Caddy `tls internal`.
- Both proxies must enable HTTP/2 (`http2 on;` in Nginx), preserve `Host $http_host`, stream SSE unbuffered (`proxy_buffering off`, `proxy_cache off`, `proxy_read_timeout 3600s` in Nginx), cap webhooks at `2 MiB`, and mirror `MAX_ATTACHMENT_BYTES` on internal `:443`.
- PostgreSQL 18 mounts its volume at `/var/lib/postgresql` (Debian `postgres:18` image). Distroless app container runs as UID `65532` and uses `/defector healthcheck`.
- Backups: daily `pg_dump --format=custom` with retention pruning (14 daily / 8 weekly / 6 monthly), followed by `restic` attachment sync inside the >=24h blob grace period, plus separate backup of the AES-GCM master key.
- Never commit company hostnames, Bitbucket workspace slugs, certs, or secrets.
