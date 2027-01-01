//go:build integration

package manage

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/ttysee/docksee/internal/dock"
)

func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestIntegration makes its own containers, volume and image on a real Docker,
// changes them through docksee's code and removes them again.
func TestIntegration(t *testing.T) {
	ctx := context.Background()
	c, err := dock.Connect(ctx, dock.DefaultSocket)
	if err != nil {
		t.Skip("no Docker:", err)
	}
	d := New(c)
	const name, tag, vol = "docksee-it", "docksee.test/it/image:1", "docksee-it-data"
	clean := func() {
		exec.Command("docker", "rm", "-f", name, name+"-bad").Run()
		exec.Command("docker", "volume", "rm", vol).Run()
		exec.Command("docker", "rmi", tag).Run()
	}
	clean()
	t.Cleanup(clean)
	docker(t, "pull", "-q", "busybox")
	id := docker(t, "run", "-d", "--init", "--name", name, "-v", vol+":/data", "busybox", "sleep", "1d")
	state := func() string { return docker(t, "inspect", "-f", "{{.State.Status}}", name) }
	apply := func(ch Change) Result { t.Helper(); return d.Apply(ctx, ch) }

	started := docker(t, "inspect", "-f", "{{.State.StartedAt}}", name)
	if r := apply(Change{Kind: Restart, ID: id}); !r.Done || r.Warn || docker(t, "inspect", "-f", "{{.State.StartedAt}}", name) == started {
		t.Fatalf("restart: %+v", r)
	}
	if r := apply(Change{Kind: Stop, ID: id}); !r.Done || state() != "exited" {
		t.Fatalf("stop: %+v, %s", r, state())
	}
	if r := apply(Change{Kind: Start, ID: id}); !r.Done || r.Warn || state() != "running" {
		t.Fatalf("start: %+v, %s", r, state())
	}
	bad := docker(t, "run", "-d", "--restart", "always", "--name", name+"-bad", "busybox", "false")
	if r := apply(Change{Kind: Restart, ID: bad}); !r.Done || !r.Warn {
		t.Fatalf("a container that keeps failing: %+v", r)
	}
	if r := apply(Change{Kind: Stop, ID: bad}); !r.Done {
		t.Fatalf("stop a restart loop: %+v", r)
	}

	// A volume in use is refused by Docker, an unused one is deleted.
	made := docker(t, "volume", "inspect", "-f", "{{.CreatedAt}}", vol)
	v := Change{Kind: RemoveVolume, Items: []dock.Item{{Name: vol, Created: made}}}
	if r := apply(v); r.Done {
		t.Fatal("a volume in use was deleted")
	}
	docker(t, "rm", "-f", name)
	docker(t, "tag", "busybox", tag)
	disk, err := c.ReadDisk(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range disk.UnusedVolumes {
		if x.Name == vol {
			v.Items = []dock.Item{x} // as the screen has it
		}
	}
	if r := apply(v); !r.Done {
		t.Fatalf("delete volume: %+v", r)
	}

	// Only the extra name goes; busybox itself stays.
	imageID := docker(t, "image", "inspect", "-f", "{{.Id}}", tag)
	if r := apply(Change{Kind: RemoveImages, Items: []dock.Item{{Name: tag, ID: imageID, Tags: []string{tag}}}}); !r.Done {
		t.Fatalf("delete image: %+v", r)
	}
	docker(t, "image", "inspect", "busybox")
	if out, err := exec.Command("docker", "image", "inspect", tag).CombinedOutput(); err == nil {
		t.Fatalf("the image name is still there: %s", out)
	}
}
