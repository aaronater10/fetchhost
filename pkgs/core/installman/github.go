package installman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// GitHub asset downloads go to github.com, which redirects to one of these.
var assetHosts = []string{
	"github.com",
	"release-assets.githubusercontent.com",
	"objects.githubusercontent.com",
}

const (
	maxPageBytes = 10 << 20 // one page of the release list
	maxPages     = 10       // 100 releases each
	maxRedirects = 5
)

// GitHub reads releases of a public repo anonymously: no token or login.
type GitHub struct {
	apiBase string
	repo    string
	agent   string
	allowed map[string]bool
	client  *pkgman.Net_http_Client
}

// NewGitHub sets up the client. connect limits making a connection; total
// limits a whole request, download included.
func NewGitHub(apiBase, repo, appVersion string, connect, total pkgman.Time_Duration) *GitHub {
	g := &GitHub{
		apiBase: pkgman.Strings_TrimRight(apiBase, "/"),
		repo:    repo,
		agent:   "fetchhost/" + appVersion,
		allowed: map[string]bool{},
	}
	if u, err := pkgman.Net_url_Parse(apiBase); err == nil {
		g.allowed[u.Hostname()] = true
	}
	for _, h := range assetHosts {
		g.allowed[h] = true
	}
	dialer := &pkgman.Net_Dialer{Timeout: connect}
	g.client = &pkgman.Net_http_Client{
		Timeout: total,
		Transport: &pkgman.Net_http_Transport{
			Proxy:                 pkgman.Net_http_ProxyFromEnvironment,
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   connect,
			ResponseHeaderTimeout: total,
			ForceAttemptHTTP2:     true,
		},
		CheckRedirect: func(req *pkgman.Net_http_Request, via []*pkgman.Net_http_Request) error {
			if len(via) >= maxRedirects {
				return pkgman.Errors_New("too many redirects")
			}
			if !g.hostOK(req.URL.Scheme, req.URL.Hostname()) {
				return &redirectRefused{url: req.URL.Scheme + "://" + req.URL.Host + req.URL.EscapedPath()}
			}
			return nil
		},
	}
	return g
}

func (g *GitHub) hostOK(scheme, host string) bool {
	return scheme == "https" && g.allowed[host]
}

// Releases reads every page of the release list. Drafts and tags that are
// not versions are left out.
func (g *GitHub) Releases(ctx pkgman.Context_Context) ([]models.AppRelease, *models.AppError) {
	next := g.apiBase + "/repos/" + g.repo + "/releases?per_page=100"
	var out []models.AppRelease
	for page := 0; next != "" && page < maxPages; page++ {
		resp, err := g.get(ctx, next, "application/vnd.github+json")
		if err != nil {
			return nil, err
		}
		body, rerr := pkgman.IO_ReadAll(pkgman.IO_LimitReader(resp.Body, maxPageBytes+1))
		resp.Body.Close()
		if rerr != nil {
			return nil, netError(ctx, g.host(next), rerr)
		}
		if len(body) > maxPageBytes {
			return nil, models.NewAppError("installman.api_bad", pkgman.Errors_New("the release list is too large"))
		}
		var list []struct {
			Tag        string `json:"tag_name"`
			Draft      bool   `json:"draft"`
			Prerelease bool   `json:"prerelease"`
			Assets     []struct {
				Name string `json:"name"`
				Size int64  `json:"size"`
				URL  string `json:"browser_download_url"`
			} `json:"assets"`
		}
		if jerr := pkgman.JSON_Unmarshal(body, &list); jerr != nil {
			return nil, models.NewAppError("installman.api_bad", pkgman.Errors_New("the release list is not valid JSON"))
		}
		for _, r := range list {
			v := pkgman.Strings_TrimPrefix(r.Tag, "v")
			if r.Draft || !pkgman.Strings_HasPrefix(r.Tag, "v") || !validVersion(v) {
				continue
			}
			rel := models.AppRelease{Version: v, Tag: r.Tag, Prerelease: r.Prerelease, Assets: map[string]models.ReleaseAsset{}}
			for _, a := range r.Assets {
				rel.Assets[a.Name] = models.ReleaseAsset{Name: a.Name, Size: a.Size, URL: a.URL}
			}
			out = append(out, rel)
		}
		next = nextPage(resp.Header.Get("Link"))
		if next != "" {
			if u, perr := pkgman.Net_url_Parse(next); perr != nil || !g.hostOK(u.Scheme, u.Hostname()) {
				return nil, models.NewAppError("installman.api_bad", pkgman.Errors_New("the next page is on a host that is not allowed"))
			}
		}
	}
	return out, nil
}

