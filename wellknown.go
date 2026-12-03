package main

import (
	"bufio"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxBody = 4 << 20

// Probe is one well known location we ask a site for.
type Probe struct {
	Key  string
	Path string
}

var Probes = []Probe{
	{"robots", "/robots.txt"},
	{"sitemap", "/sitemap.xml"},
	{"security", "/.well-known/security.txt"},
	{"security-legacy", "/security.txt"},
	{"humans", "/humans.txt"},
	{"ads", "/ads.txt"},
	{"app-ads", "/app-ads.txt"},
	{"openid", "/.well-known/openid-configuration"},
	{"apple-app", "/.well-known/apple-app-site-association"},
	{"android-app", "/.well-known/assetlinks.json"},
	{"change-password", "/.well-known/change-password"},
	{"mta-sts", "/.well-known/mta-sts.txt"},
	{"nodeinfo", "/.well-known/nodeinfo"},
	{"webfinger", "/.well-known/host-meta"},
	{"manifest", "/manifest.json"},
}

type Hit struct {
	Key     string            `json:"key"`
	URL     string            `json:"url"`
	Status  int               `json:"status"`
	Found   bool              `json:"found"`
	Summary []string          `json:"summary,omitempty"`
	Data    map[string]any    `json:"data,omitempty"`
	Headers map[string]string `json:"-"`
	body    []byte
}

type Report struct {
	Site        string   `json:"site"`
	Hits        []Hit    `json:"results"`
	Interesting []string `json:"interesting_paths"`
}

var interestingRx = regexp.MustCompile(`(?i)(admin|login|signin|wp-|backup|\.bak|\.sql|\.env|\.git|config|private|internal|staging|dev|test|debug|api|graphql|swagger|console|dashboard|phpmyadmin|cgi-bin|upload|export|secret|token|old|tmp)`)

func normSite(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		s = "https://" + s
	}
	return strings.TrimRight(s, "/")
}

func fetch(ctx context.Context, cl *http.Client, url string) (int, []byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("User-Agent", "wellknown/"+version+" (+https://github.com/byx051/wellknown)")
	res, err := cl.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, maxBody))
	return res.StatusCode, b, res.Header, nil
}

// looksLikeHTML catches soft 404s: sites that answer every path with their html homepage.
func looksLikeHTML(b []byte, ct string) bool {
	head := strings.ToLower(strings.TrimSpace(string(b[:min(len(b), 512)])))
	return strings.HasPrefix(head, "<!doctype html") || strings.HasPrefix(head, "<html") || (strings.Contains(ct, "text/html") && strings.Contains(head, "<html"))
}

func Scan(site string, timeout time.Duration, cl *http.Client) Report {
	site = normSite(site)
	if cl == nil {
		cl = &http.Client{Timeout: timeout}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout*3)
	defer cancel()
	hits := make([]Hit, len(Probes))
	var wg sync.WaitGroup
	for i, p := range Probes {
		wg.Add(1)
		go func(i int, p Probe) {
			defer wg.Done()
			h := Hit{Key: p.Key, URL: site + p.Path}
			st, b, hdr, err := fetch(ctx, cl, h.URL)
			h.Status = st
			if err == nil && st == 200 && len(b) > 0 {
				ct := hdr.Get("Content-Type")
				wantHTML := p.Key == "change-password"
				if wantHTML || !looksLikeHTML(b, ct) {
					h.Found, h.body = true, b
				}
			} else if p.Key == "change-password" && st >= 300 && st < 400 {
				h.Found = true
				h.Summary = []string{"redirects to " + hdr.Get("Location")}
			}
			hits[i] = h
		}(i, p)
	}
	wg.Wait()
	r := Report{Site: site}
	for i := range hits {
		h := &hits[i]
		if h.Found && h.body != nil {
			Parse(h, time.Now())
		}
		r.Hits = append(r.Hits, *h)
	}
	// follow sitemaps listed in robots.txt when /sitemap.xml was missing
	if rb := r.hit("robots"); rb != nil && rb.Found {
		for _, sm := range asStrings(rb.Data["sitemaps"]) {
			if sh := r.hit("sitemap"); sh != nil && !sh.Found {
				st, b, _, err := fetch(ctx, cl, sm)
				if err == nil && st == 200 {
					sh.Found, sh.URL, sh.Status, sh.body = true, sm, st, b
					Parse(sh, time.Now())
				}
			}
		}
		for _, d := range asStrings(rb.Data["disallow"]) {
			if interestingRx.MatchString(d) {
				r.Interesting = append(r.Interesting, d)
			}
		}
	}
	if sh := r.hit("sitemap"); sh != nil && sh.Found {
		for _, u := range asStrings(sh.Data["sample"]) {
			if interestingRx.MatchString(u) {
				r.Interesting = append(r.Interesting, u)
			}
		}
	}
	r.Interesting = dedupe(r.Interesting)
	return r
}

func (r *Report) hit(key string) *Hit {
	for i := range r.Hits {
		if r.Hits[i].Key == key {
			return &r.Hits[i]
		}
	}
	return nil
}

