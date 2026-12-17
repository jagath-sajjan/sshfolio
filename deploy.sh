#!/usr/bin/env bash
set -euo pipefail

# Deploy sshfolio to the VM.
# Usage:
#   ./deploy.sh                 # uses defaults below
#   VM_HOST=4.213.37.240 VM_KEY=~/.ssh/sshfolio-rg_key.pem ./deploy.sh

VM_HOST="${VM_HOST:-4.213.37.240}"
VM_USER="${VM_USER:-sshfoliovm}"
VM_KEY="${VM_KEY:-$HOME/.ssh/sshfolio-rg_key.pem}"
REMOTE_DIR="${REMOTE_DIR:-~/sshfolio}"
CONTAINER="${CONTAINER:-sshfolio}"
IMAGE="${IMAGE:-sshfolio:latest}"
PORT="${PORT:-22097}"

SSH_OPTS=(-i "$VM_KEY" -o StrictHostKeyChecking=accept-new)

echo "==> Building Linux binary locally"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -p 1 -ldflags="-s -w" -o app .

echo "==> Syncing files to $VM_USER@$VM_HOST:$REMOTE_DIR"
ssh "${SSH_OPTS[@]}" "$VM_USER@$VM_HOST" "mkdir -p $REMOTE_DIR"
# Sync only what the runtime image needs.
rsync -avz --delete \
  -e "ssh -i $VM_KEY -o StrictHostKeyChecking=accept-new" \
  --exclude '.git' \
  --exclude '.ssh/' \
  --exclude '*.pem' \
  --exclude 'Nasa outreach attendance.docx' \
  --exclude 'sshfolio' \
  --include 'Dockerfile.runtime' \
  --include 'app' \
  --include 'data/***' \
  --exclude '*' \
  ./ "$VM_USER@$VM_HOST:$REMOTE_DIR/"

echo "==> Building and restarting container on VM"
ssh "${SSH_OPTS[@]}" "$VM_USER@$VM_HOST" "bash -s" <<EOF
set -euo pipefail
cd $REMOTE_DIR
# Stale .dockerignore from older deploys can exclude the prebuilt binary.
rm -f .dockerignore
docker build -f Dockerfile.runtime -t $IMAGE .
sudo mkdir -p /opt/sshfolio-keys
if [ ! -f /opt/sshfolio-keys/id_ed25519 ]; then
  sudo ssh-keygen -t ed25519 -f /opt/sshfolio-keys/id_ed25519 -N ""
  sudo chmod 600 /opt/sshfolio-keys/id_ed25519
fi
sudo docker rm -f $CONTAINER >/dev/null 2>&1 || true
sudo docker run -d --name $CONTAINER --restart unless-stopped \
  -p ${PORT}:${PORT} \
  -v /opt/sshfolio-keys:/app/.ssh \
  --env-file /etc/sshfolio/env \
  -e PORT=${PORT} \
  $IMAGE
sleep 2
sudo docker ps --filter name=$CONTAINER --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'
sudo docker logs --tail 20 $CONTAINER
EOF

echo "==> Done. Test: ssh -p $PORT ssh.jagath.work"
