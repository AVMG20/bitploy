// Package proxy writes Traefik file-provider route files, one per app.
// Files are written atomically (temp file + rename); Traefik watches the folder.
package proxy

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Route is everything Traefik needs to serve one app.
type Route struct {
	Slug   string
	Host   string   // quiet-otter-3f9a.bitploy.nl
	Custom []string // active custom hostnames
	// Names are extra hostnames on an app domain (en.example.com), served
	// like Host.
	Names    []string
	Upstream string // http://bp-quiet-otter-3f9a-7:8080; empty = app not serving (catch-all takes over)
	// Candidate is the upstream of a new container during its health check.
	// It is exposed only on the internal entrypoint under CandidateHost(slug),
	// so bitploy can probe it through Traefik before the swap.
	Candidate string
	// Root is the app domain itself (example.com) when the app holds its root
	// (address @). It gets its own router next to Host, which keeps working.
	Root string
	// Auth, when set, puts a basic-auth login in front of every public router
	// of the app (its own hostname, its root and each custom hostname). The candidate and
	// live routers on the internal entrypoint never get it: bitploy's health
	// checks and swap checks send no credentials.
	Auth *BasicAuth
	// Asleep: the app's project put it to sleep (no Upstream). Its public
	// routers stay, but send every request to bitploy's page at
	// AsleepPagePrefix + slug, which wakes the project. Their names start
	// with "asleep-", not "app-": those requests are not the app's traffic.
	Asleep bool
}

// Empty reports whether the route has nothing to serve: no running app, no
// candidate and no sleeping app. Its file is removed then.
func (r Route) Empty() bool { return r.Upstream == "" && r.Candidate == "" && !r.Asleep }

// BasicAuth is one login for an app. Hash is a bcrypt hash made by HashPassword.
type BasicAuth struct {
	User string
	Hash string
}

// CandidateHost is the Host header bitploy uses to health-check a new
// container through Traefik's internal entrypoint.
func CandidateHost(slug string) string { return "candidate." + slug + ".bitploy.internal" }

// LiveHost is the Host header bitploy uses on the internal entrypoint to see
// which upstream Traefik currently serves for an app: responses carry
// UpstreamHeader. A swap waits for it before reporting the deploy as running.
func LiveHost(slug string) string { return "live." + slug + ".bitploy.internal" }

// UpstreamHeader names the live upstream on LiveHost responses.
const UpstreamHeader = "X-Bitploy-Upstream"

// CandidateHeader is set by Traefik on every response served through the
// candidate router, with the app slug as value. The health check requires it,
// so Traefik's own "404 page not found" (route not loaded yet) is never
// mistaken for a healthy app.
const CandidateHeader = "X-Bitploy-Candidate"

type Writer struct {
	Dir        string // BITPLOY_DATA_DIR/traefik/dynamic
	EntryPoint string // websecure (prod) or web (local dev)
	TLS        bool   // false in local dev (HTTP only)
	// InternalEntryPoint is an unpublished Traefik entrypoint (":8081") used
	// for candidate health checks. Default "internal".
	InternalEntryPoint string
	// TraefikDir is where Traefik sees Dir (its file provider directory), for
	// the certificate paths in _certs.yml. Default "/dynamic", as in both
	// compose files.
	TraefikDir string
}

// Names are "app-<slug>" for the app's own router and service, and
// "app-<slug>_<suffix>" for everything else. Slugs and hostnames never contain
// "_", so the first "_" ends the slug and no two apps can share a name. A
// hostname suffix has a "_" for every dot, which keeps it apart from the fixed
// suffixes (candidate, live, auth).
func routerName(slug string) string { return "app-" + slug }

// AuthMiddlewareName is the basic-auth middleware of a protected app.
func AuthMiddlewareName(slug string) string { return "app-" + slug + "_auth" }

// DownMiddlewareName is the errors middleware of an app: when the app does
// not answer, bitploy's "app is down" page is shown instead of Traefik's
// "Bad Gateway".
func DownMiddlewareName(slug string) string { return "app-" + slug + "_down" }

// DownPagePrefix is the path on bitploy that serves the page shown while an
// app does not answer, followed by the app slug.
const DownPagePrefix = "/_bitploy/down/"

// AsleepPagePrefix is the path on bitploy that serves the page of a sleeping
// app (and wakes it), followed by the app slug.
const AsleepPagePrefix = "/_bitploy/asleep/"

// CatchAllService is the Traefik service of bitploy itself (_catchall.yml).
const CatchAllService = "bitploy-catchall"

