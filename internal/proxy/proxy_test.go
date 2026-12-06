package proxy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Traefik has one namespace per kind for all route files, and the access log
// maps router names to apps, so no two apps may ever produce the same name.
func TestNamesNeverCollideAcrossApps(t *testing.T) {
	w := &Writer{Dir: t.TempDir(), EntryPoint: "websecure", TLS: true}
	route := func(slug string, custom ...string) Route {
		return Route{Slug: slug, Host: slug + ".bitploy.nl", Custom: custom, Upstream: "http://bp-" + slug + "-1:80",
			Candidate: "http://bp-" + slug + "-2:80", Auth: &BasicAuth{User: "u", Hash: "h"}}
	}
	for _, pair := range [][2]Route{
		{route("my", "blog.app"), route("my-blog-app")},
		{route("foo"), route("foo-candidate")},
		{route("foo"), route("foo-live")},
		{route("foo"), route("foo-auth")},
		{route("foo", "live.example.com"), route("foo-live-example-com")},
	} {
		seen := map[string]string{}
		for _, r := range pair {
			b, err := w.Render(r)
			if err != nil {
				t.Fatal(err)
			}
			var f file
			if err := yaml.Unmarshal(b, &f); err != nil {
				t.Fatal(err)
			}
			var names []string
			for n := range f.HTTP.Routers {
				names = append(names, "router "+n)
			}
			for n := range f.HTTP.Services {
				names = append(names, "service "+n)
			}
			for n := range f.HTTP.Middlewares {
				names = append(names, "middleware "+n)
			}
			for _, n := range names {
				if other, ok := seen[n]; ok && other != r.Slug {
					t.Errorf("%s is used by app %s and app %s", n, other, r.Slug)
				}
				seen[n] = r.Slug
			}
		}
	}
}

func TestRenderCandidateAndLive(t *testing.T) {
	w := &Writer{Dir: t.TempDir(), EntryPoint: "websecure", TLS: true}
	r := Route{Slug: "my-app", Host: "my-app.bitploy.nl", Custom: []string{"www.example.com"},
		Upstream: "http://bp-my-app-1:8080", Candidate: "http://bp-my-app-2:8080"}
	b, err := w.Render(r)
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	for _, want := range []string{
		"Host(`my-app.bitploy.nl`)", "http://bp-my-app-1:8080", "http://bp-my-app-2:8080",
		"Host(`" + CandidateHost("my-app") + "`)", "entryPoints:", "- internal",
		"X-Bitploy-Candidate: my-app", "certResolver: letsencrypt", "Host(`www.example.com`)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("route file lacks %q:\n%s", want, out)
		}
	}
}

// Every public router names the Let's Encrypt resolver: Traefik uses a
// loaded certificate that covers the host instead, and gets one otherwise, so
// app domains work without Cloudflare's proxy. Internal routers have no TLS.
func TestPublicRoutersUseLetsEncrypt(t *testing.T) {
	w := &Writer{Dir: t.TempDir(), EntryPoint: "websecure", TLS: true}
	r := Route{Slug: "shop", Host: "shop.example.com", Names: []string{"en.example.com"}, Custom: []string{"www.shop.nl"},
		Root: "example.com", Upstream: "http://bp-shop-1:8080", Candidate: "http://bp-shop-2:8080"}
	b, err := w.Render(r)
	if err != nil {
		t.Fatal(err)
	}
	var f file
	if err := yaml.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	public := 0
	for n, rt := range f.HTTP.Routers {
		if rt.EntryPoints[0] == "internal" {
			if rt.TLS != nil {
				t.Errorf("internal router %s has TLS", n)
			}
			continue
		}
		public++
		if rt.TLS == nil || rt.TLS.CertResolver != CertResolver {
			t.Errorf("router %s (%s) TLS = %+v", n, rt.Rule, rt.TLS)
		}
	}
	if public != 4 {
		t.Fatalf("public routers = %d, want 4:\n%s", public, b)
	}

	// Local dev: plain HTTP.
	b, _ = (&Writer{Dir: t.TempDir(), EntryPoint: "web"}).Render(r)
	if strings.Contains(string(b), "tls") {
		t.Fatalf("dev route has TLS:\n%s", b)
	}
}

