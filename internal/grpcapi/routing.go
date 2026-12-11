package grpcapi

import (
	"net/netip"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi/nodev1"
)

func encodeRouting(in *contract.Routing) *nodev1.Routing {
	if in == nil {
		return nil
	}
	out := &nodev1.Routing{EgressInterface: in.EgressInterface, Masquerade: in.Masquerade}
	if p := in.Policy; p != nil {
		out.Policy = &nodev1.PolicyRoute{Table: p.Table, Priority: p.Priority}
		if p.Gateway.IsValid() {
			out.Policy.Gateway = p.Gateway.String()
		}
	}
	return out
}

func decodeRouting(w *nodev1.Routing) (*contract.Routing, error) {
	if w == nil {
		return nil, nil
	}
	out := &contract.Routing{EgressInterface: w.GetEgressInterface(), Masquerade: w.GetMasquerade()}
	if p := w.GetPolicy(); p != nil {
		out.Policy = &contract.PolicyRoute{Table: p.GetTable(), Priority: p.GetPriority()}
		if p.GetGateway() != "" {
			addr, err := netip.ParseAddr(p.GetGateway())
			if err != nil {
				return nil, err
			}
			out.Policy.Gateway = addr
		}
	}
	return out, nil
}
