package installman

import (
	"net/http/httptest"
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

func TestHostOK(t *testing.T) {
	g := NewGitHub("https://api.github.com", "example/fetchhost", "0.1.0", pkgman.Time_Second, pkgman.Time_Second)
	cases := []struct {
		scheme, host string
		ok           bool
	}{
		{"https", "api.github.com", true},
		{"https", "github.com", true},
		{"https", "release-assets.githubusercontent.com", true},
		{"https", "objects.githubusercontent.com", true},
		{"http", "github.com", false},
		{"http", "api.github.com", false},
		{"", "github.com", false},
		{"https", "example.com", false},
		{"https", "github.com.example.com", false},
		{"https", "raw.githubusercontent.com", false},
		{"https", "", false},
	}
	for _, c := range cases {
		if got := g.hostOK(c.scheme, c.host); got != c.ok {
			t.Errorf("hostOK(%q, %q) = %v, want %v", c.scheme, c.host, got, c.ok)
		}
	}
	// Another API base is allowed in place of api.github.com.
	g = NewGitHub("https://git.example.com/api/v3/", "example/fetchhost", "0.1.0", pkgman.Time_Second, pkgman.Time_Second)
	if !g.hostOK("https", "git.example.com") || g.hostOK("https", "api.github.com") || !g.hostOK("https", "github.com") {
		t.Error("custom API base hosts")
	}
	if g.apiBase != "https://git.example.com/api/v3" {
		t.Errorf("apiBase %q keeps its trailing slash", g.apiBase)
	}
}

func TestNextPage(t *testing.T) {
	cases := map[string]string{
		`<https://api.github.com/repositories/1/releases?page=2>; rel="next", <https://api.github.com/repositories/1/releases?page=5>; rel="last"`: "https://api.github.com/repositories/1/releases?page=2",
		`<https://api.github.com/x?page=1>; rel="prev", <https://api.github.com/x?page=3>; rel="next"`:                                             "https://api.github.com/x?page=3",
		`<https://api.github.com/x?page=2>; type="text"; rel="next"`:                                                                               "https://api.github.com/x?page=2",
		`<https://api.github.com/x?page=1>; rel="first", <https://api.github.com/x?page=4>; rel="last"`:                                            "",
		``:                    "",
		`garbage`:             "",
		`rel="next"`:          "",
		`<x>; rel=next`:       "",
		`<x>; rel="nextpage"`: "",
	}
	for in, want := range cases {
		if got := nextPage(in); got != want {
			t.Errorf("nextPage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResetTime(t *testing.T) {
	if got, want := resetTime("1700000000"), "at "+pkgman.Time_Unix(1700000000, 0).Format("15:04"); got != want {
		t.Errorf("resetTime = %q, want %q", got, want)
	}
	for _, in := range []string{"", "soon", "0", "-5", "1.5", "99999999999999999999"} {
		if got := resetTime(in); got != "in up to an hour" {
			t.Errorf("resetTime(%q) = %q", in, got)
		}
	}
}

// timeoutErr is a network error that timed out.
type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestNetErrorAndTooLarge(t *testing.T) {
	stopped, cancel := pkgman.Context_WithCancel(ctx())
	cancel()
	cases := []struct {
		ctx    pkgman.Context_Context
		err    error
		reason string
	}{
		{stopped, pkgman.Errors_New("anything"), "it was stopped"},
		{ctx(), &pkgman.Net_DNSError{Err: "no such host", Name: "example.com"}, "the address could not be found (offline or no DNS)"},
		{ctx(), pkgman.Syscall_ECONNREFUSED, "the connection was refused"},
		{ctx(), timeoutErr{}, "it took too long"},
		{ctx(), pkgman.Errors_New("redirected to a host that is not allowed: example.com"), "the connection failed"}, // text is not matched
		{ctx(), pkgman.Errors_New("boom"), "the connection failed"},
	}
	for _, c := range cases {
		e := netError(c.ctx, "example.com", c.err)
		wantID(t, e, "installman.download_failed")
		if e.Args["host"] != "example.com" || e.Args["reason"] != c.reason {
			t.Errorf("%v: args %v, want reason %q", c.err, e.Args, c.reason)
		}
	}

	// The refused redirect is found by its type, also when wrapped.
	refused := &pkgman.Net_url_Error{Op: "Get", URL: "https://github.com/x", Err: &redirectRefused{url: "https://example.com/y"}}
	e := netError(ctx(), "github.com", refused)
	wantID(t, e, "installman.host_not_allowed")
	if e.Args["url"] != "https://example.com/y" {
		t.Errorf("args %v", e.Args)
	}

	e = tooLarge("fetchhost_0.2.0_linux_amd64.tar.gz", 100<<20)
	wantID(t, e, "installman.too_large")
	if e.Args["file"] != "fetchhost_0.2.0_linux_amd64.tar.gz" || e.Args["limit"] != "100 MB" {
		t.Errorf("args %v", e.Args)
	}
}

// testGitHub serves a fake release list over HTTPS on this machine. The
// client keeps its own rules; only its transport is swapped so it trusts the
// test certificate.
func testGitHub(t *testing.T, repo string, handler func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string)) (*GitHub, *httptest.Server) {
	t.Helper()
	var base string
	srv := httptest.NewTLSServer(pkgman.Net_http_HandlerFunc(func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request) {
		handler(w, r, base)
	}))
	t.Cleanup(srv.Close)
	base = srv.URL
	g := NewGitHub(srv.URL, repo, "0.1.0", 5*pkgman.Time_Second, 5*pkgman.Time_Second)
	g.client.Transport = srv.Client().Transport
	return g, srv
}

func releaseJSON(items ...string) string {
	return "[" + pkgman.Strings_Join(items, ",") + "]"
}

func relItem(base, tag string, draft, pre bool) string {
	b := map[bool]string{true: "true", false: "false"}
	return `{"tag_name": "` + tag + `", "draft": ` + b[draft] + `, "prerelease": ` + b[pre] + `, "assets": [` +
		`{"name": "SHA256SUMS", "size": 10, "browser_download_url": "` + base + `/dl/small"}]}`
}

func TestGitHubReleases(t *testing.T) {
	var pages int
	g, _ := testGitHub(t, "example/fetchhost", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
		pages++
		if r.Header.Get("User-Agent") != "fetchhost/0.1.0" || r.Header.Get("Accept") != "application/vnd.github+json" {
			w.WriteHeader(400)
			return
		}
		switch r.URL.Path {
		case "/repos/example/fetchhost/releases":
			if r.URL.Query().Get("per_page") != "100" {
				w.WriteHeader(400)
				return
			}
			w.Header().Set("Link", `<`+base+`/page2>; rel="next", <`+base+`/page2>; rel="last"`)
			w.Write([]byte(releaseJSON(relItem(base, "v0.3.0", false, false), relItem(base, "v0.4.0", true, false))))
		case "/page2":
			w.Write([]byte(releaseJSON(relItem(base, "v0.2.0-dev.1", false, true), relItem(base, "release-1", false, false),
				relItem(base, "0.5.0", false, false), relItem(base, "v0.6", false, false))))
		default:
			w.WriteHeader(404)
		}
	})
	list, err := g.Releases(ctx())
	if err != nil {
		t.Fatal(err)
	}
	// Drafts and tags that are not v-versions are left out.
	if got := versionsOf(list); got != "0.3.0,0.2.0-dev.1" || pages != 2 {
		t.Fatalf("got %s over %d pages", got, pages)
	}
	if list[0].Prerelease || !list[1].Prerelease || list[0].Tag != "v0.3.0" {
		t.Errorf("flags %+v", list)
	}
	if a := list[0].Assets["SHA256SUMS"]; a.Size != 10 || !pkgman.Strings_HasSuffix(a.URL, "/dl/small") {
		t.Errorf("asset %+v", a)
	}
}

func TestGitHubReleasesPageLimit(t *testing.T) {
	var pages int
	g, _ := testGitHub(t, "example/fetchhost", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
		pages++
		w.Header().Set("Link", `<`+base+`/more>; rel="next"`)
		w.Write([]byte("[]"))
	})
	if _, err := g.Releases(ctx()); err != nil {
		t.Fatal(err)
	}
	if pages != maxPages {
		t.Errorf("read %d pages, want at most %d", pages, maxPages)
	}
}