// downMiddleware catches the 502 (container stopped or gone, as while a
// deploy with saved files swaps it) and 504 (no answer in time) Traefik
// itself returns, and shows bitploy's page instead, as a 503. Cloudflare
// replaces a 502 or 504 from the origin with its own error page, but shows a
// 503 as it is. A 503 from the app itself (a maintenance page) is left alone.
// Only the Accept header goes to bitploy: no cookies or logins of the app.
func downMiddleware(slug string) middleware {
	return middleware{Errors: &errorsConf{
		Status:              []string{"502", "504"},
		StatusRewrites:      map[string]int{"502": 503, "504": 503},
		Service:             CatchAllService,
		Query:               DownPagePrefix + slug,
		ErrorRequestHeaders: []string{"Accept"},
	}}
}

// AuthRealm is the realm of the login prompt. Some browsers show it.
const AuthRealm = "Private app"

// RouterName is the Traefik router of an app's own hostname. It is what the
// access log shows (with an "@file" suffix), so traffic stats can find the app.
func RouterName(slug string) string { return routerName(slug) }

// RootRouterName is the Traefik router of the app domain itself, for the app
// that holds its root. "root" has no "_", so it cannot clash with a hostname suffix.
func RootRouterName(slug string) string { return "app-" + slug + "_root" }

// HostRouterName is the Traefik router of one of an app's custom hostnames.
func HostRouterName(slug, host string) string { return hostRouterName(slug, host) }

func hostRouterName(slug, host string) string {
	return "app-" + slug + "_" + strings.ReplaceAll(strings.ToLower(host), ".", "_")
}

type file struct {
	HTTP struct {
		Routers     map[string]router     `yaml:"routers,omitempty"`
		Services    map[string]service    `yaml:"services,omitempty"`
		Middlewares map[string]middleware `yaml:"middlewares,omitempty"`
	} `yaml:"http"`
}

type router struct {
	Rule        string   `yaml:"rule"`
	EntryPoints []string `yaml:"entryPoints"`
	Service     string   `yaml:"service"`
	Priority    int      `yaml:"priority,omitempty"`
	TLS         *tlsConf `yaml:"tls,omitempty"`
	Middlewares []string `yaml:"middlewares,omitempty"`
}

// middleware is a Traefik middleware: response headers, basic auth, an
// error page or a new path.
type middleware struct {
	Headers     *headersConf     `yaml:"headers,omitempty"`
	BasicAuth   *basicAuthConf   `yaml:"basicAuth,omitempty"`
	Errors      *errorsConf      `yaml:"errors,omitempty"`
	ReplacePath *replacePathConf `yaml:"replacePath,omitempty"`
}

type replacePathConf struct {
	Path string `yaml:"path"`
}

// errorsConf is Traefik's errors middleware (v3.4+ for statusRewrites).
type errorsConf struct {
	Status              []string       `yaml:"status"`
	StatusRewrites      map[string]int `yaml:"statusRewrites,omitempty"`
	Service             string         `yaml:"service"`
	Query               string         `yaml:"query"`
	ErrorRequestHeaders []string       `yaml:"errorRequestHeaders,omitempty"`
}

type headersConf struct {
	CustomResponseHeaders map[string]string `yaml:"customResponseHeaders"`
}

type basicAuthConf struct {
	Users        []string `yaml:"users"`
	Realm        string   `yaml:"realm,omitempty"`
	RemoveHeader bool     `yaml:"removeHeader"`
}

func headerMiddleware(name, value string) middleware {
	return middleware{Headers: &headersConf{CustomResponseHeaders: map[string]string{name: value}}}
}

type tlsConf struct {
	CertResolver string `yaml:"certResolver,omitempty"`
}

// CertResolver is the Let's Encrypt resolver in Traefik's static config.
// Every public app router names it. Traefik asks Let's Encrypt only for a
// host that no loaded certificate covers yet: the default certificate
// (_tls.yml, a Cloudflare Origin CA certificate when the install has one)
// and the stored certificates of app domains (_certs.yml) win. So an app
// domain behind Cloudflare's proxy with such a certificate never touches
// Let's Encrypt, and one without gets a certificate per hostname.
const CertResolver = "letsencrypt"

// publicTLS is the TLS block of a public app router.
func (w *Writer) publicTLS() *tlsConf {
	if !w.TLS {
		return nil
	}
	return &tlsConf{CertResolver: CertResolver}
}

type service struct {
	LoadBalancer struct {
		Servers []struct {
			URL string `yaml:"url"`
		} `yaml:"servers"`
	} `yaml:"loadBalancer"`
}

