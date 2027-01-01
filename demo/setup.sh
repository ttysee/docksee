#!/bin/sh
# Starts the containers of the demo on a machine you can throw away.
# "setup.sh down" removes them again, with the volumes and the image it made.
set -u
names="shop-web shop-api shop-worker shop-cache report-job metrics blog updater vpn backup"
if [ "${1:-}" = down ]; then
	docker rm -fv $names
	docker volume rm shop-db-old
	docker rmi shop-api:1.3
	exit 0
fi
shop="--label com.docker.compose.project=shop"
docker run -d --name shop-web $shop --restart unless-stopped -p 80:80 -p 443:443 --log-opt max-size=10m nginx:alpine
docker run -d --name shop-api $shop --restart unless-stopped -p 127.0.0.1:3000:80 --log-opt max-size=10m \
	--health-cmd 'echo "connection to shop-db refused"; exit 1' --health-interval 2s --health-retries 2 nginx:alpine
docker run -d --name shop-worker $shop --restart always --log-opt max-size=10m busybox sh -c 'sleep 1; echo "no queue"; exit 1'
docker run -d --name shop-cache $shop --restart unless-stopped -p 6379:6379 redis:7-alpine
docker run -d --name report-job --restart on-failure:1 -m 32m --memory-swap 32m --log-opt max-size=10m busybox sh -c 'tail /dev/zero'
docker run -d --name metrics --user 1000 --restart always -p 127.0.0.1:9090:80 --log-opt max-size=10m --health-cmd true --health-interval 2s busybox sleep 1d
docker run -d --name blog -p 8080:80 nginx:alpine
docker run -d --name updater --restart unless-stopped --log-opt max-size=10m -v /var/run/docker.sock:/var/run/docker.sock:ro busybox sleep 1d
docker run -d --name vpn --restart unless-stopped --log-opt max-size=10m --privileged busybox sleep 1d
docker run --name backup --log-opt max-size=10m busybox true
docker run --rm -v shop-db-old:/d busybox sh -c 'head -c 340000000 /dev/zero > /d/data'
printf 'FROM busybox\nRUN head -c 210000000 /dev/urandom > /app\n' | docker build -q -t shop-api:1.3 -
