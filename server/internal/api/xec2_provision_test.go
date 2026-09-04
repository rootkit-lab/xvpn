package api

import (
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// A injecção cloud-init é opt-in: só as golden images do XVDI recebem o seed
// NoCloud (cidata), porque só elas dependem do enroll de primeiro boot. As
// restantes imagens mantêm o comportamento legado metadata-only (#174).
func TestBuildXEC2Spec_CloudInitSeedOnlyForXVDI(t *testing.T) {
	app, _ := newTestApp(t)

	tests := []struct {
		name     string
		imageID  string
		osType   string
		wantSeed bool
	}{
		{"xvdi golden image", store.XEC2ImageXVDIUbuntu2404, "linux", true},
		{"ubuntu desktop", store.XEC2ImageUbuntu2404Desktop, "linux", false},
		{"ubuntu server", store.XEC2ImageUbuntu2404, "linux", false},
		{"windows", store.XEC2ImageWin2022, "windows", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spec, err := app.buildXEC2Spec(store.XEC2Instance{
				Name:     "ws-test",
				ImageID:  tc.imageID,
				OSType:   tc.osType,
				VCPU:     1,
				MemoryMB: 2048,
			}, "create")
			if err != nil {
				t.Fatalf("buildXEC2Spec: %v", err)
			}
			if spec.CloudInitSeed != tc.wantSeed {
				t.Fatalf("CloudInitSeed = %v, want %v (image %s)", spec.CloudInitSeed, tc.wantSeed, tc.imageID)
			}
			// O seed nunca é escolhido pelo caller: o path é derivado da
			// instância dentro do driver.
			if spec.SeedISOPath != "" {
				t.Fatalf("SeedISOPath deve ser vazio no spec construído: %q", spec.SeedISOPath)
			}
		})
	}
}
