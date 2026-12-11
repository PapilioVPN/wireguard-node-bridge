package grpcapi

import (
	"context"
	"errors"
	"math"
	"net/netip"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi/nodev1"
)

func (c *Client) ValidateConfig(ctx context.Context, req contract.StartRequest) (contract.Validation, error) {
	out, err := c.rpc.ValidateConfig(ctx, startRequest(req))
	if err != nil {
		return contract.Validation{}, wireError(err)
	}
	if out.GetListenPort() > math.MaxUint16 {
		return contract.Validation{}, errors.New("invalid WireGuard listen port")
	}
	return contract.Validation{InterfaceName: out.GetInterfaceName(), ListenPort: uint16(out.GetListenPort()),
		PublicKey: out.GetPublicKey(), EligiblePeers: int(out.GetEligiblePeers()), ExcludedPeers: out.GetExcludedPeers()}, nil
}

func (c *Client) InspectInterface(ctx context.Context, id string) (contract.InterfaceConfiguration, error) {
	out, err := c.rpc.InspectInterface(ctx, &nodev1.InspectRequest{ExecutionId: id})
	if err != nil {
		return contract.InterfaceConfiguration{}, wireError(err)
	}
	if out.GetListenPort() > math.MaxUint16 {
		return contract.InterfaceConfiguration{}, errors.New("invalid WireGuard listen port")
	}
	addresses, err := decodePrefixes(out.GetAddresses())
	if err != nil {
		return contract.InterfaceConfiguration{}, err
	}
	return contract.InterfaceConfiguration{PublicKey: out.GetPublicKey(), ListenPort: uint16(out.GetListenPort()), MTU: out.GetMtu(),
		FirewallMark: out.GetFirewallMark(), Addresses: addresses}, nil
}

func (c *Client) ListPeers(ctx context.Context, id string, req contract.PeerPageRequest) (contract.PeerPage, error) {
	out, err := c.rpc.ListPeers(ctx, &nodev1.PeerPageRequest{ExecutionId: id, After: req.After, Limit: req.Limit})
	if err != nil {
		return contract.PeerPage{}, wireError(err)
	}
	result := contract.PeerPage{Peers: make([]contract.PeerObservation, 0, len(out.GetPeers())),
		NextAfter: out.GetNextAfter(), ObservedUnixNano: out.GetObservedUnixNano()}
	for _, v := range out.GetPeers() {
		if v.GetEndpointPort() > math.MaxUint16 {
			return contract.PeerPage{}, errors.New("invalid WireGuard peer endpoint port")
		}
		prefixes, err := decodePrefixes(v.GetAllowedIps())
		if err != nil {
			return contract.PeerPage{}, err
		}
		traffic := v.GetNativeTraffic()
		result.Peers = append(result.Peers, contract.PeerObservation{
			PeerActivity: decodeActivity(v.GetActivity()), PublicKey: v.GetPublicKey(), AllowedIPs: prefixes,
			AllowedIPsTruncated: v.GetAllowedIpsTruncated(), EndpointPort: uint16(v.GetEndpointPort()),
			NativeTraffic: contract.Traffic{UplinkBytes: traffic.GetUplinkBytes(), DownlinkBytes: traffic.GetDownlinkBytes()},
		})
	}
	return result, nil
}

func decodePrefixes(values []string) ([]netip.Prefix, error) {
	out := make([]netip.Prefix, 0, len(values))
	for _, value := range values {
		p, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}