// Render returns the YAML for one app.
func (w *Writer) Render(r Route) ([]byte, error) {
	var f file
	f.HTTP.Routers = map[string]router{}
	f.HTTP.Services = map[string]service{}
	name := routerName(r.Slug)
	if r.Candidate != "" {
		cname := name + "_candidate"
		f.HTTP.Services[cname] = newService(r.Candidate)
		ep := w.internal()
		f.HTTP.Middlewares = map[string]middleware{cname: headerMiddleware(CandidateHeader, r.Slug)}
		f.HTTP.Routers[cname] = router{Rule: fmt.Sprintf("Host(`%s`)", CandidateHost(r.Slug)), EntryPoints: []string{ep}, Service: cname, Middlewares: []string{cname}}
	}
	if r.Upstream == "" && !r.Asleep {
		return yaml.Marshal(&f)
	}
	if f.HTTP.Middlewares == nil {
		f.HTTP.Middlewares = map[string]middleware{}
	}
	var public []string // middlewares of every public router
	if r.Auth != nil {
		aname := AuthMiddlewareName(r.Slug)
		f.HTTP.Middlewares[aname] = middleware{BasicAuth: &basicAuthConf{
			Users: []string{r.Auth.User + ":" + r.Auth.Hash}, Realm: AuthRealm, RemoveHeader: true,
		}}
		public = append(public, aname)
	}
	// The public routers: the app's own hostname, its root, its extra names
	// and custom domains.
	type pub struct{ name, host string }
	routers := []pub{{name, r.Host}}
	if r.Root != "" {
		routers = append(routers, pub{RootRouterName(r.Slug), r.Root})
	}
	names := append([]string(nil), r.Names...)
	sort.Strings(names)
	custom := append([]string(nil), r.Custom...)
	sort.Strings(custom)
	for _, h := range append(names, custom...) {
		routers = append(routers, pub{hostRouterName(r.Slug, h), h})
	}

	service := name
	if r.Upstream == "" { // asleep: bitploy answers, and wakes the app
		sname := AsleepRouterName(r.Slug)
		f.HTTP.Middlewares[sname] = middleware{ReplacePath: &replacePathConf{Path: AsleepPagePrefix + r.Slug}}
		public = append(public, sname)
		service = CatchAllService
		for i := range routers {
			routers[i].name = "asleep-" + strings.TrimPrefix(routers[i].name, "app-")
		}
	} else {
		f.HTTP.Services[name] = newService(r.Upstream)
		dname := DownMiddlewareName(r.Slug)
		f.HTTP.Middlewares[dname] = downMiddleware(r.Slug)
		public = append([]string{dname}, public...)
		lname := name + "_live"
		f.HTTP.Middlewares[lname] = headerMiddleware(UpstreamHeader, r.Upstream)
		f.HTTP.Routers[lname] = router{Rule: fmt.Sprintf("Host(`%s`)", LiveHost(r.Slug)), EntryPoints: []string{w.internal()}, Service: name, Middlewares: []string{lname}}
	}
	for _, p := range routers {
		f.HTTP.Routers[p.name] = router{Rule: fmt.Sprintf("Host(`%s`)", p.host), EntryPoints: []string{w.entry()}, Service: service, Middlewares: public, TLS: w.publicTLS()}
	}
	return yaml.Marshal(&f)
}

// AsleepRouterName is the router of a sleeping app's own hostname, and the
// middleware that sends its requests to bitploy's page.
func AsleepRouterName(slug string) string { return "asleep-" + slug }

func (w *Writer) internal() string {
	if w.InternalEntryPoint != "" {
		return w.InternalEntryPoint
	}
	return "internal"
}

func (w *Writer) entry() string {
	if w.EntryPoint != "" {
		return w.EntryPoint
	}
	return "websecure"
}

func newService(url string) service {
	var svc service
	svc.LoadBalancer.Servers = append(svc.LoadBalancer.Servers, struct {
		URL string `yaml:"url"`
	}{URL: url})
	return svc
}

// Write stores the route file for an app. With neither Upstream nor
// Candidate the file is removed so the low-priority catch-all router answers.
func (w *Writer) Write(r Route) error {
	if r.Empty() {
		return w.Remove(r.Slug)
	}
	b, err := w.Render(r)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(w.Dir, r.Slug+".yml"), b, 0o644)
}

