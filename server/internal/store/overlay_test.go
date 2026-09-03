package store

import (
	"fmt"
	"net"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func overlayTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&Device{}, &MeshServer{}, &OverlayNetwork{}, &NetworkMember{}, &NetworkRule{},
		&User{}, &Client{}, &ClientMember{},
	); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSeedOverlayNetworks_CreatesInfraUsersAndRules(t *testing.T) {
	db := overlayTestDB(t)
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatal(err)
	}
	infra, err := NetworkByKind(db, NetworkKindInfra)
	if err != nil || infra.CIDR != InfraCIDR || infra.Exit {
		t.Fatalf("infra: %+v %v", infra, err)
	}
	users, err := NetworkByKind(db, NetworkKindUsers)
	if err != nil || users.CIDR != UsersCIDR || !users.Exit {
		t.Fatalf("users: %+v %v", users, err)
	}
	var n int64
	if err := db.Model(&NetworkRule{}).Count(&n).Error; err != nil || n != 4 {
		t.Fatalf("regras: %d %v", n, err)
	}
}

func TestSeedOverlayNetworks_MovesUserOffInfra(t *testing.T) {
	db := overlayTestDB(t)
	u := User{Username: "alice", PasswordHash: "x"}
	if err := db.AutoMigrate(&User{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	d := Device{UserID: u.ID, Name: "note", PublicKey: "k1", AllowedIP: "10.66.66.9/32"}
	if err := db.Create(&d).Error; err != nil {
		t.Fatal(err)
	}
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&d, d.ID).Error; err != nil {
		t.Fatal(err)
	}
	users, _ := NetworkByKind(db, NetworkKindUsers)
	if d.NetworkID != users.ID || !CIDRContainsIP(UsersCIDR, d.AllowedIP) {
		t.Fatalf("user deveria ir para users, obtido net=%d ip=%s", d.NetworkID, d.AllowedIP)
	}
}

func TestSeedOverlayNetworks_KeepsMeshOnInfra(t *testing.T) {
	db := overlayTestDB(t)
	if err := db.AutoMigrate(&User{}); err != nil {
		t.Fatal(err)
	}
	u := User{Username: "ops", PasswordHash: "x"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	d := Device{UserID: u.ID, Name: "mesh-data", PublicKey: "k2", AllowedIP: "10.66.66.8/32"}
	if err := db.Create(&d).Error; err != nil {
		t.Fatal(err)
	}
	s := MeshServer{BitLaunchID: "m", Name: "data", Hostname: "data", Role: ServerRoleMesh, DeviceID: &d.ID}
	if err := db.Create(&s).Error; err != nil {
		t.Fatal(err)
	}
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&d, d.ID).Error; err != nil {
		t.Fatal(err)
	}
	infra, _ := NetworkByKind(db, NetworkKindInfra)
	if d.NetworkID != infra.ID || d.AllowedIP != "10.66.66.8/32" {
		t.Fatalf("mesh deveria manter o /32 da infra, obtido net=%d ip=%s", d.NetworkID, d.AllowedIP)
	}
}

func TestValidateOverlayCIDR(t *testing.T) {
	if err := ValidateOverlayCIDR(NetworkKindCustom, "10.10.1.0/24", nil); err == nil {
		t.Fatal("10.10 deveria ser recusado")
	}
	if err := ValidateOverlayCIDR(NetworkKindCustom, "10.66.66.0/24", nil); err == nil {
		t.Fatal("overlap infra")
	}
	if err := ValidateOverlayCIDR(NetworkKindCustom, "10.66.80.0/24", nil); err == nil {
		t.Fatal("overlap users")
	}
	if err := ValidateOverlayCIDR(NetworkKindCustom, "10.66.81.0/24", nil); err != nil {
		t.Fatal(err)
	}
	if err := ValidateOverlayCIDR(NetworkKindInfra, "10.66.66.0/24", nil); err != nil {
		t.Fatal(err)
	}
}

func TestClientAllowedIPs_MeshIsInfraOnly(t *testing.T) {
	db := overlayTestDB(t)
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatal(err)
	}
	infra, _ := NetworkByKind(db, NetworkKindInfra)
	d := Device{UserID: 1, Name: "mesh", PublicKey: "k", AllowedIP: "10.66.66.8/32", NetworkID: infra.ID}
	got, err := ClientAllowedIPs(db, d)
	want := InfraCIDR + ", " + XEC2PrivateSubnetCIDR
	if err != nil || got != want {
		t.Fatalf("got %q want %q %v", got, want, err)
	}
}

