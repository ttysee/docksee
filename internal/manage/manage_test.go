package manage

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ttysee/docksee/internal/dock"
)

// fake answers like Docker and writes down everything that is not GET.
func fake(t *testing.T, get map[string]string, status int) (Docker, *[]string) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "d.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	sent := &[]string{}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			*sent = append(*sent, r.Method+" "+r.URL.RequestURI())
			w.WriteHeader(status)
			if status >= 400 {
				w.Write([]byte(`{"message":"volume is in use"}`))
			} else {
				w.Write([]byte(`{}`))
			}
			return
		}
		body, ok := get[strings.TrimPrefix(r.URL.Path, "/v1.44")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(body))
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	get["/version"] = `{"Version":"29","ApiVersion":"1.50"}`
	c, err := dock.Connect(context.Background(), sock)
	if err != nil {
		t.Fatal(err)
	}
	d := New(c)
	d.settle = time.Millisecond
	return d, sent
}

func TestContainerChanges(t *testing.T) {
	const up, down, loop = `{"State":{"Running":true}}`, `{"State":{"ExitCode":3}}`, `{"State":{"Restarting":true,"ExitCode":1},"RestartCount":2}`
	for name, tc := range map[string]struct {
		kind       Kind
		state      string
		want       string // the request
		done, warn bool
	}{
		"stop":                 {Stop, up, "POST /v1.44/containers/x/stop", true, false},
		"stop a loop":          {Stop, loop, "POST /v1.44/containers/x/stop", true, false},
		"stop a stopped one":   {Stop, down, "", false, false},
		"restart":              {Restart, up, "POST /v1.44/containers/x/restart", true, false},
		"restart into a loop":  {Restart, loop, "POST /v1.44/containers/x/restart", true, true},
		"start that fails":     {Start, down, "POST /v1.44/containers/x/start", true, true},
		"start a running one":  {Start, up, "", false, false},
		"container disappears": {Restart, "", "", false, false},
	} {
		get := map[string]string{}
		if tc.state != "" {
			get["/containers/x/json"] = tc.state
		}
		d, sent := fake(t, get, 204)
		r := d.Apply(context.Background(), Change{Kind: tc.kind, ID: "x"})
		if got := strings.Join(*sent, ", "); got != tc.want || r.Done != tc.done || r.Warn != tc.warn {
			t.Errorf("%s: sent %q, result %+v", name, got, r)
		}
	}
}

func TestDockerRefuses(t *testing.T) {
	d, _ := fake(t, map[string]string{"/volumes/db": `{"CreatedAt":"1"}`}, 409)
	r := d.Apply(context.Background(), Change{Kind: RemoveVolume, Items: []dock.Item{{Name: "db", Created: "1"}}})
	if r.Done || !strings.Contains(r.Lines[0], "volume is in use") {
		t.Fatalf("got %+v", r)
	}
}

func TestOnlyWhatTheUserSawIsDeleted(t *testing.T) {
	d, sent := fake(t, map[string]string{"/volumes/db": `{"CreatedAt":"2"}`, "/images/a:1/json": `{"Id":"new"}`, "/images/b:1/json": `{"Id":"b"}`, "/images/b:2/json": `{"Id":"b"}`}, 200)
	if r := d.Apply(context.Background(), Change{Kind: RemoveVolume, Items: []dock.Item{{Name: "db", Created: "1"}}}); r.Done {
		t.Fatal("a new volume with an old name was deleted")
	}
	r := d.Apply(context.Background(), Change{Kind: RemoveImages, Items: []dock.Item{{Name: "a:1", ID: "old", Tags: []string{"a:1"}}, {Name: "b:1", ID: "b", Tags: []string{"b:1", "b:2"}}}})
	if got := strings.Join(*sent, ", "); got != "DELETE /v1.44/images/b:1, DELETE /v1.44/images/b:2" || r.Done || r.Lines[0] != "Deleted 1 of 2." {
		t.Fatalf("sent %q, result %+v", got, r)
	}
}

// The promise that only this package can change anything, and never by force.
func TestOnlyThisPackageChangesAnything(t *testing.T) {
	err := filepath.WalkDir("../..", func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(p)
		src := string(raw)
		for _, word := range []string{"MethodPost", "MethodDelete", "MethodPut", "MethodPatch", "http.Post", `"os/exec"`, "force="} {
			if strings.Contains(src, word) && (filepath.Base(filepath.Dir(p)) != "manage" || word == `"os/exec"` || word == "force=") {
				t.Errorf("%s contains %s", p, word)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
