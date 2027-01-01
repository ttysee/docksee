# Changelog

## 0.2.0

- `--manage` (`-m`): restart (`R`), stop (`d`, type the name to confirm) and start (`e`) the selected container, and clean up (`c`) unused images, build cache and unused volumes (a volume needs its name). Every change is confirmed and nothing is forced. After a start or restart docksee looks whether the container stays up. Without `--manage` nothing changed: the keys do not exist and only GET requests are sent.
- *Events* panel: containers that stopped, started, were restarted, replaced or removed, restart loops, health, and your own changes, since docksee started. Kept in memory only.
- `--json`: the same as `--status` for scripts.
- Fixed: every press of `r` started one more series of disk measurements in the background.
- CI: an integration test restarts, stops, starts and cleans up on a real Docker (`make integration`).
- The demo moved to `docs/`, its script to `scripts/demo/`, as in the other ttysee tools.

## 0.1.0

First public version. It only reads.

- A dashboard of all containers: state, health, restarts, logs, rights and published ports, those with problems first.
- Needs attention: restart loops, unhealthy containers, containers killed for lack of memory, crashes, ports of databases that other machines can reach, privileged containers, containers that can reach `docker.sock`, a full disk. As notes: unused images and volumes, containers that start as root, containers that do not start after a reboot, logs without a size limit.
- Ports: which ones are open on every address and which ones only on this machine.
- Disk: images, volumes, build cache and free space, and how much of it no container uses.
- `--status` prints one reading. `--check` does the same and sets the exit status for scripts and cron: 0 no warnings, 1 warnings, 2 Docker could not be read.
- Releases: archives and a `.deb` for amd64 and arm64, an SBOM for each archive, and a signed `checksums.txt`.
