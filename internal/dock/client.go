// Package dock reads the state of Docker and judges it. It talks to the Docker
// socket directly and can send nothing but GET requests: see Client.get, the
// only place in this package that sends anything. What --manage sends is in
// package manage.
package dock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// DefaultSocket is where Docker listens on Linux.
const DefaultSocket = "/var/run/docker.sock"

// maxAPI is the newest API version whose answers docksee knows. Older daemons
// are asked in their own version.
const maxAPI = "1.44"

// Client reads from one Docker socket.
type Client struct {
	socket  string
	http    *http.Client
	prefix  string // "/v1.44", set by Connect
	Version string // the version of the Docker Engine

	rootMapped bool // root in a container is an ordinary user on this machine
}

// errGone means that the object disappeared between two requests.
var errGone = errors.New("not found")

// Connect opens the socket and agrees on an API version.
func Connect(ctx context.Context, socket string) (*Client, error) {
	c := &Client{socket: socket, http: &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}}
	var v struct{ Version, ApiVersion string }
	if err := c.get(ctx, "/version", &v); err != nil {
		return nil, err
	}
	api := maxAPI
	if older(v.ApiVersion, maxAPI) {
		api = v.ApiVersion
	}
	c.prefix, c.Version = "/v"+api, v.Version
	var info struct{ SecurityOptions []string }
	if err := c.get(ctx, "/info", &info); err == nil { // without it, root counts as root
		for _, o := range info.SecurityOptions {
			if strings.HasPrefix(o, "name=rootless") || strings.HasPrefix(o, "name=userns") {
				c.rootMapped = true
			}
		}
	}
	return c, nil
}

// Conn is the connection to the socket and the API prefix, for package manage.
func (c *Client) Conn() (*http.Client, string) { return c.http, "http://docker" + c.prefix }

// older compares API versions such as 1.41 and 1.44.
func older(a, b string) bool {
	num := func(s string) (int, int) {
		x, y, _ := strings.Cut(s, ".")
		major, _ := strconv.Atoi(x)
		minor, _ := strconv.Atoi(y)
		return major, minor
	}
	am, an := num(a)
	bm, bn := num(b)
	if am == 0 {
		return false
	}
	return am < bm || am == bm && an < bn
}

// get is the only request this package can make. The method is fixed.
func (c *Client) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker"+c.prefix+path, nil)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return c.explain(err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return errGone
	}
	if res.StatusCode != http.StatusOK {
		return Failure(res)
	}
	return json.NewDecoder(res.Body).Decode(into)
}

// Failure is what Docker says about a request it did not carry out.
func Failure(res *http.Response) error {
	var e struct{ Message string }
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if json.Unmarshal(body, &e) != nil || e.Message == "" {
		e.Message = res.Status
	}
	return fmt.Errorf("docker: %s", e.Message)
}

func (c *Client) explain(err error) error {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("no permission to read %s (try: sudo docksee)", c.socket)
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("no Docker socket at %s (is Docker installed and running?)", c.socket)
	case errors.Is(err, syscall.ECONNREFUSED):
		return fmt.Errorf("nothing answers at %s (is Docker running?)", c.socket)
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("docker did not answer in time")
	}
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	return fmt.Errorf("docker: %w", err)
}

// requestTimeout is for the quick requests; the sizes may take much longer.
const (
	requestTimeout = 10 * time.Second
	sizesTimeout   = 3 * time.Minute
)
