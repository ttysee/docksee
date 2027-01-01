# docksee (prototype)

**See what is wrong with your Docker containers at a glance. It only reads.**

`docksee` is a working name. Linux only.

![docksee](demo/demo.png)

| You want to know | docksee shows |
| --- | --- |
| What is broken? | Restart loops, unhealthy containers, containers killed for lack of memory, crashes, containers that will not start after a reboot |
| What can others reach? | Every published port: on every address, on one address, or only from this machine. Ports that databases usually use are marked red |
| Who has too many rights? | Privileged containers, containers that can reach `docker.sock`, containers that start as root |
| What takes the space? | Images and volumes that no container uses, build cache, logs without a size limit, free space |

## Run

```sh
go build -o docksee .
sudo ./docksee
```

For cron, `--check` prints one reading and exits with 0 (no warnings), 1 (warnings) or 2 (Docker could not be read). Notes do not count. `--status` prints the same and exits with 0.

```sh
docksee --check
```

Without `sudo` it works for users in the `docker` group, but cannot see how big the logs are.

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

## Not here yet

`--json`, `--manage`, the events panel.

MIT, see [LICENSE](LICENSE).