func TestGitHubErrors(t *testing.T) {
	cases := []struct {
		name    string
		handler func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string)
		id      string
		arg     [2]string
	}{
		{"rate limited", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", "1700000000")
			w.WriteHeader(403)
		}, "installman.rate_limited", [2]string{"reset", "at " + pkgman.Time_Unix(1700000000, 0).Format("15:04")}},
		{"rate limited with 429", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(429)
		}, "installman.rate_limited", [2]string{"reset", "in up to an hour"}},
		{"forbidden, not a limit", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
			w.WriteHeader(403)
		}, "installman.download_failed", [2]string{"reason", "the server answered 403"}},
		{"not found", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
			w.WriteHeader(404)
		}, "installman.repo_not_found", [2]string{"repo", "example/fetchhost"}},
		{"server error", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
			w.WriteHeader(500)
		}, "installman.download_failed", [2]string{"reason", "the server answered 500"}},
		{"not JSON", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
			w.Write([]byte("<html>"))
		}, "installman.api_bad", [2]string{}},
		{"next page elsewhere", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
			w.Header().Set("Link", `<https://example.com/page2>; rel="next"`)
			w.Write([]byte("[]"))
		}, "installman.api_bad", [2]string{}},
		{"next page over http", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
			w.Header().Set("Link", `<`+pkgman.Strings_Replace(base, "https:", "http:", 1)+`/page2>; rel="next"`)
			w.Write([]byte("[]"))
		}, "installman.api_bad", [2]string{}},
		{"page too large", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
			w.Write([]byte("["))
			chunk := []byte(pkgman.Strings_Repeat(" ", 1<<20))
			for i := 0; i <= maxPageBytes>>20; i++ {
				w.Write(chunk)
			}
			w.Write([]byte("]"))
		}, "installman.api_bad", [2]string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g, _ := testGitHub(t, "example/fetchhost", c.handler)
			_, err := g.Releases(ctx())
			wantID(t, err, c.id)
			if c.arg[0] != "" && err.Args[c.arg[0]] != c.arg[1] {
				t.Errorf("%s = %q, want %q", c.arg[0], err.Args[c.arg[0]], c.arg[1])
			}
		})
	}
}

