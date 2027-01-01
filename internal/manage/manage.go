// Package manage holds the only code in docksee that changes anything. It is
// used only when docksee is started with --manage, and it can send exactly the
// requests written out in Apply. Nothing is ever forced: when Docker refuses,
// for example because a volume is in use, docksee shows what it said.
package manage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/ttysee/docksee/internal/dock"
)

// Kind is what a change does.
type Kind int

const (
	Restart Kind = iota
	Stop
	Start
	RemoveImages
	RemoveVolume
	PruneCache
)

// Change is one thing the user confirmed, prepared from what was on the screen.
type Change struct {
	Kind  Kind
	ID    string      // of the container
	Items []dock.Item // the images, or the one volume
}

// Result is what happened.
type Result struct {
	Done  bool     // all of it was done
	Warn  bool     // done, but it did not help: the container stopped again
	Lines []string // what to tell the user
}

const (
	timeout = 2 * time.Minute
	// settle is how long a started container is given before docksee looks
	// whether it is still running.
	settle = 2 * time.Second
)

// Docker changes things through the socket.
type Docker struct {
	http   *http.Client
	base   string
	settle time.Duration
}

// New makes a Docker that uses the connection of c.
func New(c *dock.Client) Docker {
	h, base := c.Conn()
	return Docker{http: h, base: base, settle: settle}
}

var errGone = errors.New("it does not exist any more")

// do sends one request. 304 means that the container is in that state already.
func (d Docker) do(ctx context.Context, method, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, method, d.base+path, nil)
	if err != nil {
		return err
	}
	res, err := d.http.Do(req)
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("Docker has not answered in 2 minutes; it may still be working on it")
	}
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return errGone
	case res.StatusCode >= 400:
		return dock.Failure(res)
	case into != nil:
		return json.NewDecoder(res.Body).Decode(into)
	}
	return nil
}

type state struct {
	State struct {
		Status     string
		Running    bool
		Restarting bool
		ExitCode   int
	}
	RestartCount int
}

func (d Docker) container(ctx context.Context, id string) (state, error) {
	var s state
	err := d.do(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", &s)
	return s, err
}

// Apply does what the user confirmed. Before each request it checks that the
// thing is still what the user saw.
func (d Docker) Apply(ctx context.Context, c Change) Result {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	switch c.Kind {
	case RemoveImages:
		return d.removeImages(ctx, c.Items)
	case RemoveVolume:
		return d.removeVolume(ctx, c.Items[0])
	case PruneCache:
		var freed struct{ SpaceReclaimed int64 }
		if err := d.do(ctx, http.MethodPost, "/build/prune?all=true", &freed); err != nil {
			return failed(err)
		}
		return Result{Done: true, Lines: []string{"Docker freed " + dock.Size(freed.SpaceReclaimed) + "."}}
	}
	return d.changeContainer(ctx, c)
}

func failed(err error) Result { return Result{Lines: []string{err.Error()}} }

func (d Docker) changeContainer(ctx context.Context, c Change) Result {
	before, err := d.container(ctx, c.ID)
	if err != nil {
		return failed(err)
	}
	up := before.State.Running || before.State.Restarting
	path := "/containers/" + url.PathEscape(c.ID)
	switch c.Kind {
	case Stop:
		if !up {
			return failed(errors.New("it stopped in the meantime; nothing was changed"))
		}
		if err := d.do(ctx, http.MethodPost, path+"/stop", nil); err != nil {
			return failed(err)
		}
		return Result{Done: true, Lines: []string{"It is stopped."}}
	case Start:
		if up {
			return failed(errors.New("it was started in the meantime; nothing was changed"))
		}
		err = d.do(ctx, http.MethodPost, path+"/start", nil)
	case Restart:
		err = d.do(ctx, http.MethodPost, path+"/restart", nil)
	default:
		return failed(errors.New("internal error: unknown change"))
	}
	if err != nil {
		return failed(err)
	}
	return d.stays(ctx, c.ID)
}

// stays looks a moment later whether a started container is still running.
func (d Docker) stays(ctx context.Context, id string) Result {
	select {
	case <-time.After(d.settle):
	case <-ctx.Done():
	}
	s, err := d.container(ctx, id)
	switch {
	case err != nil:
		return Result{Done: true, Warn: true, Lines: []string{"Docker started it, but docksee could not look at it afterwards: " + err.Error()}}
	case s.State.Restarting || s.RestartCount > 0:
		return Result{Done: true, Warn: true, Lines: []string{fmt.Sprintf("Docker started it, but it stopped again (exit code %d) and Docker keeps restarting it.", s.State.ExitCode), "Look at what it says: docker logs"}}
	case !s.State.Running && s.State.ExitCode == 0:
		return Result{Done: true, Lines: []string{"It ran and ended with exit code 0."}}
	case !s.State.Running:
		return Result{Done: true, Warn: true, Lines: []string{fmt.Sprintf("Docker started it, but it stopped again with exit code %d.", s.State.ExitCode), "Look at what it says: docker logs"}}
	}
	return Result{Done: true, Lines: []string{"It is running."}}
}

// removeImages removes images by their names, or by ID when they have none. A
// name that means another image by now is left alone.
func (d Docker) removeImages(ctx context.Context, items []dock.Item) Result {
	var res Result
	n := 0
	for _, im := range items {
		refs := im.Tags
		if len(refs) == 0 {
			refs = []string{im.ID}
		}
		var err error
		for _, ref := range refs {
			if err = d.removeImage(ctx, ref, im.ID); err != nil {
				break
			}
		}
		if err != nil {
			res.Lines = append(res.Lines, "Not deleted: "+im.Name+": "+err.Error())
			continue
		}
		n++
	}
	res.Done = n == len(items)
	res.Lines = append([]string{fmt.Sprintf("Deleted %d of %d.", n, len(items))}, res.Lines...)
	return res
}

func (d Docker) removeImage(ctx context.Context, ref, id string) error {
	var now struct {
		ID string `json:"Id"`
	}
	path := "/images/" + url.PathEscape(ref)
	if err := d.do(ctx, http.MethodGet, path+"/json", &now); err != nil {
		return err
	}
	if now.ID != id {
		return errors.New("the name belongs to another image by now")
	}
	return d.do(ctx, http.MethodDelete, path, nil)
}

func (d Docker) removeVolume(ctx context.Context, v dock.Item) Result {
	var now struct{ CreatedAt string }
	path := "/volumes/" + url.PathEscape(v.Name)
	if err := d.do(ctx, http.MethodGet, path, &now); err != nil {
		return failed(err)
	}
	if now.CreatedAt != v.Created {
		return failed(errors.New("this is another volume with the same name by now; nothing was deleted"))
	}
	if err := d.do(ctx, http.MethodDelete, path, nil); err != nil {
		return failed(err)
	}
	return Result{Done: true, Lines: []string{"The volume and its data are deleted."}}
}
