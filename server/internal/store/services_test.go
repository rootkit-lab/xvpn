package store

import "testing"

func TestServiceKindPostgresValidAndPort(t *testing.T) {
	if !ServiceKindPostgres.Valid() {
		t.Fatal("ServiceKindPostgres should be valid")
	}
	if got := ServiceKindPostgres.DefaultPort(); got != 5432 {
		t.Fatalf("DefaultPort=%d want 5432", got)
	}
	if ServiceKind("postgres").Valid() != true {
		t.Fatal("string postgres should Valid()")
	}
}

func TestServiceEntitlementForPostgres(t *testing.T) {
	p, ok := EntitlementForServiceKind(ServiceKindPostgres)
	if !ok {
		t.Fatal("expected entitlement mapping")
	}
	if p != EntitlementXPostgres {
		t.Fatalf("got %q want %q", p, EntitlementXPostgres)
	}
	if p != "xpostgres" {
		t.Fatalf("commercial id=%q", p)
	}
	if !EntitlementXPostgres.Valid() {
		t.Fatal("EntitlementXPostgres must be in catalog")
	}
}

func TestServiceKindCatalogIncludesPostgres(t *testing.T) {
	kinds := []ServiceKind{
		ServiceKindMongo, ServiceKindRedis, ServiceKindPostgres,
		ServiceKindRabbit, ServiceKindLB,
	}
	for _, k := range kinds {
		if !k.Valid() {
			t.Fatalf("%s should be valid", k)
		}
		if k.DefaultPort() == 0 {
			t.Fatalf("%s DefaultPort must be non-zero", k)
		}
	}
}
