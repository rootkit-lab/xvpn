// Package xhub is the topology domain for overlay networks (Fase 76 / PLAN §6.21).
//
// Ownership:
//
//   - XHUB (this domain) — OverlayNetwork CIDRs, membership, NetworkRule, overlay-apply.
//     Implementation today: store/overlay.go + api networks handlers (same xvpn-server binary).
//     IAM product slug: "hub" (xadmin → XHUB → Redes).
//
//   - XVPN (transport) — WireGuard peers, enroll, exit. Consumes HomeNetworkForUser and
//     ClientAllowedIPs; never invents tenant CIDRs or system pool slices.
//
//   - IAM — User.Products / roles authorize who may mutate networks.
//
// Call graph (enroll):
//
//	device enroll → store.HomeNetworkForUser → OverlayNetwork.CIDR
//	             → allocateInNetwork(net) → wireguard.AllocateIP(net.CIDR, …)
//	             → store.ClientAllowedIPs → peer AllowedIPs
//	             → wgctrl AddPeer
//
// Commercial create Client → store.EnsureClientOverlayNetwork (+ overlay-apply).
// Orchestration may live in api/clients; ownership of the network row remains XHUB.
//
// Docs: docs/areas/networks.md
package xhub
