package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/client"

	"github.com/AVMG20/bitploy/internal/dockerx"
)

const fakeInstance = "inst-test"

// fakeDocker is a Docker daemon that only keeps names and states: enough to
// test what bitploy does to containers without Docker.
type fakeDocker struct {
	mu         sync.Mutex
	containers map[string]*fakeContainer
	images     map[string]map[string]string // tag -> labels
	networks   map[string]map[string]string // name -> labels
	volumes    map[string]map[string]string
	calls      []string // "stop bp-shop-1", "image list", ...
	// stopTakes is how long a container needs to stop. Like the real daemon,
	// a stop goes on when the client hangs up.
	stopTakes time.Duration
	stopping  chan string // gets the name when a stop begins (when not nil)
	// onCall, when set, runs before a call is answered, without the lock.
	onCall func(call string)
}

type fakeContainer struct {
	running bool
	labels  map[string]string
}

// withDocker gives the test service a fake daemon.
func (e *depEnv) withDocker(t *testing.T) *fakeDocker {
	t.Helper()
	f := &fakeDocker{
		containers: map[string]*fakeContainer{}, images: map[string]map[string]string{},
		networks: map[string]map[string]string{}, volumes: map[string]map[string]string{},
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	api, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	e.s.Docker = &dockerx.Client{API: api, Instance: fakeInstance}
	return f
}

// live gives an app a running current deployment: container, image, network
// and, with /data on, the volume.
func (f *fakeDocker) live(t *testing.T, e *depEnv, a App) (container string) {
	t.Helper()
	e.exec(t, `INSERT INTO deployments (id, app_id, seq, state, source_kind, channel, image, container_name, port, queued_at)
		VALUES (?, ?, 1, 'running', 'files', 'api', ?, ?, 8080, 1)`, "dep_live_"+a.ID, a.ID, dockerx.ImageName(a.Slug, 1), dockerx.ContainerName(a.Slug, 1))
	e.exec(t, `UPDATE apps SET current_deployment_id = ?, status = 'running', desired_state = 'running', deploy_seq = 1 WHERE id = ?`, "dep_live_"+a.ID, a.ID)
	row, err := e.s.Q.GetApp(t.Context(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	l := e.s.Docker.ManagedLabels(a.ID, a.Slug)
	f.mu.Lock()
	defer f.mu.Unlock()
	name := dockerx.ContainerName(a.Slug, 1)
	f.containers[name] = &fakeContainer{running: true, labels: l}
	f.images[dockerx.ImageName(a.Slug, 1)] = l
	f.networks[dockerx.NetworkName(a.Slug)] = l
	if row.VolumeEnabled != 0 {
		f.volumes[appVolumeName(row)] = l
	}
	return name
}

func (f *fakeDocker) running(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.containers[name]
	return c != nil && c.running
}

func (f *fakeDocker) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeDocker) called(call string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.calls, call)
}

func (f *fakeDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, p, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/") // without the version
	kind, rest, _ := strings.Cut(p, "/")
	name, verb := rest, ""
	if kind == "images" {
		name = strings.TrimSuffix(rest, "/json")
		if rest == "json" {
			name = ""
		}
		verb = map[string]string{http.MethodGet: "inspect", http.MethodDelete: "remove"}[r.Method]
	} else if n, v, ok := strings.Cut(rest, "/"); ok {
		name, verb = n, v
	}
	if verb == "" {
		verb = strings.ToLower(r.Method)
	}
	call := strings.TrimSpace(strings.TrimSuffix(kind, "s") + " " + verb + " " + name)
	f.mu.Lock()
	hook := f.onCall
	f.mu.Unlock()
	if hook != nil {
		hook(call)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)

	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	missing := func() { reply(404, map[string]string{"message": "no such " + kind + ": " + name}) }
	var body struct {
		Name   string
		Labels map[string]string
	}
	if r.Method == http.MethodPost {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}

	switch kind {
	case "_ping":
		w.Header().Set("API-Version", "1.47")
		reply(200, nil)
	case "containers":
		c := f.containers[name]
		switch {
		case name == "json":
			want := r.URL.Query().Get("filters")
			out := []map[string]any{}
			for n, c := range f.containers {
				if id := c.labels[dockerx.LabelAppID]; strings.Contains(want, dockerx.LabelAppID+"=") && !strings.Contains(want, dockerx.LabelAppID+"="+id) {
					continue
				}
				state := map[bool]string{true: "running", false: "exited"}[c.running]
				out = append(out, map[string]any{"Id": n, "Names": []string{"/" + n}, "Labels": c.labels, "State": state})
			}
			reply(200, out)
		case name == "create":
			n := r.URL.Query().Get("name")
			f.containers[n] = &fakeContainer{labels: body.Labels}
			reply(201, map[string]any{"Id": n})
		case c == nil:
			missing()
		case verb == "json":
			state := map[bool]string{true: "running", false: "exited"}[c.running]
			reply(200, map[string]any{"Id": name, "Name": "/" + name, "State": map[string]any{"Running": c.running, "Status": state}})
		case verb == "start":
			c.running = true
			reply(204, nil)
		case verb == "stop":
			takes, ch := f.stopTakes, f.stopping
			f.mu.Unlock()
			if ch != nil {
				ch <- name
			}
			time.Sleep(takes)
			f.mu.Lock()
			c.running = false
			reply(204, nil)
		case verb == "delete":
			delete(f.containers, name)
			reply(204, nil)
		default:
			missing()
		}
	case "images":
		switch {
		case name == "":
			out := []map[string]any{}
			want := r.URL.Query().Get("filters")
			for tag, l := range f.images {
				if strings.Contains(want, dockerx.LabelAppID+"=") && !strings.Contains(want, dockerx.LabelAppID+"="+l[dockerx.LabelAppID]) {
					continue
				}
				out = append(out, map[string]any{"Id": tag, "RepoTags": []string{tag}, "Labels": l})
			}
			reply(200, out)
		case f.images[name] == nil:
			missing()
		case r.Method == http.MethodDelete:
			delete(f.images, name)
			reply(200, []any{})
		default:
			reply(200, map[string]any{"Id": name, "Config": map[string]any{}, "RootFS": map[string]any{}})
		}
	case "networks":
		switch {
		case name == "":
			out := []map[string]any{}
			for n, l := range f.networks {
				out = append(out, map[string]any{"Name": n, "Id": n, "Labels": l})
			}
			reply(200, out)
		case name == "create":
			if f.networks[body.Name] != nil {
				reply(409, map[string]string{"message": "network already exists"})
				return
			}
			f.networks[body.Name] = body.Labels
			reply(201, map[string]any{"Id": body.Name})
		case f.networks[name] == nil:
			missing()
		case verb == "delete":
			delete(f.networks, name)
			reply(204, nil)
		case verb == "get":
			reply(200, map[string]any{"Name": name, "Id": name, "Labels": f.networks[name]})
		default: // connect, disconnect
			reply(200, nil)
		}
	case "volumes":
		switch {
		case name == "":
			out := []map[string]any{}
			for n, l := range f.volumes {
				out = append(out, map[string]any{"Name": n, "Labels": l})
			}
			reply(200, map[string]any{"Volumes": out})
		case f.volumes[name] == nil:
			missing()
		case verb == "delete":
			delete(f.volumes, name)
			reply(204, nil)
		default:
			reply(200, map[string]any{"Name": name, "Labels": f.volumes[name]})
		}
	default:
		missing()
	}
}
