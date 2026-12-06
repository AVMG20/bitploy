package api

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/AVMG20/bitploy/internal/proxy"
	"github.com/AVMG20/bitploy/internal/store/db"
	"github.com/AVMG20/bitploy/internal/traffic"
)

// pageScript reloads a page shown for an app that does not answer once the
// app answers again: a HEAD request to the same address that no longer gets
// bitploy's 503. location.replace loads it with GET, so a form is never sent
// twice. It waits longer each time, up to 15 s.
const pageScript = `(function(){var t=3000;function again(){t=Math.min(t*1.3,15000);setTimeout(check,t)}` +
	`function check(){fetch(location.href,{method:"HEAD",cache:"no-store",redirect:"manual"}).then(function(r){` +
	`if(r.status===503){again()}else{location.replace(location.href)}},again)}setTimeout(check,t)})();`

// pageCSP allows the page's inline styles and pageScript only. connect-src
// 'self' is the app's own address: the page is shown there.
var pageCSP = func() string {
	sum := sha256.Sum256([]byte(pageScript))
	return "default-src 'none'; style-src 'unsafe-inline'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) +
		"'; connect-src 'self'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}()

var pageTmpl = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Label}}</title>
<style>
:root{color-scheme:light dark;--bg:#f6f6f5;--fg:#1c1c1c;--muted:#6b6b6b;--line:#dcdcda;--box:#d9541e;--box-dark:#a93d12;--face:#fff7f2;--chip:#ececea}
@media (prefers-color-scheme:dark){:root{--bg:#0f0f0f;--fg:#ededed;--muted:#8f8f8f;--line:#2a2a2a;--box:#e0612a;--box-dark:#9c3a12;--face:#fff3ec;--chip:#1c1c1c}}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:var(--bg);color:var(--fg);font:16px/1.55 system-ui,-apple-system,"Segoe UI",sans-serif;padding:2rem 1.25rem}
main{max-width:30rem;width:100%;text-align:center}
svg{width:100%;max-width:300px;height:auto;display:block;margin:0 auto 1.75rem;overflow:visible}
.label{display:inline-flex;align-items:center;gap:.5rem;font:600 .72rem/1 ui-monospace,SFMono-Regular,Menlo,monospace;letter-spacing:.08em;text-transform:uppercase;color:var(--muted);background:var(--chip);border:1px solid var(--line);border-radius:999px;padding:.45rem .75rem}
.dot{width:.45rem;height:.45rem;border-radius:50%;background:var(--muted)}
.live .dot{background:var(--box);animation:pulse 1.6s ease-in-out infinite}
h1{font-size:clamp(1.6rem,5vw,2.1rem);line-height:1.15;letter-spacing:-.025em;margin:1rem 0 .75rem}
p{margin:.35rem 0;color:var(--muted)}
.foot{margin-top:2rem;font-size:.8rem}
.foot b{color:var(--fg);letter-spacing:-.02em}
.foot a{color:inherit;text-decoration:none;text-underline-offset:4px;text-decoration-thickness:1px}
.foot a:hover{text-decoration-line:underline}
.ground{stroke:var(--line);stroke-width:2;stroke-linecap:round}
.cable{stroke:var(--muted);stroke-width:2;fill:none;stroke-linecap:round}
.box{fill:var(--box)}.rib{stroke:var(--box-dark);stroke-width:2;opacity:.55}
.eye{stroke:var(--face);stroke-width:3;fill:none;stroke-linecap:round}.eyeball{fill:var(--face)}
.shadow{fill:var(--line)}
.swing{transform-origin:120px 0;animation:swing 2.6s ease-in-out infinite alternate}
.blink{animation:blink 4s infinite;transform-origin:center;transform-box:fill-box}
.puff{fill:var(--line);animation:puff 2.6s ease-out infinite;transform-box:fill-box;transform-origin:center}
.puff.b{animation-delay:1.3s}
.stars{transform-origin:96px 58px;animation:spin 3s linear infinite}.star{fill:#f2b33d}
.spark{stroke:#f2b33d;stroke-width:2;stroke-linecap:round;animation:blink2 .9s steps(2) infinite}
.z{fill:var(--muted);font:700 15px ui-monospace,monospace;animation:float 3.6s ease-in infinite;opacity:0}
.z.b{animation-delay:1.2s}.z.c{animation-delay:2.4s}
.breathe{transform-origin:120px 140px;animation:breathe 3.6s ease-in-out infinite}
.weed{animation:roll 7s linear infinite}.weed g{transform-origin:0 0;animation:turn 1.4s linear infinite}
.weed circle,.weed path{stroke:#b08a4e;stroke-width:1.6;fill:none}
@keyframes swing{from{transform:rotate(-7deg)}to{transform:rotate(7deg)}}
@keyframes blink{0%,92%,100%{transform:scaleY(1)}95%{transform:scaleY(.1)}}
@keyframes blink2{0%{opacity:1}100%{opacity:0}}
@keyframes puff{0%{opacity:.9;transform:translateX(0) scale(.4)}100%{opacity:0;transform:translateX(var(--dx)) scale(1.4)}}
@keyframes spin{to{transform:rotate(360deg)}}
@keyframes float{0%{opacity:0;transform:translate(0,0)}20%{opacity:1}100%{opacity:0;transform:translate(14px,-46px)}}
@keyframes breathe{0%,100%{transform:scaleY(1)}50%{transform:scaleY(1.04)}}
@keyframes roll{from{transform:translate(-30px,122px)}to{transform:translate(270px,122px)}}
@keyframes turn{to{transform:rotate(360deg)}}
@keyframes pulse{0%,100%{opacity:1}50%{opacity:.35}}
@media (prefers-reduced-motion:reduce){*{animation:none!important}}
</style></head><body><main>
{{if eq .Scene "crane"}}<svg viewBox="0 0 240 160" aria-hidden="true">
<line class="ground" x1="20" y1="140" x2="220" y2="140"/>
<ellipse class="shadow" cx="120" cy="141" rx="34" ry="3"/>
<circle class="puff" cx="78" cy="134" r="6" style="--dx:-22px"/><circle class="puff b" cx="162" cy="134" r="6" style="--dx:22px"/>
<g class="swing">
<line class="cable" x1="120" y1="-40" x2="120" y2="58"/>
<path class="cable" d="M120 58 a6 6 0 1 0 6 6"/>
<path class="cable" d="M120 64 L90 84 M120 64 L150 84"/>
<rect class="box" x="82" y="84" width="76" height="42" rx="4"/>
<path class="rib" d="M96 88v34M108 88v34M132 88v34M144 88v34"/>
<g class="blink"><circle class="eyeball" cx="110" cy="101" r="3.2"/><circle class="eyeball" cx="130" cy="101" r="3.2"/></g>
<path class="eye" d="M113 110 q7 6 14 0"/>
</g></svg>
{{else if eq .Scene "tripped"}}<svg viewBox="0 0 240 160" aria-hidden="true">
<line class="ground" x1="20" y1="140" x2="220" y2="140"/>
<g transform="rotate(-14 96 140)">
<rect class="box" x="58" y="98" width="76" height="42" rx="4"/>
<path class="rib" d="M72 102v34M84 102v34M108 102v34M120 102v34"/>
<path class="eye" d="M82 111l7 7M89 111l-7 7M103 111l7 7M110 111l-7 7"/>
<path class="eye" d="M88 128 q8 -5 16 0"/>
</g>
<path class="cable" d="M136 128 C160 140 170 120 186 134"/>
<rect x="186" y="129" width="12" height="9" rx="2" fill="var(--muted)"/><path class="cable" d="M198 131h5M198 136h5"/>
<path class="spark" d="M208 124l5-5M210 133h7M208 142l5 5"/>
<g class="stars"><path class="star" d="M96 40l2.4 5 5.4.6-4 3.7 1.1 5.3-4.9-2.7-4.9 2.7 1.1-5.3-4-3.7 5.4-.6z"/><path class="star" d="M122 64l1.8 3.7 4 .5-3 2.8.8 4-3.6-2-3.6 2 .8-4-3-2.8 4-.5z"/><path class="star" d="M70 66l1.8 3.7 4 .5-3 2.8.8 4-3.6-2-3.6 2 .8-4-3-2.8 4-.5z"/></g>
</svg>
{{else if eq .Scene "nap"}}<svg viewBox="0 0 240 160" aria-hidden="true">
<line class="ground" x1="20" y1="140" x2="220" y2="140"/>
<g class="breathe">
<rect class="box" x="82" y="98" width="76" height="42" rx="4"/>
<path class="rib" d="M96 102v34M108 102v34M132 102v34M144 102v34"/>
<path class="eye" d="M104 116 q5 4 10 0M126 116 q5 4 10 0"/>
</g>
<text class="z" x="152" y="92">z</text><text class="z b" x="152" y="92">z</text><text class="z c" x="152" y="92">Z</text>
</svg>
{{else}}<svg viewBox="0 0 240 160" aria-hidden="true">
<line class="ground" x1="20" y1="140" x2="220" y2="140"/>
<path class="cable" d="M188 140v-38M178 104h22l4 7-4 7h-22z"/>
<g class="weed"><g><circle r="14"/><path d="M-10 -6 Q0 8 10 -6M-8 8 Q0 -10 9 7M-13 1 Q0 3 13 0M-3 -13 Q4 0 -2 13"/></g></g>
</svg>
{{end}}<div class="label{{if .Poll}} live{{end}}"><span class="dot"></span>{{.Label}}</div>
<h1>{{.Title}}</h1>
{{range .Lines}}<p>{{.}}</p>{{end}}
<p class="foot">{{if .Home}}<a href="{{.Home}}">Hosted on <b>bitploy</b></a>{{else}}Hosted on <b>bitploy</b>{{end}}</p>
</main>{{if .Poll}}<script>{{.Script}}</script>{{end}}</body></html>`))

type pageData struct {
	Scene  string // crane, tripped, nap or empty
	Label  string // plain state, in the label above the title
	Title  string
	Lines  []string
	Home   string // link to bitploy, "" for none
	Poll   bool   // reload once the app answers again
	Script template.JS
}

func noAppPage(home string) pageData {
	return pageData{Scene: "empty", Label: "No app here", Title: "Just tumbleweed so far", Home: home,
		Lines: []string{"Nothing is deployed at this address yet.", "If you own it, ask your AI assistant to deploy it with bitploy."}}
}

// statePage is the page for an app that exists but does not answer. wake:
// the request may wake a sleeping app (asleepPage).
func (a *API) statePage(r *http.Request, row db.App, home string, wake bool) pageData {
	ctx := r.Context()
	if n, err := a.svc.Q.CountPendingDeploymentsByApp(ctx, row.ID); err == nil && n > 0 {
		return pageData{Scene: "crane", Label: "Updating", Title: "New version moving in", Poll: true, Home: home,
			Lines: []string{"This app is getting an update and will be back in a moment.", "This page reloads by itself when it is ready."}}
	}
	if row.Asleep != 0 {
		// A browser opening a page wakes it: not bots, scanners, API calls or
		// this page's own checks. Browsers too old for Sec-Fetch-Mode ask for HTML.
		mode := r.Header.Get("Sec-Fetch-Mode")
		page := mode == "navigate" || (mode == "" && r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html"))
		if !wake || !page || traffic.IsBot(r.UserAgent()) {
			return pageData{Scene: "nap", Label: "This app is asleep", Title: "Shh, it is taking a nap", Home: home,
				Lines: []string{"Nobody used this app for a while, so it went to sleep.", "Opening it in a browser wakes it up."}}
		}
		if a.svc.WakeApp(ctx, row) {
			return pageData{Scene: "tripped", Label: "Could not wake up", Title: "It overslept", Home: home,
				Lines: []string{"This app was asleep and could not be started just now.", "Try again in a minute. If it is yours, the bitploy dashboard shows why."}}
		}
		return pageData{Scene: "nap", Label: "Waking up", Title: "Waking up, one moment", Poll: true, Home: home,
			Lines: []string{"Nobody used this app for a while, so it went to sleep. It is starting now.", "This page reloads by itself when it is ready."}}
	}
	if row.DesiredState == "running" && (row.Status == "running" || row.Status == "crashed") {
		return pageData{Scene: "tripped", Label: "This app is not responding", Title: "It tripped over a cable", Poll: true, Home: home,
			Lines: []string{"The app should be running but did not answer. It is probably restarting.", "This page reloads by itself when it is back."}}
	}
	return pageData{Scene: "nap", Label: "This app is stopped", Title: "Shh, it is taking a nap", Home: home,
		Lines: []string{"The owner stopped this app. Its data and settings are kept.", "If it is yours, start it from the bitploy dashboard."}}
}

// appHostSlug reports whether host (no port) is a subdomain of an app
// domain that is not the dashboard's own host, and returns the part before it.
func (a *API) appHostSlug(hostHeader string) (slug, domain string, ok bool) {
	host := hostHeader
	if h, _, err := net.SplitHostPort(hostHeader); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" {
		return "", "", false
	}
	if u, err := url.Parse(a.cfg.PublicURL); err == nil && strings.EqualFold(u.Hostname(), host) {
		return "", "", false
	}
	return a.svc.AppHostSlug(host)
}

// appPage is the friendly catch-all for unknown and stopped app subdomains,
// and for an extra domain itself (slug ""), which an app can hold. domain is
// the app domain of the address: an app that lives on another domain is not
// here.
func (a *API) appPage(w http.ResponseWriter, r *http.Request, slug, domain string) {
	status := http.StatusNotFound
	d := noAppPage(a.cfg.PublicURL)
	if !strings.Contains(slug, ".") {
		var row db.App
		var err error
		if slug == "" {
			row, err = a.svc.Q.GetRootApp(r.Context(), domain)
		} else if d, derr := a.svc.Q.OpsGetDomainByHostname(r.Context(), slug+"."+domain); derr == nil {
			row, err = a.svc.Q.GetApp(r.Context(), d.AppID) // an extra domain of an app
		} else {
			row, err = a.svc.Q.GetAppBySlug(r.Context(), slug)
			if err == nil && !strings.EqualFold(a.svc.AppDomainOf(row), domain) {
				err = sql.ErrNoRows
			}
		}
		switch {
		case err == nil:
			status = http.StatusServiceUnavailable
			d = a.statePage(r, row, a.cfg.PublicURL, false)
		case errors.Is(err, sql.ErrNoRows):
		default:
			a.svc.Log.Error("catch-all lookup failed", "err", err)
		}
	}
	writePage(w, status, d)
}

// downPage is shown by Traefik's errors middleware (proxy.DownPagePrefix +
// slug) when an app's container does not answer, at the app's own address,
// which can be a custom domain.
func (a *API) downPage(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimPrefix(r.URL.Path, proxy.DownPagePrefix)
	d := pageData{Scene: "tripped", Label: "This app is not responding", Title: "It tripped over a cable", Poll: true,
		Home:  a.cfg.PublicURL,
		Lines: []string{"The app did not answer. It is probably restarting.", "This page reloads by itself when it is back."}}
	if row, err := a.svc.Q.GetAppBySlug(r.Context(), slug); err == nil {
		d = a.statePage(r, row, a.cfg.PublicURL, false)
	} else if !errors.Is(err, sql.ErrNoRows) {
		a.svc.Log.Error("down page lookup failed", "err", err)
	}
	// The page is shown at the app's address: no HSTS of bitploy's own on
	// the app's (custom) domain.
	w.Header().Del("Strict-Transport-Security")
	writePage(w, http.StatusServiceUnavailable, d)
}

// asleepPage answers every request to a sleeping app: Traefik sends them to
// proxy.AsleepPagePrefix + slug, at one of the app's addresses (after its
// login, for a protected app). The request wakes the app's project.
func (a *API) asleepPage(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	row, err := a.svc.Q.GetAppBySlug(r.Context(), strings.TrimPrefix(r.URL.Path, proxy.AsleepPagePrefix))
	if err != nil || !a.svc.AnswersHost(r.Context(), row, strings.TrimSuffix(host, ".")) {
		writePage(w, http.StatusNotFound, noAppPage(a.cfg.PublicURL)) // not on another host
		return
	}
	w.Header().Del("Strict-Transport-Security")
	writePage(w, http.StatusServiceUnavailable, a.statePage(r, row, a.cfg.PublicURL, true))
}

func writePage(w http.ResponseWriter, status int, d pageData) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", pageCSP)
	if d.Poll {
		d.Script = template.JS(pageScript)
		h.Set("Retry-After", "10")
	}
	w.WriteHeader(status)
	_ = pageTmpl.Execute(w, d)
}
