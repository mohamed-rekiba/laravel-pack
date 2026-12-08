package native

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/web"
)

// answer runs the launch secret on a request, with a handler that answers
// "app".
func answer(t *testing.T, launch LaunchSecret, req *http.Request) *web.Response {
	t.Helper()
	return launch.Handle(web.NewRequest(req), func(*web.Request) *web.Response { return web.Text("app") })
}

func TestLaunchSecretRefusesARequestWithoutIt(t *testing.T) {
	launch, err := NewLaunchSecret()
	if err != nil {
		t.Fatal(err)
	}
	if res := answer(t, launch, httptest.NewRequest(http.MethodGet, "/", nil)); res.Status != http.StatusForbidden {
		t.Errorf("status = %d, want 403", res.Status)
	}

	wrong := httptest.NewRequest(http.MethodGet, "/", nil)
	wrong.AddCookie(&http.Cookie{Name: LaunchCookie, Value: "not-the-secret"})
	if res := answer(t, launch, wrong); res.Status != http.StatusForbidden {
		t.Errorf("status with a wrong cookie = %d, want 403", res.Status)
	}
}

func TestLaunchSecretOpensTheWindowOnce(t *testing.T) {
	launch, err := NewLaunchSecret()
	if err != nil {
		t.Fatal(err)
	}

	res := answer(t, launch, httptest.NewRequest(http.MethodGet, launch.OpenPath("/"), nil))
	if res.Status != http.StatusFound && res.Status != http.StatusSeeOther {
		t.Fatalf("status = %d, want a redirect", res.Status)
	}
	if got := res.Header.Get("Location"); got != "/" {
		t.Errorf("Location = %q, want /", got)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == LaunchCookie {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" {
		t.Fatalf("cookie = %+v, want an HttpOnly, SameSite=Strict cookie for /", cookie)
	}

	next := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	next.AddCookie(cookie)
	if res := answer(t, launch, next); res.Status != 0 && res.Status != http.StatusOK || string(res.Body) != "app" {
		t.Errorf("a request with the cookie got %d %q, want the app", res.Status, res.Body)
	}

	wrongOpen := httptest.NewRequest(http.MethodGet, strings.Replace(launch.OpenPath("/"), "secret=", "secret=x", 1), nil)
	if res := answer(t, launch, wrongOpen); res.Status != http.StatusForbidden {
		t.Errorf("open with a wrong secret = %d, want 403", res.Status)
	}
}

func TestLaunchSecretOpensTheWindowOnThePathOfTheApp(t *testing.T) {
	launch, err := NewLaunchSecret()
	if err != nil {
		t.Fatal(err)
	}
	for next, want := range map[string]string{
		"/auth/callback?code=1&state=a b": "/auth/callback?code=1&state=a b",
		"//example.com/":                  "/",
		`/\example.com/`:                  "/",
		"https://example.com/":            "/",
	} {
		res := answer(t, launch, httptest.NewRequest(http.MethodGet, launch.OpenPath(next), nil))
		if got := res.Header.Get("Location"); got != want {
			t.Errorf("open on %q: Location = %q, want %q", next, got, want)
		}
	}
}

func TestLaunchSecretAcceptsTheHeader(t *testing.T) {
	launch, err := NewLaunchSecret()
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(LaunchHeader, launch.Value())
	if res := answer(t, launch, req); string(res.Body) != "app" {
		t.Errorf("a request with the header got %d, want the app", res.Status)
	}
}

func TestLaunchSecretAnswersTheReadyPathItself(t *testing.T) {
	launch, err := NewLaunchSecret()
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, ReadyPath, nil)
	req.Header.Set(LaunchHeader, launch.Value())
	if res := answer(t, launch, req); res.Status != http.StatusNoContent || string(res.Body) == "app" {
		t.Errorf("the ready path got %d %q, want 204 from the middleware", res.Status, res.Body)
	}
	if res := answer(t, launch, httptest.NewRequest(http.MethodGet, ReadyPath, nil)); res.Status != http.StatusForbidden {
		t.Errorf("the ready path without the secret got %d, want 403", res.Status)
	}
}

func TestEachLaunchSecretIsNew(t *testing.T) {
	a, err := NewLaunchSecret()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewLaunchSecret()
	if err != nil {
		t.Fatal(err)
	}
	if a.Value() == b.Value() || len(a.Value()) < 32 {
		t.Errorf("secrets %q and %q, want two different values of at least 32 characters", a.Value(), b.Value())
	}
}
