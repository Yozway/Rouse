package agent

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeGitHub serves a rate-limited API and a release page that redirects to tag.
func fakeGitHub(t *testing.T, apiStatus int, tag string) func() {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if apiStatus != 200 {
			w.WriteHeader(apiStatus)
			return
		}
		w.Write([]byte(`{"tag_name":"` + tag + `","assets":[{"name":"x","browser_download_url":"https://example/x"}]}`))
	}))
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "HEAD" || r.URL.Path != "/"+Repo+"/releases/latest" {
			w.WriteHeader(404)
			return
		}
		http.Redirect(w, r, "/"+Repo+"/releases/tag/"+tag, http.StatusFound)
	}))
	oldAPI, oldWeb := githubAPI, githubWeb
	githubAPI, githubWeb = api.URL, web.URL
	return func() { githubAPI, githubWeb = oldAPI, oldWeb; api.Close(); web.Close() }
}

func TestLatestReleaseFromAPI(t *testing.T) {
	defer fakeGitHub(t, 200, "v1.2.3")()
	rel, err := LatestRelease()
	if err != nil || rel.Tag != "v1.2.3" || len(rel.Assets) != 1 {
		t.Fatalf("got %+v, %v", rel, err)
	}
}

func TestLatestReleaseFallsBackWhenRateLimited(t *testing.T) {
	defer fakeGitHub(t, 403, "v0.10.4")()
	rel, err := LatestRelease()
	if err != nil {
		t.Fatal(err)
	}
	if rel.Tag != "v0.10.4" {
		t.Fatalf("tag %q", rel.Tag)
	}
	names := map[string]string{}
	for _, a := range rel.Assets {
		names[a.Name] = a.URL
	}
	for _, n := range []string{assetName(), "SHA256SUMS.txt", "SHA256SUMS.txt.sig"} {
		if !strings.HasSuffix(names[n], "/"+Repo+"/releases/download/v0.10.4/"+n) {
			t.Fatalf("asset %s url %q", n, names[n])
		}
	}
}

func TestLatestReleaseRejectsOddTags(t *testing.T) {
	defer fakeGitHub(t, 429, "v1.0.0%2F..%2Fevil")()
	if rel, err := LatestRelease(); err == nil {
		t.Fatalf("accepted %+v", rel)
	} else if !strings.Contains(err.Error(), "limiting") {
		t.Fatalf("error should explain the rate limit, got %v", err)
	}
}

func TestValidTag(t *testing.T) {
	for tag, ok := range map[string]bool{"v0.10.4": true, "v1.0.0-rc1": true, "": false, "0.10.4": false, "v1/../x": false, "v1?x=1": false} {
		if validTag(tag) != ok {
			t.Errorf("validTag(%q) = %v", tag, !ok)
		}
	}
}
