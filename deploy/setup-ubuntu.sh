#!/usr/bin/env bash
# Run from the extracted amd64 release, as root. Fresh installs only.
set -euo pipefail
cd "$(dirname "$0")"
. /etc/os-release
[[ $EUID == 0 && $ID == ubuntu && $(uname -m) == x86_64 && -d /run/systemd/system && -e /sys/fs/cgroup/cgroup.controllers ]] || { echo "Requires Ubuntu amd64 with systemd and cgroup v2. Use sudo."; exit 1; }
dpkg --compare-versions "$VERSION_ID" ge 24.04 || { echo "Use Ubuntu 24.04 or later"; exit 1; }
root=/var/lib/owpengram
user=owpengram
as_user(){
 local uid
 uid=$(id -u "$user")
 runuser -u "$user" -- env XDG_RUNTIME_DIR="/run/user/$uid" DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$uid/bus" "$@"
}
probe(){
 local controllers c
 controllers=$(cat "/sys/fs/cgroup/user.slice/user-$(id -u "$user").slice/user@$(id -u "$user").service/cgroup.controllers")
 for c in cpu memory pids; do
  [[ " $controllers " == *" $c "* ]] || { echo "Missing $c delegation for user manager"; return 1; }
 done
 (cd "$root" && as_user ./bin/worker-check)
}
if [[ ${1:-} == check ]]; then probe; exit; fi
[[ -x bin/worker-check && -x bin/owpengram-server && -x bin/owpengram-admin-panel && -x owpengram-ctl ]] || { echo "Extract the complete release first"; exit 1; }
if [[ -e $root || -e $root/.env ]] || id "$user" &>/dev/null; then echo "Existing account or installation. Refusing to overwrite."; exit 1; fi
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends postgresql ffmpeg bubblewrap python3 nodejs dbus-user-session openssl curl ca-certificates
systemctl start postgresql
pg(){ (cd / && runuser -u postgres -- "$@"); }
[[ -z $(pg psql -Atqc "SELECT 1 FROM pg_roles WHERE rolname='owpengram' UNION SELECT 1 FROM pg_database WHERE datname='owpengram'") ]] || { echo "Database or role already exists"; exit 1; }
useradd --create-home --home-dir "$root" --shell /usr/sbin/nologin "$user"
chmod 700 "$root"
pg createuser --no-superuser --no-createdb --no-createrole "$user"
pg createdb -O "$user" "$user"
install -d "$root/bin"
install -m755 bin/* "$root/bin/"
install -m755 owpengram-ctl "$root/"
install -m644 .env.example "$root/"
cp -R data "$root/"
mkdir -p "$root/data/botvm"
echo native > "$root/data/botvm/backend"
chown -R "$user:$user" "$root/data"
umask 077
sed -E '/^TELESRV_(POSTGRES_DSN|POSTGRES_MODE|LISTEN|ADMIN_UI_ADDR|PUBLIC_LINK_WEB_ADDR|POSTGRES_MIN_CONNS|POSTGRES_MAX_CONNS|DEV_AUTH_CODE|TURN_ENABLE|SFU_ENABLE|LIVESTREAM_ENABLE|ADMIN_UI_PASSWORD|ADMIN_SESSION_KEY|ADMIN_API_TOKEN|ADMIN_API_ADDR|SERVERLESS_ENABLED)=/d' .env.example >"$root/.env"
cat >>"$root/.env" <<ENV
TELESRV_POSTGRES_MODE=external
TELESRV_POSTGRES_DSN=postgresql://owpengram@/owpengram?host=/var/run/postgresql&sslmode=disable
TELESRV_POSTGRES_MIN_CONNS=2
TELESRV_POSTGRES_MAX_CONNS=16
TELESRV_LISTEN=127.0.0.1:2398
TELESRV_PUBLIC_LINK_WEB_ADDR=127.0.0.1:2401
TELESRV_ADMIN_API_ADDR=127.0.0.1:2599
TELESRV_ADMIN_UI_ADDR=127.0.0.1:2600
TELESRV_ADMIN_API_TOKEN=$(openssl rand -hex 32)
TELESRV_ADMIN_SESSION_KEY=$(openssl rand -hex 32)
TELESRV_ADMIN_UI_PASSWORD=$(openssl rand -hex 18)
TELESRV_DEV_AUTH_CODE=$(python3 -c 'import secrets; print(10000+secrets.randbelow(90000))')
TELESRV_TURN_ENABLE=false
TELESRV_SFU_ENABLE=false
TELESRV_LIVESTREAM_ENABLE=false
TELESRV_SERVERLESS_ENABLED=false
ENV
chown "$user:$user" "$root/.env"
mkdir -p "$root/.config/systemd/user"
cat >"$root/.config/systemd/user/owpengram.service" <<UNIT
[Unit]
Description=OwpenGram
[Service]
WorkingDirectory=$root
ExecStart=$root/owpengram-ctl run
ExecStop=$root/owpengram-ctl stop
Restart=on-failure
RestartSec=10
UMask=0077
[Install]
WantedBy=default.target
UNIT
chown -R "$user:$user" "$root/.config"
umask 022
drop=/etc/systemd/system/user@$(id -u "$user").service.d
mkdir -p "$drop"
printf '[Service]\nDelegate=cpu memory pids\n' > "$drop/worker.conf"
systemctl daemon-reload
loginctl enable-linger "$user"
systemctl start "user@$(id -u "$user").service"
as_user systemctl --user daemon-reload
if ! probe; then echo "Worker check failed. Keep hosting off and see README.md."; fi
as_user systemctl --user enable --now owpengram.service
for i in {1..120}; do
 if curl -fs --max-time 2 http://127.0.0.1:2599/healthz >/dev/null && curl -fs --max-time 2 http://127.0.0.1:2600/ >/dev/null; then
 echo "Ready. Access port 2600 via SSH. Read TELESRV_ADMIN_UI_PASSWORD from $root/.env locally."
 exit 0
 fi
 sleep 1
done
echo 'Startup incomplete. Check journalctl --user-unit=owpengram.service and /var/lib/owpengram/logs.'
exit 1