func asStrings(v any) []string {
	s, _ := v.([]string)
	return s
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func Parse(h *Hit, now time.Time) {
	h.Data = map[string]any{}
	switch h.Key {
	case "robots":
		ParseRobots(h)
	case "sitemap":
		ParseSitemap(h)
	case "security", "security-legacy":
		ParseSecurity(h, now)
	case "ads", "app-ads":
		n, sellers := 0, map[string]bool{}
		for _, ln := range lines(h.body) {
			f := strings.Split(ln, ",")
			if len(f) >= 3 {
				n++
				sellers[strings.ToLower(strings.TrimSpace(f[0]))] = true
			}
		}
		h.Summary = []string{fmt.Sprintf("%d seller lines across %d ad systems", n, len(sellers))}
	case "openid":
		var m map[string]any
		if json.Unmarshal(h.body, &m) == nil {
			for _, k := range []string{"issuer", "authorization_endpoint", "token_endpoint", "userinfo_endpoint"} {
				if v, ok := m[k].(string); ok {
					h.Summary = append(h.Summary, k+": "+v)
				}
			}
			h.Data["config"] = m
		}
	case "apple-app":
		ids := regexp.MustCompile(`"([A-Z0-9]{10}\.[A-Za-z0-9.\-]+)"`).FindAllStringSubmatch(string(h.body), -1)
		apps := []string{}
		for _, m := range ids {
			apps = append(apps, m[1])
		}
		apps = dedupe(apps)
		h.Data["apps"] = apps
		h.Summary = []string{fmt.Sprintf("%d ios app ids: %s", len(apps), strings.Join(apps[:min(len(apps), 3)], ", "))}
	case "android-app":
		var arr []struct {
			Target struct {
				Package string `json:"package_name"`
			} `json:"target"`
		}
		if json.Unmarshal(h.body, &arr) == nil {
			pk := []string{}
			for _, a := range arr {
				if a.Target.Package != "" {
					pk = append(pk, a.Target.Package)
				}
			}
			pk = dedupe(pk)
			h.Data["packages"] = pk
			h.Summary = []string{fmt.Sprintf("%d android apps: %s", len(pk), strings.Join(pk[:min(len(pk), 3)], ", "))}
		}
	case "mta-sts":
		h.Summary = lines(h.body)
	case "humans":
		ls := lines(h.body)
		h.Summary = ls[:min(len(ls), 4)]
	case "manifest":
		var m map[string]any
		if json.Unmarshal(h.body, &m) == nil {
			if n, ok := m["name"].(string); ok {
				h.Summary = append(h.Summary, "app name: "+n)
			}
		}
	default:
		h.Summary = []string{fmt.Sprintf("%d bytes", len(h.body))}
	}
}

func lines(b []byte) []string {
	out := []string{}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	sc.Buffer(make([]byte, 1024*1024), maxBody)
	for sc.Scan() {
		ln := strings.TrimSpace(sc.Text())
		if i := strings.Index(ln, "#"); i >= 0 {
			ln = strings.TrimSpace(ln[:i])
		}
		if ln != "" {
			out = append(out, ln)
		}
	}
	return out
}

func ParseRobots(h *Hit) {
	agents, dis, allow, maps := map[string]bool{}, []string{}, 0, []string{}
	for _, ln := range lines(h.body) {
		k, v, ok := strings.Cut(ln, ":")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		switch k {
		case "user-agent":
			agents[v] = true
		case "disallow":
			if v != "" {
				dis = append(dis, v)
			}
		case "allow":
			allow++
		case "sitemap":
			maps = append(maps, v)
		}
	}
	dis = dedupe(dis)
	h.Data["disallow"], h.Data["sitemaps"], h.Data["agents"] = dis, maps, len(agents)
	h.Summary = []string{fmt.Sprintf("%d user agents, %d disallowed paths, %d allow rules, %d sitemaps", len(agents), len(dis), allow, len(maps))}
}

type urlset struct {
	URLs []struct {
		Loc string `xml:"loc"`
	} `xml:"url"`
	Sitemaps []struct {
		Loc string `xml:"loc"`
	} `xml:"sitemap"`
}

func ParseSitemap(h *Hit) {
	var u urlset
	if err := xml.Unmarshal(h.body, &u); err != nil {
		h.Summary = []string{"not valid xml"}
		return
	}
	sample := []string{}
	for _, x := range u.URLs {
		sample = append(sample, strings.TrimSpace(x.Loc))
	}
	child := []string{}
	for _, x := range u.Sitemaps {
		child = append(child, strings.TrimSpace(x.Loc))
	}
	h.Data["urls"], h.Data["children"], h.Data["sample"] = len(u.URLs), child, sample
	if len(child) > 0 {
		h.Summary = append(h.Summary, fmt.Sprintf("sitemap index with %d child sitemaps", len(child)))
	}
	if len(u.URLs) > 0 {
		h.Summary = append(h.Summary, fmt.Sprintf("%d urls listed", len(u.URLs)))
	}
}

func ParseSecurity(h *Hit, now time.Time) {
	fields := map[string][]string{}
	for _, ln := range lines(h.body) {
		k, v, ok := strings.Cut(ln, ":")
		if ok {
			k = strings.ToLower(strings.TrimSpace(k))
			fields[k] = append(fields[k], strings.TrimSpace(v))
		}
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range []string{"contact", "policy", "encryption", "preferred-languages", "hiring"} {
		for _, v := range fields[k] {
			h.Summary = append(h.Summary, k+": "+v)
		}
	}
	if len(fields["contact"]) == 0 {
		h.Summary = append(h.Summary, "missing required contact field")
	}
	if exp := fields["expires"]; len(exp) > 0 {
		if t, err := time.Parse(time.RFC3339, exp[0]); err == nil {
			h.Data["expires"] = t
			if t.Before(now) {
				h.Summary = append(h.Summary, "expired on "+t.Format("2006-01-02"))
			} else {
				h.Summary = append(h.Summary, "expires "+t.Format("2006-01-02"))
			}
		}
	} else {
		h.Summary = append(h.Summary, "missing required expires field")
	}
	h.Data["fields"] = keys
}
