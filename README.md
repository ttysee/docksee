<div align="center">

# docksee

**See what is wrong with your Docker containers at a glance. Nothing changes unless you say so.**

[![CI](https://github.com/ttysee/docksee/actions/workflows/ci.yml/badge.svg)](https://github.com/ttysee/docksee/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ttysee/docksee?sort=semver&color=60A5FA)](https://github.com/ttysee/docksee/releases)
[![License: MIT](https://img.shields.io/github/license/ttysee/docksee?color=60A5FA)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/ttysee/docksee?color=60A5FA)](go.mod)
![Platform: Linux](https://img.shields.io/badge/platform-linux-60A5FA)
![Default mode: read-only](https://img.shields.io/badge/default-read--only-60A5FA)
[![Signed releases](https://img.shields.io/badge/releases-signed%20with%20cosign-60A5FA)](#verifying-a-download)

[Quick start](#quick-start) · [Principles](#principles) · [Install](#install) · [Usage](#usage) · [Modes](#modes) · [What docksee changes](#what-docksee-changes) · [Limitations](#limitations)

<img src="docs/demo.gif" alt="docksee --manage: a list of containers with the broken ones on top, a container in a restart loop is stopped and an unused image deleted, next to what needs attention, who can reach the published ports and what takes space on the disk" width="860">

</div>

A Linux terminal UI that shows which containers are broken, which ports other machines can reach and what takes space on the disk. It only reads, unless you start it with `--manage`: then it can restart, stop and start containers and delete what no container uses, each after you confirm it.

## At a glance

| You want to know | docksee shows |
| --- | --- |
| What is broken? | Restart loops, unhealthy containers, containers killed for lack of memory, crashes, containers that will not start after a reboot |
| What can others reach? | Every published port: on every address, on one address, or only from this machine. Ports that databases usually use are marked red |
| Who has too many rights? | Privileged containers, containers that can reach `docker.sock`, containers that start as root |
| What takes the space? | Images and volumes that no container uses, build cache, logs without a size limit, free space |
| What changed while I was looking? | *Events*: containers that stopped, started, were restarted, replaced or removed, and their health, since docksee started |
| Can I restart a container or clean up? | Yes, but only if you start it with `-m`. Every change is confirmed and nothing is forced |
| Can I use it in a script? | `--status` for a table, `--json` for scripts, `--check` for cron: the exit status says if anything is wrong |

## Quick start

```sh
curl -fsSL https://raw.githubusercontent.com/ttysee/docksee/main/install.sh | sh   # install
sudo docksee                                                                       # look (read-only)
sudo docksee -m                                                                    # also restart, stop, start, clean up
```

## Principles

- **It looks; it does not change.** Without `--manage`, docksee sends only GET requests to Docker. A test presses every key and checks what arrives at the socket.
- **You switch management on, not the program.** `--manage` is given at launch; there is no key that turns it on later. Every change is confirmed; stopping a container and deleting a volume ask you to type the name.
- **Nothing is hidden.** [What docksee changes](#what-docksee-changes) lists every request that changes something.
- **An overview, not monitoring.** It shows the state now. It keeps no history, has no background service and makes no network connections of its own.
- **Honest limits.** [Limitations](#limitations) says what it does not do.
- **Checkable.** Releases are signed ([how to verify](#verifying-a-download)), and the promises above are covered by tests.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/ttysee/docksee/main/install.sh | sh
```

On Debian and Ubuntu you can use the `.deb` from the [Releases](https://github.com/ttysee/docksee/releases) page instead (amd64 and arm64). It also installs the manual, `man docksee`:

```sh
sudo apt install ./docksee_<version>_amd64.deb
```

Or build from source (Go version specified in `go.mod`):

```sh
git clone https://github.com/ttysee/docksee && cd docksee
make install
```

## Usage

```sh
sudo docksee                       # the dashboard, read-only
sudo docksee --status              # print one reading and exit
sudo docksee --json                # the same as JSON, for scripts
sudo docksee --check >/dev/null    # exit status 0 if there are no warnings, 1 if there are
sudo docksee -m                    # short for --manage
docksee --socket /path/docker.sock # another socket
```

Without `sudo` it works for users in the `docker` group, but cannot see how big the logs are. `docksee --help` prints this in short, and `?` inside the dashboard shows the keys and what the panels mean.

`--status`, `--json` and `--check` only read, so they cannot be combined with `--manage`. Sizes in the JSON are in bytes:

```sh
sudo docksee --json | jq -r '.attention[] | select(.level == "warning") | .container + ": " + .text'
```

### In a script or cron

`--check` is `--status` with an exit status that says whether anything is wrong:

| Exit status | Meaning |
| --- | --- |
| 0 | no warnings (notes, such as an unused image, are not warnings) |
| 1 | there are warnings |
| 2 | Docker could not be read, or the command line is wrong |

```sh
# nightly: mail the report only when there is something to say
docksee --check > /tmp/docksee.txt || mail -s "docker on $(hostname)" you@example.com < /tmp/docksee.txt
```

docksee remembers nothing between runs and sends nothing itself; what to do with the result is up to your script.

### What the screen shows

- **Containers:** all of them, stopped ones too, those with problems on top. The dot is red for a warning, yellow for a note, green for running without either, grey for stopped.
- **Details:** image, compose project, state and health, restarts and restart policy, logs, rights, ports.
- **Needs attention:**
  - warnings: restart loops (restarting now, or 3 restarts and up for less than 10 minutes), unhealthy containers with what the check said, containers killed for lack of memory, crashes, database ports that other machines can reach, privileged containers, containers that can reach `docker.sock`, a log over 1 GiB without a limit, less than 10 % free where Docker keeps its data;
  - notes: unused volumes and images, containers that start as root, containers that do not start after a reboot, logs without a size limit, paused containers, containers on the host's network, one-off jobs that failed.
- **Ports:** who can reach every published port, the most open first.
- **Disk:** images, volumes, build cache and free space.
- **Events** (only when there are some, from 80 columns and 21 lines): what changed since docksee started. Kept in memory only.

Containers are read every 5 seconds. Docker has to measure every volume to tell the sizes, so they are read at the start, every 10 minutes, after a change and on `r`.

## Modes

### Overview (default, read-only)

Everything above. The keys that change things do not exist in this mode, and the title says `read-only`.

### Manager (`--manage`)

The title says `manage`, and four more keys work: `R` restarts the selected container, `d` stops it, `e` starts it, and `c` lists what can be cleaned up. Each asks first and says what will happen.

After a start or restart docksee looks two seconds later whether the container is still running. If it stopped again, it says so, with the exit code.

## What docksee changes

Without `--manage`, nothing. With `--manage`, only these actions change anything, each after you confirm it:

| Action | Confirm with | Request to Docker | Like |
|--------|--------------|-------------------|------|
| Restart (`R`) | `y` | `POST /containers/<id>/restart` | `docker restart` |
| Stop (`d`) | the container's name | `POST /containers/<id>/stop` | `docker stop` |
| Start (`e`) | `y` | `POST /containers/<id>/start` | `docker start` |
| Delete all unused images (`c`) | `y` | `DELETE /images/<name>` for each one listed | `docker rmi` |
| Delete the build cache (`c`) | `y` | `POST /build/prune?all=true` | `docker builder prune -a` |
| Delete one unused volume (`c`) | the volume's name | `DELETE /volumes/<name>` | `docker volume rm` |

Images can be pulled or built again. **A deleted volume is gone with its data**, and after `docker compose down` the volume of a database looks unused too.

docksee does not delete containers or networks, does not edit compose files and does not create containers. A container started with `--rm` is deleted by Docker itself when it stops; the question says so.

## Protection against mistakes

- Nothing is forced: a volume or image that a container uses is refused by Docker, and docksee shows what it said.
- Before each change docksee checks that the container, image or volume is still the one you saw, not a new one with the same name.
- A question is cancelled if its container disappears while it is open.
- When other containers use the network of the one you stop or restart, the question names them.
- Paused containers and containers of Swarm services are not changed.
- While a change runs, keys wait.
- Names and texts from Docker are drawn with control characters replaced by `?`, so a container cannot send commands to your terminal.

## Keys

| Key | Overview | Manager |
|-----|---------|---------|
| ↑/↓, j/k | Select container | Select container |
| PgUp/PgDn, g/G | Page / jump | Page / jump |
| ? or h | Help | Help |
| / | Search by name, image, project, state or port | Search |
| f | Only containers that need attention | Only containers that need attention |
| s | Change the order | Change the order |
| r | Read again | Read again |
| q | Quit | Quit |
| R | — | Restart |
| d | — | Stop |
| e | — | Start |
| c | — | Clean up |

## Limitations

- Linux only, for Docker on the same machine. Podman is not tested.
- "Every address" means that Docker accepts connections on all addresses, past ufw. Whether a firewall at your provider stops them, docksee cannot see.
- Ports of containers on the host's network and of Swarm services are not listed.
- A database port is recognised by its number only.
- "As root" is about the first process. Some images switch to another user later; docksee does not see that.
- It does not show logs or the use of CPU and memory: `docker logs` and `docker stats` do.
- Events that begin and end between two readings are not seen.
- Access to the Docker socket is as powerful as root, whatever the program does with it.

See [SECURITY.md](SECURITY.md) to report a problem.

## Verifying a download

`install.sh` checks the SHA256 of the archive against `checksums.txt` for you. For a manual download, `checksums.txt` is signed with cosign by the release workflow. Download `checksums.txt`, `checksums.txt.sigstore.json` and your file into one directory, then:

```sh
cosign verify-blob \
  --certificate-identity 'https://github.com/ttysee/.github/.github/workflows/release-go.yml@refs/heads/main' \
  --certificate-github-workflow-repository 'ttysee/docksee' \
  --certificate-github-workflow-ref 'refs/tags/v0.1.0' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  --bundle checksums.txt.sigstore.json checksums.txt
sha256sum --check --ignore-missing checksums.txt
```

Use the tag of the release you downloaded in place of `v0.1.0`. Releases are built by the shared ttysee release workflow, so the signing identity is that workflow; the two `--certificate-github-workflow-*` options check that it ran for this repository and this tag. `apt` does not check a `.deb` installed from a file, so this is the check that covers it.

## Development

```sh
make check
make cover
```

`make integration` restarts, stops, starts and cleans up on a real Docker. It touches only what it made itself. CI runs it too. The other tests use a fake Docker socket and need no root.

The demo is made with [vhs](https://github.com/charmbracelet/vhs) from `scripts/demo/`.

## Part of ttysee

docksee is one of the [ttysee](https://ttysee.de) tools: small terminal UIs that show the state of a
service on a Linux server and change nothing unless you say so. Each tool
answers one question, reads by default, runs no background service and makes
no network connections of its own.

See also: [wgsee](https://github.com/ttysee/wgsee) (WireGuard) · [ngxsee](https://github.com/ttysee/ngxsee) (nginx) · [ttysee.de](https://ttysee.de)

## License

[MIT](LICENSE)

---

Docker is a trademark of Docker, Inc. docksee is an independent project and is not affiliated with or endorsed by Docker, Inc.