func TestWriteRemoveAndList(t *testing.T) {
	w := &Writer{Dir: t.TempDir(), EntryPoint: "web"}
	if err := w.Write(Route{Slug: "a-app", Host: "a-app.localhost", Upstream: "http://bp-a-app-1:80"}); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteCatchAll([]string{"localhost"}, nil, "http://bitploy:8080"); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.List(); len(got) != 1 || got[0] != "a-app" {
		t.Fatalf("catch-all must not be listed: %v", got)
	}
	// Neither upstream nor candidate: the file goes away and the catch-all answers.
	if err := w.Write(Route{Slug: "a-app", Host: "a-app.localhost"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(w.Dir, "a-app.yml")); !os.IsNotExist(err) {
		t.Fatalf("route file should be removed: %v", err)
	}
	if b, _ := w.Read("a-app"); b != nil {
		t.Fatal("Read of a missing file must be nil")
	}
	// Candidate only (first deploy): a file exists, but only on the internal entrypoint.
	if err := w.Write(Route{Slug: "a-app", Host: "a-app.localhost", Candidate: "http://bp-a-app-1:80"}); err != nil {
		t.Fatal(err)
	}
	b, _ := w.Read("a-app")
	if strings.Contains(string(b), "Host(`a-app.localhost`)") {
		t.Fatalf("public router must not exist before the swap:\n%s", b)
	}
}

func TestRemoveRewritesCatchAll(t *testing.T) {
	w := &Writer{Dir: t.TempDir(), EntryPoint: "web"}
	w.Write(Route{Slug: "a-app", Host: "a-app.localhost", Upstream: "http://bp-a-app-1:80"})
	w.WriteCatchAll([]string{"localhost"}, nil, "http://bitploy:8080")
	catch := filepath.Join(w.Dir, "_catchall.yml")
	before, _ := os.ReadFile(catch)
	i1, _ := os.Stat(catch)
	if err := w.Remove("a-app"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(catch)
	i2, _ := os.Stat(catch)
	if string(before) != string(after) {
		t.Fatal("catch-all content must not change")
	}
	if os.SameFile(i1, i2) {
		t.Fatal("catch-all must be written again (new file) so Traefik reloads")
	}
	// Removing a route that does not exist is not an error and writes nothing.
	if err := w.Remove("nope"); err != nil {
		t.Fatal(err)
	}
}

// A sleeping app keeps every public hostname, behind its login, but each
// one goes to bitploy's wake-up page under a router name the traffic stats
// do not count ("asleep-", not "app-"). No live router: nothing runs.
func TestRenderAsleep(t *testing.T) {
	w := &Writer{Dir: t.TempDir(), EntryPoint: "websecure", TLS: true}
	r := Route{Slug: "shop", Host: "shop.example.com", Names: []string{"en.example.com"}, Custom: []string{"www.shop.nl"},
		Root: "example.com", Asleep: true, Auth: &BasicAuth{User: "me", Hash: "$2y$x"}}
	if r.Empty() {
		t.Fatal("a sleeping route is empty")
	}
	b, err := w.Render(r)
	if err != nil {
		t.Fatal(err)
	}
	var f file
	if err := yaml.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.HTTP.Routers) != 4 {
		t.Errorf("routers %v, want the 4 public hostnames", f.HTTP.Routers)
	}
	for name, rt := range f.HTTP.Routers {
		if !strings.HasPrefix(name, "asleep-shop") {
			t.Errorf("router %s of a sleeping app", name)
		}
		if rt.Service != CatchAllService || len(rt.Middlewares) != 2 || rt.Middlewares[0] != AuthMiddlewareName("shop") || rt.Middlewares[1] != AsleepRouterName("shop") {
			t.Errorf("router %s: %+v", name, rt)
		}
	}
	if mw := f.HTTP.Middlewares[AsleepRouterName("shop")]; mw.ReplacePath == nil || mw.ReplacePath.Path != AsleepPagePrefix+"shop" {
		t.Errorf("middleware: %+v", mw)
	}
	if len(f.HTTP.Services) != 0 {
		t.Errorf("services %v: the catch-all is in _catchall.yml", f.HTTP.Services)
	}
	if err := w.Write(r); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.Read("shop"); got == nil {
		t.Error("Write removed the route of a sleeping app")
	}
}
