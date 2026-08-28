package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestForgePackages_ContainerFromRegistry(t *testing.T) {
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/_catalog":
			_, _ = w.Write([]byte(`{"repositories":["xcorp/lab","xcorp/other"]}`))
		case "/v2/xcorp/lab/tags/list":
			_, _ = w.Write([]byte(`{"name":"xcorp/lab","tags":["latest","ci-1"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer reg.Close()
	t.Setenv("XVPN_REGISTRY_INTERNAL_URL", reg.URL)

	app, _ := newTestApp(t)
	router := NewRouter(app)
	_, aliceTok, _ := seedLabWithAlice(t, app, router, store.ProjectRoleDeveloper)

	rec := doJSONPkg(t, router, http.MethodGet, "/api/xgit/packages", nil, aliceTok)
	var listed struct {
		Items []forgePackageJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	var found *forgePackageJSON
	for i := range listed.Items {
		if listed.Items[i].Kind == store.ForgePackageKindContainer && listed.Items[i].ProjectSlug == "xcorp/lab" {
			found = &listed.Items[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("container package missing: %+v", listed.Items)
	}
	if found.Latest != "latest" || len(found.Versions) != 2 {
		t.Fatalf("unexpected container item: %+v", found)
	}
	if found.RegistryURL != "https://registry.corp.ihuull.com/xcorp/lab" {
		t.Fatalf("registry_url = %q", found.RegistryURL)
	}

	rec = doJSONPkg(t, router, http.MethodGet, "/api/projects/xcorp/lab/packages", nil, aliceTok)
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	found = nil
	for i := range listed.Items {
		if listed.Items[i].Kind == store.ForgePackageKindContainer {
			found = &listed.Items[i]
			break
		}
	}
	if found == nil {
		t.Fatal("project packages missing container")
	}
}