func TestClientAllowedIPs_UsersExitIsFullTunnel(t *testing.T) {
	db := overlayTestDB(t)
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatal(err)
	}
	users, _ := NetworkByKind(db, NetworkKindUsers)
	d := Device{UserID: 1, Name: "note", PublicKey: "k", AllowedIP: "10.66.80.2/32", NetworkID: users.ID}
	got, err := ClientAllowedIPs(db, d)
	if err != nil || got != "0.0.0.0/0, ::/0" {
		t.Fatalf("got %q %v", got, err)
	}
}

func TestClientAllowedIPs_RequiresNetwork(t *testing.T) {
	db := overlayTestDB(t)
	_, err := ClientAllowedIPs(db, Device{Name: "x", PublicKey: "k", AllowedIP: "10.66.66.2/32"})
	if err == nil {
		t.Fatal("sem NetworkID deveria falhar")
	}
}

func TestOverlayContainsIP(t *testing.T) {
	db := overlayTestDB(t)
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatal(err)
	}
	if !OverlayContainsIP(db, net.ParseIP("10.66.80.4")) {
		t.Fatal("users")
	}
	if !OverlayContainsIP(db, net.ParseIP("10.66.66.1")) {
		t.Fatal("infra")
	}
	if OverlayContainsIP(db, net.ParseIP("8.8.8.8")) {
		t.Fatal("público")
	}
}

func TestDeviceExtraTunnelIPs(t *testing.T) {
	if got := DeviceExtraTunnelIPs(Device{AllowedIP: "10.66.81.4/32"}); got != nil {
		t.Fatalf("sem previous: %v", got)
	}
	if got := DeviceExtraTunnelIPs(Device{AllowedIP: "10.66.81.4/32", PreviousAllowedIP: "10.66.81.4/32"}); got != nil {
		t.Fatalf("igual ao actual: %v", got)
	}
	got := DeviceExtraTunnelIPs(Device{AllowedIP: "10.66.81.4/32", PreviousAllowedIP: "10.66.80.2/32"})
	if len(got) != 1 || got[0] != "10.66.80.2/32" {
		t.Fatalf("got %v", got)
	}
}

func TestRehomeDevices_KeepsPreviousAllowedIP(t *testing.T) {
	db := overlayTestDB(t)
	if err := db.AutoMigrate(&User{}, &Client{}, &ClientMember{}, &Plan{}, &Subscription{}); err != nil {
		t.Fatal(err)
	}
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatal(err)
	}
	users, err := NetworkByKind(db, NetworkKindUsers)
	if err != nil {
		t.Fatal(err)
	}
	u := User{Username: "rehome-prev", PasswordHash: "x", Role: RoleMember}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	d := Device{UserID: u.ID, Name: "desk", PublicKey: "pk-rehome-prev", NetworkID: users.ID, AllowedIP: "10.66.80.2/32"}
	if err := db.Create(&d).Error; err != nil {
		t.Fatal(err)
	}
	c := Client{Slug: "acme-rehome", DisplayName: "Acme", Status: ClientStatusActive}
	if err := db.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	net, err := EnsureClientOverlayNetwork(db, &c)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ClientMember{ClientID: c.ID, UserID: u.ID, Role: ClientMemberMember}).Error; err != nil {
		t.Fatal(err)
	}
	if err := RehomeDevices(db); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&d, d.ID).Error; err != nil {
		t.Fatal(err)
	}
	if d.NetworkID != net.ID {
		t.Fatalf("network %d want %d", d.NetworkID, net.ID)
	}
	if d.AllowedIP == "10.66.80.2/32" {
		t.Fatal("deveria ter novo IP na /26 do cliente")
	}
	if d.PreviousAllowedIP != "10.66.80.2/32" {
		t.Fatalf("previous=%q", d.PreviousAllowedIP)
	}
	extra := DeviceExtraTunnelIPs(d)
	if len(extra) != 1 || extra[0] != "10.66.80.2/32" {
		t.Fatalf("extra %v", extra)
	}
}

func TestForwardAllowed_UserCannotReachMongo(t *testing.T) {
	db := overlayTestDB(t)
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatal(err)
	}
	users, _ := NetworkByKind(db, NetworkKindUsers)
	infra, _ := NetworkByKind(db, NetworkKindInfra)
	var rules []NetworkRule
	_ = db.Find(&rules).Error
	if !ForwardAllowed(rules, users.ID, infra.ID, "tcp", 443) {
		t.Fatal("443 corp")
	}
	if ForwardAllowed(rules, users.ID, infra.ID, "tcp", 27017) {
		t.Fatal("27017 não pode estar no seed")
	}
	if !ForwardAllowed(rules, infra.ID, infra.ID, "tcp", 27017) {
		t.Fatal("infra↔infra")
	}
}

