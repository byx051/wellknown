package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

var version = "1.0.0"

func paint(on bool, code, s string) string {
	if !on {
		return s
	}
	return code + s + "\033[0m"
}

func render(r Report, color bool, all bool) string {
	var b strings.Builder
	found := 0
	for _, h := range r.Hits {
		if h.Found {
			found++
		}
	}
	fmt.Fprintf(&b, "\n%s > %s   %d of %d found\n\n", paint(color, "\033[1m", "wellknown"), r.Site, found, len(r.Hits))
	for _, h := range r.Hits {
		if !h.Found && !all {
			continue
		}
		mark := paint(color, "\033[32m", "+")
		if !h.Found {
			mark = paint(color, "\033[2m", "-")
		}
		path := strings.TrimPrefix(h.URL, r.Site)
		fmt.Fprintf(&b, "  %s %-38s", mark, path)
		if !h.Found {
			st := "no response"
			if h.Status > 0 {
				st = fmt.Sprint(h.Status)
			}
			fmt.Fprintf(&b, "%s\n", paint(color, "\033[2m", st))
			continue
		}
		b.WriteString("\n")
		for _, s := range h.Summary {
			fmt.Fprintf(&b, "      %s\n", paint(color, "\033[2m", s))
		}
	}
	if len(r.Interesting) > 0 {
		fmt.Fprintf(&b, "\n  %s\n", paint(color, "\033[33m", "worth a look"))
		for _, p := range r.Interesting[:min(len(r.Interesting), 25)] {
			fmt.Fprintf(&b, "    %s\n", p)
		}
		if n := len(r.Interesting); n > 25 {
			fmt.Fprintf(&b, "    %s\n", paint(color, "\033[2m", fmt.Sprintf("+%d more (use -json)", n-25)))
		}
	}
	return b.String()
}

func main() {
	jsonOut := flag.Bool("json", false, "print json")
	all := flag.Bool("all", false, "also list files that were not found")
	noColor := flag.Bool("no-color", false, "plain output")
	timeout := flag.Duration("timeout", 10*time.Second, "per request timeout")
	showVer := flag.Bool("version", false, "print version")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "wellknown: map a site from its public well known files (robots, sitemaps, security.txt, app links ...)\n\nusage: wellknown [flags] site ...")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVer {
		fmt.Println("wellknown", version)
		return
	}
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	reports := []Report{}
	for _, s := range flag.Args() {
		reports = append(reports, Scan(s, *timeout, nil))
	}
	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(reports)
		return
	}
	fi, _ := os.Stdout.Stat()
	color := !*noColor && fi.Mode()&os.ModeCharDevice != 0
	for _, r := range reports {
		fmt.Print(render(r, color, *all))
	}
}
