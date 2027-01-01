# Security

docksee reads from the Docker socket, usually as root. Access to that socket is
as powerful as root, so please report security problems privately.

## Reporting a vulnerability

Use GitHub's private reporting: open the repository's **Security** tab and
choose **Report a vulnerability**. Please do not open a public issue for it.

Include the version (`docksee --version`), the version of Docker, how you run
docksee, and the steps to reproduce.

## What docksee does and does not do

- Without `--manage` it sends only GET requests to the Docker socket. There is
  one function that sends them, and its method is fixed. A test presses every
  key and checks what arrives at the socket.
- With `--manage` it can restart, stop and start a container and delete unused
  images, volumes and build cache, each after you confirm it. The code for that
  is only in `internal/manage`; a test checks that no other package can send
  anything but GET, and that nothing is ever forced.
- It makes no network connections, starts no other program and writes no files.
- Docker's answer about a container includes its environment variables. docksee
  does not decode, show or keep them.
- It looks at the size of a container's log file, never at what is in it. The
  output of the last failed health check is shown.
- Names and texts from Docker are cleaned of control characters before they are
  drawn.
- It cannot tell whether a firewall outside this machine closes a port, and it
  recognises database ports by their number only.