// Download saves one asset, refusing more than max bytes.
func (g *GitHub) Download(ctx pkgman.Context_Context, a models.ReleaseAsset, w pkgman.IO_Writer, max int64) *models.AppError {
	if a.Size > max {
		return tooLarge(a.Name, max)
	}
	resp, err := g.get(ctx, a.URL, "application/octet-stream")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.ContentLength > max {
		return tooLarge(a.Name, max)
	}
	n, cerr := pkgman.IO_Copy(w, pkgman.IO_LimitReader(resp.Body, max+1))
	if cerr != nil {
		return netError(ctx, g.host(a.URL), cerr)
	}
	if n > max {
		return tooLarge(a.Name, max)
	}
	return nil
}

// get does one GET on an allowed HTTPS host and turns failures into clear
// errors. A 200 answer is returned with its body open.
func (g *GitHub) get(ctx pkgman.Context_Context, raw, accept string) (*pkgman.Net_http_Response, *models.AppError) {
	u, perr := pkgman.Net_url_Parse(raw)
	if perr != nil || !g.hostOK(u.Scheme, u.Hostname()) {
		return nil, models.NewAppError("installman.host_not_allowed", nil).With("url", raw)
	}
	req, rerr := pkgman.Net_http_NewRequestWithContext(ctx, pkgman.Net_http_MethodGet, raw, nil)
	if rerr != nil {
		return nil, models.NewAppError("installman.host_not_allowed", nil).With("url", raw)
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", g.agent)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, netError(ctx, u.Hostname(), err)
	}
	if resp.StatusCode == pkgman.Net_http_StatusOK {
		return resp, nil
	}
	resp.Body.Close()
	switch {
	case (resp.StatusCode == pkgman.Net_http_StatusForbidden || resp.StatusCode == pkgman.Net_http_StatusTooManyRequests) &&
		resp.Header.Get("X-RateLimit-Remaining") == "0":
		return nil, models.NewAppError("installman.rate_limited", nil).With("reset", resetTime(resp.Header.Get("X-RateLimit-Reset")))
	case resp.StatusCode == pkgman.Net_http_StatusNotFound:
		return nil, models.NewAppError("installman.repo_not_found", nil).With("repo", g.repo)
	}
	return nil, models.NewAppError("installman.download_failed", nil).With("host", u.Hostname()).
		With("reason", "the server answered "+pkgman.Strconv_Itoa(resp.StatusCode))
}

func (g *GitHub) host(raw string) string {
	if u, err := pkgman.Net_url_Parse(raw); err == nil {
		return u.Hostname()
	}
	return "the server"
}

// nextPage finds rel="next" in a Link header.
func nextPage(link string) string {
	for _, part := range pkgman.Strings_Split(link, ",") {
		fields := pkgman.Strings_Split(part, ";")
		if len(fields) < 2 {
			continue
		}
		for _, f := range fields[1:] {
			if pkgman.Strings_TrimSpace(f) == `rel="next"` {
				url := pkgman.Strings_TrimSpace(fields[0])
				return pkgman.Strings_TrimSuffix(pkgman.Strings_TrimPrefix(url, "<"), ">")
			}
		}
	}
	return ""
}

// resetTime turns X-RateLimit-Reset (Unix seconds) into a local time.
func resetTime(s string) string {
	n, err := pkgman.Strconv_ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return "in up to an hour"
	}
	return "at " + pkgman.Time_Unix(n, 0).Format("15:04")
}

// netError says in plain words why a request failed.
// redirectRefused is a redirect to an address that is not allowed. The url
// leaves out the query, which can hold a download token.
type redirectRefused struct{ url string }

func (e *redirectRefused) Error() string { return "redirect to an address that is not allowed" }

func netError(ctx pkgman.Context_Context, host string, err error) *models.AppError {
	var dns *pkgman.Net_DNSError
	var nerr pkgman.Net_Error
	var refused *redirectRefused
	reason := "the connection failed"
	switch {
	case ctx.Err() != nil:
		reason = "it was stopped"
	case pkgman.Errors_As(err, &refused):
		return models.NewAppError("installman.host_not_allowed", nil).With("url", refused.url)
	case pkgman.Errors_As(err, &dns):
		reason = "the address could not be found (offline or no DNS)"
	case pkgman.Errors_Is(err, pkgman.Syscall_ECONNREFUSED):
		reason = "the connection was refused"
	case pkgman.Errors_As(err, &nerr) && nerr.Timeout():
		reason = "it took too long"
	}
	return models.NewAppError("installman.download_failed", nil).With("host", host).With("reason", reason)
}

func tooLarge(name string, max int64) *models.AppError {
	return models.NewAppError("installman.too_large", nil).With("file", name).
		With("limit", pkgman.Strconv_Itoa(int(max>>20))+" MB")
}
