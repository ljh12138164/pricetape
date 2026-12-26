# PriceTape Production Deploy (Alibaba Cloud ECS + Baota Nginx)

Mirrors CloudTape's zero-secret-in-repo, forced-command SSH streaming deployment with atomic Baota Nginx vhost sync and automatic rollback.

## Architecture on Beijing ECS
- `/opt/stacks/pricetape/` (`0750 root:root`): holds `.env` (`0600`), synced `compose.yaml`, `active-image`, and `backups/`.
  - `api` (`pricetape-api:sha-<commit>`, `96m`, `127.0.0.1:18091`) connected to the shared PostgreSQL 18 container (`rss-site-postgres-1`) via external network `rss-site_database`.
- `/var/www/pricetape/` (`0755 root:root`): static Astro `dist/` extracted to `releases/<TAG>` with atomic symlink `current` served directly by host Baota Nginx (0 extra web container RAM).
- `/www/server/panel/vhost/nginx/price.ljhboard.cn.conf`: synced automatically under shared lock `/run/lock/ljhboard-nginx.lock`, validated via `/www/server/nginx/sbin/nginx -t` before reload.

## One-Time Server Bootstrap (Run as `root` on ECS)
```bash
# 1. Create dedicated database and role inside the shared PG18 container (replace STRONG_PASSWORD)
docker exec -i rss-site-postgres-1 psql -U postgres <<'SQL'
CREATE ROLE pricetape WITH LOGIN PASSWORD 'STRONG_PASSWORD';
CREATE DATABASE pricetape OWNER pricetape;
SQL

# 2. Create stack & static web directories
install -d -m 750 /opt/stacks/pricetape
install -d -m 755 /var/www/pricetape/releases

# 3. Create least-privilege SSH deploy user
id pricetape-deploy >/dev/null 2>&1 || useradd -m -s /bin/bash pricetape-deploy
install -d -m 700 -o pricetape-deploy -g pricetape-deploy /home/pricetape-deploy/.ssh

# 4. Install forced-command gate, deploy script, and sudoers (auto-synced on future deploys)
install -m 755 deploy/server/deploy-pricetape /usr/local/sbin/deploy-pricetape
install -m 755 deploy/server/pricetape-deploy-gate /usr/local/bin/pricetape-deploy-gate
install -m 440 deploy/server/pricetape-deploy.sudoers /etc/sudoers.d/pricetape-deploy
visudo -cf /etc/sudoers.d/pricetape-deploy

# 5. Restrict SSH key in /home/pricetape-deploy/.ssh/authorized_keys:
# command="/usr/local/bin/pricetape-deploy-gate",no-port-forwarding,no-X11-forwarding,no-agent-forwarding,no-pty ssh-ed25519 AAAA...

# 6. Create /opt/stacks/pricetape/.env (chmod 600):
# DATABASE_URL=postgres://pricetape:STRONG_PASSWORD@rss-site-postgres-1:5432/pricetape?sslmode=disable
# PUBLIC_SITE_URL=https://price.ljhboard.cn
# SCHEDULER_ENABLED=true
```

## GitHub Actions Configuration
1. **Repository Variables** (**Settings -> Secrets and variables -> Actions -> Variables**, read by both `verify` build and `deploy`):
   - `PUBLIC_URL`: `https://price.ljhboard.cn`
   - Optional: `GOOGLE_SITE_VERIFICATION`, `BING_SITE_VERIFICATION`, `BAIDU_SITE_VERIFICATION`
2. **`production` Environment** (**Settings -> Environments -> `production`**, read only by `deploy`):
   - Variable:
     - `DEPLOY_HOST`: ECS IP or hostname
   - Secrets:
     - `DEPLOY_SSH_KEY`: private key matching `/home/pricetape-deploy/.ssh/authorized_keys`
     - `DEPLOY_KNOWN_HOSTS`: output of `ssh-keyscan -H <DEPLOY_HOST>`
