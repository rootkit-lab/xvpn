package store

import (
	"errors"

	"gorm.io/gorm"
)

// Product é um produto da plataforma ao qual um admin pode ser limitado
// (Fases 33–35 — PLAN.md §6.13–§6.14). super_admin ignora a lista. Admin com lista
// vazia permanece irrestrito (mesma superfície da Fase 10) para não
// quebrar a matriz RBAC existente.
type Product string

const (
	ProductCore        Product = "core"
	ProductHub         Product = "hub" // XHUB — overlay networks (Fase 76.1)
	ProductMarketplace Product = "marketplace"
	ProductXGroup      Product = "xgroup"
	ProductXDriver     Product = "xdriver"
	ProductForge       Product = "forge"
	ProductCompute     Product = "compute"
	ProductDNS         Product = "dns"
	ProductManaged     Product = "managed"
	ProductContainers  Product = "containers"
	// ProductBusiness is the commercial back office (CLIENTES / PLANOS / BILLING / waitlist).
	ProductBusiness Product = "business"
)

// AllProducts é o conjunto canónico de escopos. IAM (users/roles/audit)
// não é produto — viewer+ continua vendo essa seção.
var AllProducts = []Product{
	ProductCore, ProductHub, ProductMarketplace, ProductXGroup, ProductXDriver,
	ProductForge, ProductCompute, ProductDNS, ProductManaged, ProductContainers,
	ProductBusiness,
}

// Valid reporta se p é um escopo de produto conhecido.
func (p Product) Valid() bool {
	switch p {
	case ProductCore, ProductHub, ProductMarketplace, ProductXGroup, ProductXDriver,
		ProductForge, ProductCompute, ProductDNS, ProductManaged, ProductContainers,
		ProductBusiness:
		return true
	default:
		return false
	}
}

// NormalizeProducts deduplica e rejeita ids desconhecidos. Entrada
// vazia/nil permanece vazia (admin irrestrito).
func NormalizeProducts(in []Product) ([]Product, error) {
	if len(in) == 0 {
		return nil, nil
	}
	seen := make(map[Product]struct{}, len(in))
	out := make([]Product, 0, len(in))
	for _, p := range in {
		if !p.Valid() {
			return nil, ErrInvalidProduct
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out, nil
}

// ErrInvalidProduct é devolvido quando a lista contém um id desconhecido.
var ErrInvalidProduct = errors.New("produto inválido")

// ErrProductEscalation é devolvido quando um admin restrito tenta
// conceder um produto que ele mesmo não tem.
var ErrProductEscalation = errors.New("seu escopo não pode conceder esses produtos")

// HasProduct reporta se role+stored autoriza escrita em want.
// super_admin sempre passa. admin com lista vazia passa em todos.
// viewer/member nunca passam (não escrevem seções de admin).
func HasProduct(role Role, stored []Product, want Product) bool {
	if role == RoleSuperAdmin {
		return true
	}
	if role != RoleAdmin {
		return false
	}
	if len(stored) == 0 {
		return true
	}
	for _, p := range stored {
		if p == want {
			return true
		}
	}
	return false
}

// ProductScoped reporta se o admin tem lista explícita (restrita).
func ProductScoped(role Role, stored []Product) bool {
	return role == RoleAdmin && len(stored) > 0
}

// CoversAccount reporta se o ator pode operar a conta do alvo além do
// rank (CanManage). super_admin e admin irrestrito cobrem todos os
// escopos. Admin com products explícitos não cobre admin irrestrito
// (lista vazia) nem alvo com produto fora da própria lista — senão
// reset-password vira escalação para HasProduct nas rotas core.
func CoversAccount(actorRole Role, actorStored []Product, targetRole Role, targetStored []Product) bool {
	if actorRole == RoleSuperAdmin {
		return true
	}
	if actorRole != RoleAdmin {
		return false
	}
	if !ProductScoped(actorRole, actorStored) {
		return true
	}
	if targetRole == RoleSuperAdmin {
		return false
	}
	if targetRole != RoleAdmin {
		return true
	}
	if len(targetStored) == 0 {
		return false
	}
	return IsSubset(targetStored, actorStored)
}

// IsSubset reporta se todo item de need está em have.
func IsSubset(need, have []Product) bool {
	if len(need) == 0 {
		return true
	}
	set := make(map[Product]struct{}, len(have))
	for _, p := range have {
		set[p] = struct{}{}
	}
	for _, p := range need {
		if _, ok := set[p]; !ok {
			return false
		}
	}
	return true
}

// ResolveAssignedProducts decide quais produtos persistir no alvo.
// Member/viewer ignoram o campo. Admin restrito sem pedido herda a
// própria lista — não cria admin irrestrito por omissão.
func ResolveAssignedProducts(actorRole Role, actorStored, requested []Product, targetRole Role) ([]Product, error) {
	if targetRole != RoleAdmin {
		return nil, nil
	}
	normalized, err := NormalizeProducts(requested)
	if err != nil {
		return nil, err
	}
	if ProductScoped(actorRole, actorStored) {
		if len(normalized) == 0 {
			return append([]Product(nil), actorStored...), nil
		}
		if !IsSubset(normalized, actorStored) {
			return nil, ErrProductEscalation
		}
		return normalized, nil
	}
	return normalized, nil
}

// EnsureHubProductForCoreAdmins appends ProductHub to scoped admins that
// already have ProductCore. Redes moved from core → hub (Fase 76.1); without
// this, operators who only had core would lose network write access.
// Unrestricted admins (empty products) are unchanged. Idempotent.
func EnsureHubProductForCoreAdmins(db *gorm.DB) error {
	var users []User
	if err := db.Where("role = ?", RoleAdmin).Find(&users).Error; err != nil {
		return err
	}
	for i := range users {
		u := &users[i]
		if len(u.Products) == 0 {
			continue
		}
		hasCore, hasHub := false, false
		for _, p := range u.Products {
			switch p {
			case ProductCore:
				hasCore = true
			case ProductHub:
				hasHub = true
			}
		}
		if !hasCore || hasHub {
			continue
		}
		next := append(append([]Product(nil), u.Products...), ProductHub)
		if err := db.Model(u).Select("Products").Updates(User{Products: next}).Error; err != nil {
			return err
		}
	}
	return nil
}