// Remove deletes an app's route file. Traefik's file watcher (notably on
// Docker Desktop bind mounts) can miss deletions, so afterwards _catchall.yml
// is written again with the same content: a fresh write is always noticed and
// makes Traefik reload the whole directory.
func (w *Writer) Remove(slug string) error {
	err := os.Remove(filepath.Join(w.Dir, slug+".yml"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	w.nudge()
	return nil
}

// nudge rewrites _catchall.yml unchanged to force a Traefik reload. Best effort.
func (w *Writer) nudge() {
	path := filepath.Join(w.Dir, "_catchall.yml")
	if b, err := os.ReadFile(path); err == nil {
		_ = atomicWrite(path, b, 0o644)
	}
}

// List returns the slugs that currently have a route file (for the reconciler).
func (w *Writer) List() ([]string, error) {
	entries, err := os.ReadDir(w.Dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if strings.HasSuffix(n, ".yml") && !strings.HasPrefix(n, "_") {
			out = append(out, strings.TrimSuffix(n, ".yml"))
		}
	}
	return out, nil
}

// Read returns the current file content for an app, or nil if none.
func (w *Writer) Read(slug string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(w.Dir, slug+".yml"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	return b, err
}

// WriteCatchAll writes _catchall.yml: a lowest-priority router for any host
// directly under one of the app domains, and for each of the roots (extra app
// domains themselves, which an app can hold), that sends unknown and stopped
// apps to bitploy's friendly "No app here" / "This app is stopped" page at
// bitployURL. It is written at startup and again when an admin adds or
// removes an app domain.
func (w *Writer) WriteCatchAll(appsDomains, roots []string, bitployURL string) error {
	var f file
	f.HTTP.Routers = map[string]router{}
	f.HTTP.Services = map[string]service{}
	rt := router{Rule: CatchAllRule(appsDomains, roots), EntryPoints: []string{w.entry()}, Service: CatchAllService, Priority: 1}
	if w.TLS {
		rt.TLS = &tlsConf{}
	}
	f.HTTP.Routers[CatchAllService] = rt
	f.HTTP.Services[CatchAllService] = newService(bitployURL)
	b, err := yaml.Marshal(&f)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(w.Dir, "_catchall.yml"), b, 0o644)
}

// CatchAllRule matches a host with one label below any of the domains, and
// each of the roots itself.
func CatchAllRule(domains, roots []string) string {
	quoted := make([]string, 0, len(domains))
	for _, d := range domains {
		if d = strings.ToLower(strings.TrimSpace(d)); d != "" {
			quoted = append(quoted, strings.ReplaceAll(d, ".", `\.`))
		}
	}
	var rule string
	if len(quoted) == 1 {
		rule = fmt.Sprintf("HostRegexp(`^[a-z0-9-]+\\.%s$`)", quoted[0])
	} else {
		rule = fmt.Sprintf("HostRegexp(`^[a-z0-9-]+\\.(%s)$`)", strings.Join(quoted, "|"))
	}
	for _, r := range roots {
		if r = strings.ToLower(strings.TrimSpace(r)); r != "" {
			rule += fmt.Sprintf(" || Host(`%s`)", r)
		}
	}
	return rule
}

// Cert is the certificate of one app domain, PEM-encoded.
type Cert struct {
	Domain string
	Cert   string
	Key    string
}

// certsDirName is the folder below Dir that holds certificate files.
// Traefik's file provider reads subfolders too, but only .yml, .yaml and
// .toml files in them, so it leaves the .crt and .key files alone.
const certsDirName = "certs"

// WriteCerts stores the certificate and key of every app domain that has one
// as files (mode 0600) in Dir/certs and lists them in _certs.yml under
// tls.certificates, so Traefik picks the right one by SNI and asks Let's
// Encrypt for none of the names they cover (see CertResolver). Files of
// domains that are no longer listed are removed. _certs.yml is written after
// the files it names: Traefik reloads when it changes.
func (w *Writer) WriteCerts(certs []Cert) error {
	dir := filepath.Join(w.Dir, certsDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	type certFile struct {
		CertFile string `yaml:"certFile"`
		KeyFile  string `yaml:"keyFile"`
	}
	var conf struct {
		TLS struct {
			Certificates []certFile `yaml:"certificates"`
		} `yaml:"tls"`
	}
	conf.TLS.Certificates = []certFile{}
	keep := map[string]bool{}
	sorted := append([]Cert(nil), certs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Domain < sorted[j].Domain })
	for _, c := range sorted {
		name := strings.ToLower(c.Domain)
		if name == "" || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") || c.Cert == "" || c.Key == "" {
			continue
		}
		if err := atomicWrite(filepath.Join(dir, name+".crt"), []byte(c.Cert), 0o600); err != nil {
			return err
		}
		if err := atomicWrite(filepath.Join(dir, name+".key"), []byte(c.Key), 0o600); err != nil {
			return err
		}
		keep[name+".crt"], keep[name+".key"] = true, true
		conf.TLS.Certificates = append(conf.TLS.Certificates, certFile{
			CertFile: path.Join(w.traefikDir(), certsDirName, name+".crt"),
			KeyFile:  path.Join(w.traefikDir(), certsDirName, name+".key"),
		})
	}
	b, err := yaml.Marshal(&conf)
	if err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(w.Dir, "_certs.yml"), b, 0o644); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() && !keep[e.Name()] {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	return nil
}

func (w *Writer) traefikDir() string {
	if w.TraefikDir != "" {
		return w.TraefikDir
	}
	return "/dynamic"
}

func atomicWrite(path string, b []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}
