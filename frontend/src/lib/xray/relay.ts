import { Protocols } from '@/schemas/primitives';

// Mirrors portForwardableProtocol in internal/web/service/relay.go: protocols whose
// clients authenticate end to end, so a plain TCP/UDP forwarder can carry them.
export const PORT_FORWARD_RELAY_PROTOCOLS: Readonly<Record<string, true>> = {
  [Protocols.VLESS]: true,
  [Protocols.VMESS]: true,
  [Protocols.TROJAN]: true,
  [Protocols.SHADOWSOCKS]: true,
  [Protocols.HYSTERIA]: true,
  [Protocols.TUIC]: true,
};
