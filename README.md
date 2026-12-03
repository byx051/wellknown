# wellknown

<p>
  <a href="https://github.com/byx051/wellknown/releases"><img src="https://img.shields.io/github/v/release/byx051/wellknown?style=flat-square&labelColor=000&color=222&label=release" alt="release"></a>
  <a href="https://github.com/byx051/wellknown/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/byx051/wellknown/ci.yml?style=flat-square&labelColor=000&label=tests" alt="tests"></a>
  <img src="https://img.shields.io/github/go-mod/go-version/byx051/wellknown?style=flat-square&labelColor=000&color=222" alt="go">
  <img src="https://img.shields.io/badge/dependencies-0-222?style=flat-square&labelColor=000" alt="zero dependencies">
  <img src="https://img.shields.io/github/license/byx051/wellknown?style=flat-square&labelColor=000&color=222" alt="license">
</p>

map a website from the files it publishes about itself. wellknown pulls robots.txt, sitemaps, security.txt, app links, openid config, ads.txt, mta-sts and more in parallel, summarises each one and lists the disallowed or sitemap paths that are worth a closer look (admin panels, staging, backups, apis).

## install

binaries for linux, macos and windows are on [releases](https://github.com/byx051/wellknown/releases), or:

```bash
go install github.com/byx051/wellknown@latest
```

## use

```
$ wellknown shop.example

wellknown > https://shop.example   6 of 15 found

  + /robots.txt
      3 user agents, 14 disallowed paths, 2 allow rules, 1 sitemaps
  + /sitemap.xml
      412 urls listed
  + /.well-known/security.txt
      contact: mailto:security@shop.example
      policy: https://shop.example/security
      expires 2027-03-01
  + /.well-known/change-password
      redirects to /account/password
  + /.well-known/assetlinks.json
      1 android apps: com.shopexample.app
  + /ads.txt
      9 seller lines across 4 ad systems

  worth a look
    /admin/
    /api/internal/
    /staging/
    https://shop.example/export/orders
```

`-all` also lists what was missing, `-json` gives everything including the full disallow list and sitemap sample, `-timeout` sets the per request limit.

## what it checks

robots.txt, sitemap.xml (or the sitemaps robots.txt points to), /.well-known/security.txt and /security.txt (flags missing contact or an expired file), humans.txt, ads.txt, app-ads.txt, openid-configuration, apple-app-site-association, assetlinks.json, change-password, mta-sts.txt, nodeinfo, host-meta and manifest.json.

sites that answer every path with their html homepage (soft 404s) are detected, so they do not show up as found.

## license

mit