func TestGitHubDownload(t *testing.T) {
	g, srv := testGitHub(t, "example/fetchhost", func(w pkgman.Net_http_ResponseWriter, r *pkgman.Net_http_Request, base string) {
		switch r.URL.Path {
		case "/dl/small":
			w.Write([]byte("0123456789"))
		case "/dl/stream": // no length given up front
			for i := 0; i < 5; i++ {
				w.Write([]byte(pkgman.Strings_Repeat("x", 1000)))
			}
		case "/dl/moved":
			pkgman.Net_http_Redirect(w, r, "/dl/small", 302)
		case "/dl/away":
			pkgman.Net_http_Redirect(w, r, "https://example.com/file?token=x", 302)
		case "/dl/plain":
			pkgman.Net_http_Redirect(w, r, pkgman.Strings_Replace(base, "https:", "http:", 1)+"/dl/small", 302)
		case "/dl/loop":
			pkgman.Net_http_Redirect(w, r, "/dl/loop", 302)
		default:
			w.WriteHeader(404)
		}
	})
	asset := func(path string, size int64) models.ReleaseAsset {
		return models.ReleaseAsset{Name: path[4:], Size: size, URL: srv.URL + path}
	}
	var buf pkgman.Bytes_Buffer
	if err := g.Download(ctx(), asset("/dl/small", 10), &buf, 10); err != nil || buf.String() != "0123456789" {
		t.Errorf("small: %q %v", buf.String(), err)
	}
	buf.Reset()
	if err := g.Download(ctx(), asset("/dl/moved", 0), &buf, 10); err != nil || buf.String() != "0123456789" {
		t.Errorf("redirect on the same host: %q %v", buf.String(), err)
	}

	wantID(t, g.Download(ctx(), asset("/dl/small", 11), &pkgman.Bytes_Buffer{}, 10), "installman.too_large") // listed size
	wantID(t, g.Download(ctx(), asset("/dl/small", 0), &pkgman.Bytes_Buffer{}, 9), "installman.too_large")   // sent length
	wantID(t, g.Download(ctx(), asset("/dl/stream", 0), &pkgman.Bytes_Buffer{}, 4000), "installman.too_large")

	// A refused redirect names where it was sent, without the query.
	e := g.Download(ctx(), asset("/dl/away", 0), &pkgman.Bytes_Buffer{}, 10)
	wantID(t, e, "installman.host_not_allowed")
	if e.Args["url"] != "https://example.com/file" {
		t.Errorf("redirect away: %v", e.Args)
	}
	e = g.Download(ctx(), asset("/dl/plain", 0), &pkgman.Bytes_Buffer{}, 10)
	wantID(t, e, "installman.host_not_allowed")
	if !pkgman.Strings_HasPrefix(e.Args["url"], "http://") {
		t.Errorf("redirect over http: %v", e.Args)
	}
	e = g.Download(ctx(), asset("/dl/loop", 0), &pkgman.Bytes_Buffer{}, 10)
	wantID(t, e, "installman.download_failed")

	plain := models.ReleaseAsset{Name: "x", URL: pkgman.Strings_Replace(srv.URL, "https:", "http:", 1) + "/dl/small"}
	wantID(t, g.Download(ctx(), plain, &buf, 10), "installman.host_not_allowed")
	wantID(t, g.Download(ctx(), models.ReleaseAsset{Name: "x", URL: "https://example.com/x"}, &buf, 10), "installman.host_not_allowed")
	wantID(t, g.Download(ctx(), models.ReleaseAsset{Name: "x", URL: "::not a url"}, &buf, 10), "installman.host_not_allowed")
	wantID(t, g.Download(ctx(), asset("/dl/none", 0), &buf, 10), "installman.repo_not_found")

	// A closed server refuses the connection.
	srv.Close()
	e = g.Download(ctx(), asset("/dl/small", 0), &buf, 10)
	wantID(t, e, "installman.download_failed")
	if e.Args["reason"] != "the connection was refused" {
		t.Errorf("closed server: %v", e.Args)
	}
}