func TestNextCustomCIDR(t *testing.T) {
	c, err := NextCustomCIDR([]OverlayNetwork{{CIDR: UsersCIDR}})
	if err != nil || c != "10.66.81.0/24" {
		t.Fatalf("got %s %v", c, err)
	}
}

func TestNextClientCIDR(t *testing.T) {
	c, err := NextClientCIDR([]OverlayNetwork{{CIDR: UsersCIDR}, {CIDR: InfraCIDR}})
	if err != nil || c != "10.66.81.0/26" {
		t.Fatalf("got %s %v", c, err)
	}
	existing := []OverlayNetwork{{CIDR: UsersCIDR}, {CIDR: InfraCIDR}}
	for i := 0; i < 60; i++ {
		next, err := NextClientCIDR(existing)
		if err != nil {
			t.Fatalf("slice %d: %v", i, err)
		}
		existing = append(existing, OverlayNetwork{CIDR: next, Slug: fmt.Sprintf("n%d", i)})
	}
	if _, err := NextClientCIDR(existing); err == nil {
		t.Fatal("pool /26 deveria esgotar")
	}
	c28, err := NextClientCIDRDense([]OverlayNetwork{{CIDR: UsersCIDR}, {CIDR: InfraCIDR}})
	if err != nil || c28 != "10.66.81.0/28" {
		t.Fatalf("dense /28: %s %v", c28, err)
	}
}

func TestEnsureClientOverlayNetwork_NoSamba445(t *testing.T) {
	db := overlayTestDB(t)
	if err := db.AutoMigrate(&User{}, &Client{}, &ClientMember{}, &Plan{}, &Subscription{}); err != nil {
		t.Fatal(err)
	}
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatal(err)
	}
	c1 := Client{Slug: "acme", DisplayName: "Acme", Status: ClientStatusActive}
	if err := db.Create(&c1).Error; err != nil {
		t.Fatal(err)
	}
	n1, err := EnsureClientOverlayNetwork(db, &c1)
	if err != nil || n1 == nil || !strings.HasSuffix(n1.CIDR, "/26") {
		t.Fatalf("net1=%v err=%v", n1, err)
	}
	c2 := Client{Slug: "globex", DisplayName: "Globex", Status: ClientStatusActive}
	if err := db.Create(&c2).Error; err != nil {
		t.Fatal(err)
	}
	n2, err := EnsureClientOverlayNetwork(db, &c2)
	if err != nil || n2.CIDR == n1.CIDR {
		t.Fatalf("net2=%v err=%v", n2, err)
	}
	var rules []NetworkRule
	_ = db.Where("src_network_id = ? OR dst_network_id = ?", n1.ID, n1.ID).Find(&rules).Error
	for _, r := range rules {
		if strings.Contains(r.Ports, "445") {
			t.Fatalf("cliente não pode ter regra 445: %+v", r)
		}
	}
	infra, _ := NetworkByKind(db, NetworkKindInfra)
	if !ForwardAllowed(rules, n1.ID, infra.ID, "tcp", 443) {
		t.Fatal("cliente→infra 443")
	}
	if !ForwardAllowed(rules, infra.ID, n1.ID, "tcp", 22) {
		t.Fatal("infra→cliente ops")
	}
	var allRules []NetworkRule
	_ = db.Find(&allRules).Error
	if ForwardAllowed(allRules, n1.ID, n2.ID, "tcp", 443) {
		t.Fatal("cross-cliente deve negar")
	}
	if _, err := EnsureClientOverlayNetwork(db, &c1); err != nil {
		t.Fatal("idempotente:", err)
	}
}

func TestClientRequiresDedicatedOverlayNetwork(t *testing.T) {
	db := overlayTestDB(t)
	if err := db.AutoMigrate(&User{}, &Client{}, &ClientMember{}, &Plan{}, &Subscription{}); err != nil {
		t.Fatal(err)
	}
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatal(err)
	}
	c := Client{Slug: "needs-net", DisplayName: "Needs", Status: ClientStatusActive}
	if err := db.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	if c.NetworkID != nil {
		t.Fatal("antes de Ensure não deve ter NetworkID")
	}
	n, err := EnsureClientOverlayNetwork(db, &c)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.First(&c, c.ID).Error; err != nil {
		t.Fatal(err)
	}
	if c.NetworkID == nil || *c.NetworkID != n.ID {
		t.Fatalf("NetworkID=%v want %d", c.NetworkID, n.ID)
	}
	if n.Kind != NetworkKindCustom {
		t.Fatalf("kind=%s", n.Kind)
	}
}
