package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const robots = `# hi
User-agent: *
Disallow: /admin/
Disallow: /blog
Allow: /blog/public
User-agent: GPTBot
Disallow: /
Sitemap: SITE/sm.xml
`

const sitemap = `<?xml version="1.0"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
<url><loc>SITE/</loc></url><url><loc>SITE/staging/login</loc></url><url><loc>SITE/about</loc></url></urlset>`

const security = `Contact: mailto:security@example.com
Contact: https://example.com/report
Expires: 2020-01-01T00:00:00Z
Policy: https://example.com/policy
`

func server(t *testing.T) *httptest.Server {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.ReplaceAll(robots, "SITE", srv.URL)))
	})
	mux.HandleFunc("/sm.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.ReplaceAll(sitemap, "SITE", srv.URL)))
	})
	mux.HandleFunc("/.well-known/security.txt", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(security)) })
	mux.HandleFunc("/.well-known/assetlinks.json", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"relation":["delegate_permission/common.handle_all_urls"],"target":{"namespace":"android_app","package_name":"com.example.app"}}]`))
	})
	mux.HandleFunc("/.well-known/change-password", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/account/password", http.StatusFound)
	})
	// soft 404: every other path returns the html homepage with 200
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<!doctype html><html><body>home</body></html>"))
	})
	srv = httptest.NewServer(mux)
	return srv
}

func TestScan(t *testing.T) {
	srv := server(t)
	defer srv.Close()
	cl := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r := Scan(srv.URL, 3*time.Second, cl)
	got := map[string]Hit{}
	for _, h := range r.Hits {
		got[h.Key] = h
	}
	if !got["robots"].Found || !strings.Contains(got["robots"].Summary[0], "2 user agents, 3 disallowed paths") {
		t.Fatalf("robots %+v", got["robots"])
	}
	if !got["sitemap"].Found || got["sitemap"].Data["urls"] != 3 {
		t.Fatalf("sitemap should be found via robots: %+v", got["sitemap"])
	}
	sec := strings.Join(got["security"].Summary, "|")
	if !strings.Contains(sec, "contact: mailto:security@example.com") || !strings.Contains(sec, "expired on 2020-01-01") {
		t.Fatal(sec)
	}
	if got["humans"].Found || got["ads"].Found {
		t.Fatal("soft 404 html pages must not count as found")
	}
	if !got["change-password"].Found || !strings.Contains(got["change-password"].Summary[0], "/account/password") {
		t.Fatalf("change-password %+v", got["change-password"])
	}
	if !strings.Contains(strings.Join(got["android-app"].Summary, ""), "com.example.app") {
		t.Fatal("assetlinks")
	}
	in := strings.Join(r.Interesting, " ")
	if !strings.Contains(in, "/admin/") || !strings.Contains(in, "staging/login") || strings.Contains(in, "/about") {
		t.Fatalf("interesting %v", r.Interesting)
	}
	out := render(r, false, true)
	if !strings.Contains(out, "worth a look") || !strings.Contains(out, "- /humans.txt") {
		t.Fatal(out)
	}
}

func TestSecurityMissingFields(t *testing.T) {
	h := &Hit{Key: "security", body: []byte("Policy: x\n")}
	Parse(h, time.Now())
	s := strings.Join(h.Summary, "|")
	if !strings.Contains(s, "missing required contact") || !strings.Contains(s, "missing required expires") {
		t.Fatal(s)
	}
}

func TestNormSite(t *testing.T) {
	if normSite("example.com/") != "https://example.com" || normSite("http://x.y") != "http://x.y" {
		t.Fatal("normSite")
	}
}
