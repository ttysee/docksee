<div align="center">

# docksee

**See what is wrong with your Docker containers at a glance. It only reads.**

[![CI](https://github.com/ttysee/docksee/actions/workflows/ci.yml/badge.svg)](https://github.com/ttysee/docksee/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ttysee/docksee?sort=semver&color=60A5FA)](https://github.com/ttysee/docksee/releases)
[![License: MIT](https://img.shields.io/github/license/ttysee/docksee?color=60A5FA)](LICENSE)
![Platform: Linux](https://img.shields.io/badge/platform-linux-60A5FA)
![Read-only](https://img.shields.io/badge/mode-read--only-60A5FA)
[![Signed releases](https://img.shields.io/badge/releases-signed%20with%20cosign-60A5FA)](#verifying-a-download)

<img src="demo/demo.gif" alt="docksee: a list of containers with the broken ones on top, what needs attention, who can reach the published ports and what takes space on the disk" width="860">

</div>

| You want to know | docksee shows |
| --- | --- |
| What is broken? | Restart loops, unhealthy containers, containers killed for lack of memory, crashes, containers that will not start after a reboot |
| What can others reach? | Every published port: on every address, on one address, or only from this machine. Ports that databases usually use are marked red |
| Who has too many rights? | Privileged containers, containers that can reach `docker.sock`, containers that start as root |
| What takes the space? | Images and volumes that no container uses, build cache, logs without a size limit, free space |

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
sudo docksee
```

Without `sudo` it works for users in the `docker` group, but cannot see how big the logs are. Press `?` for the keys.

### In a script or cron

`--check` prints one reading and exits with 0 (no warnings), 1 (warnings) or 2 (Docker could not be read). Notes do not count. `--status` prints the same and exits with 0.

```sh
docksee --check >/dev/null || echo "Docker needs a look"
```

## What it does to your machine

- It sends only GET requests to `/var/run/docker.sock`. A test presses every key and checks that.
- It does not read environment variables of containers.
- It keeps nothing, sends nothing anywhere and runs no other program.

## Limits

- "Every address" means that Docker accepts connections on all addresses, past ufw. Whether a firewall at your provider stops them, docksee cannot see.
- Ports of containers on the host's network and of Swarm services are not listed.
- A "database port" is recognised by its number only.
- "As root" is about the first process. Some images switch to another user later; docksee does not see that.
- Measuring the disk can take Docker a while, so it happens at the start, every 10 minutes and on `r`.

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

## Not here yet

`--json`, an events panel, and `--manage` (restart, stop and clean up, each after you confirm it).

## Part of ttysee

docksee is one of the [ttysee](https://github.com/ttysee) tools: see what your infrastructure is doing. Look first. Change only when you say so.

Docker is a trademark of Docker, Inc. docksee is an independent project and is not affiliated with or endorsed by Docker, Inc.

MIT, see [LICENSE](LICENSE).
