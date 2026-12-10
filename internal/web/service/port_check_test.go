package service

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestListeningPortsFromProcNet(t *testing.T) {
	tcp := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:9C41 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1 1 0 100 0 0 10 0
   1: 0100007F:2378 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 2 1 0 100 0 0 10 0
   2: 0F02000A:9C41 0F02000B:D431 01 00000000:00000000 00:00000000 00000000     0        0 3 1 0 100 0 0 10 0
   3: 0F02000A:01BB 0F02000B:D432 01 00000000:00000000 00:00000000 00000000     0        0 4 1 0 100 0 0 10 0`
	udp := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode ref pointer drops
 100: 00000000:C351 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 5 2 0 0`

	if got, want := listeningPorts(tcp, true), map[int]bool{40001: true, 9080: true}; !reflect.DeepEqual(got, want) {
		t.Fatalf("tcp listeners = %v, want %v (an established 443 is not a listener)", got, want)
	}
	if got, want := listeningPorts(udp, false), map[int]bool{50001: true}; !reflect.DeepEqual(got, want) {
		t.Fatalf("udp sockets = %v, want %v", got, want)
	}
}

func TestUfwAllows(t *testing.T) {
	status := `Status: active

To                         Action      From
--                         ------      ----
20022/tcp                  ALLOW       Anywhere
443                        ALLOW       Anywhere
40001:40005/tcp            ALLOW       Anywhere
80,8080/tcp                ALLOW IN    Anywhere
2222/tcp                   DENY        Anywhere
OpenSSH                    ALLOW       Anywhere
50001:50005/udp (v6)       ALLOW       Anywhere (v6)`
	rules := parseUfwRules(status)
	for _, tt := range []struct {
		port  int
		proto string
		want  bool
	}{
		{20022, "tcp", true},
		{20022, "udp", false},
		{443, "udp", true},
		{40003, "tcp", true},
		{40006, "tcp", false},
		{8080, "tcp", true},
		{2222, "tcp", false},
		{50002, "udp", true},
	} {
		if got := rulesAllow(rules, tt.port, tt.proto); got != tt.want {
			t.Errorf("ufw allows %d/%s = %v, want %v", tt.port, tt.proto, got, tt.want)
		}
	}
}

func TestFirewalldAllows(t *testing.T) {
	rules := parseFirewalldPorts("80/tcp 40001-40005/tcp 443/udp")
	if !rulesAllow(rules, 40005, "tcp") || rulesAllow(rules, 443, "tcp") || !rulesAllow(rules, 443, "udp") {
		t.Fatalf("firewalld rules parsed wrong: %+v", rules)
	}
}

func TestPortCheckTargetsListLocalInboundsAndPanel(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
	node := 7
	for _, ib := range []*model.Inbound{
		{Remark: "reality", Port: 443, Protocol: model.VLESS, Tag: "a", Enable: true, StreamSettings: `{"network":"tcp"}`},
		{Remark: "hy2", Port: 8443, Protocol: model.Hysteria, Tag: "b", Enable: true},
		{Remark: "remote", Port: 9443, Protocol: model.VLESS, Tag: "c", Enable: true, NodeID: &node},
	} {
		if err := database.GetDB().Create(ib).Error; err != nil {
			t.Fatal(err)
		}
	}
	targets, err := portCheckTargets(40001, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []PortCheckItem{
		{Port: 40001, Protocols: []string{"tcp"}, Kind: "panel", Name: "panel"},
		{Port: 443, Protocols: []string{"tcp"}, Kind: "inbound", Name: "reality"},
		{Port: 8443, Protocols: []string{"udp"}, Kind: "inbound", Name: "hy2"},
	}
	if !reflect.DeepEqual(targets, want) {
		t.Fatalf("targets = %+v, want %+v (node inbounds live on another host)", targets, want)
	}
}

func TestInboundFirewallProtos(t *testing.T) {
	node := 3
	cases := []struct {
		name string
		ib   model.Inbound
		want string
	}{
		{"relay tunnel tcp+udp", model.Inbound{Protocol: model.Tunnel, Port: 50002, Settings: `{"address":"1.2.3.4","port":443,"allowedNetwork":"tcp,udp"}`}, "tcp,udp"},
		{"vless over raw", model.Inbound{Protocol: model.VLESS, Port: 50001, StreamSettings: `{"network":"tcp"}`}, "tcp"},
		{"hysteria is udp", model.Inbound{Protocol: model.Hysteria, Port: 443}, "udp"},
		{"node inbound lives on another host", model.Inbound{Protocol: model.VLESS, Port: 50001, NodeID: &node}, ""},
		{"loopback listen", model.Inbound{Protocol: model.Tunnel, Port: 10085, Listen: "127.0.0.1"}, ""},
		{"unix socket listen", model.Inbound{Protocol: model.VLESS, Port: 0, Listen: "/run/xray.sock"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(inboundFirewallProtos(&tc.ib), ",")
			if got != tc.want {
				t.Fatalf("inboundFirewallProtos = %q, want %q", got, tc.want)
			}
		})
	}
}
