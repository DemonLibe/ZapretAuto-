package vpn

import (
	"bytes"
	"encoding/base64"
	"os/exec"
	"testing"
)

func TestVLESS(t *testing.T) {
	raw := "vless://11111111-2222-3333-4444-555555555555@example.org:443?type=tcp"
	lines, err := subscription(base64.StdEncoding.EncodeToString([]byte(raw)), nil)
	if err != nil || len(lines) != 1 {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "&security=tls&sni=example.org"} {
		out, err := vless(lines[0] + suffix)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := config(out)
		if err != nil {
			t.Fatal(err)
		}
		if path, err := exec.LookPath("sing-box"); err == nil {
			cmd := exec.Command(path, "check", "-c", "stdin")
			cmd.Stdin = bytes.NewReader(cfg)
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(string(b))
			}
		}
	}
	for _, bad := range []string{raw + "&security=bad", raw + "&type=ws", raw + "&security=reality", raw + "&pbk=x", "vless://invalid"} {
		if _, err := vless(bad); err == nil {
			t.Error("accepted invalid profile")
		}
	}
}

func TestProviderPlaceholder(t *testing.T) {
	raw := "vless://00000000-0000-0000-0000-000000000000@0.0.0.0:443?security=&type=tcp&headerType=&path=&host=#Device required"
	lines, err := subscription(raw, nil)
	if err != nil || len(lines) != 1 {
		t.Fatal("expected one record")
	}
	if _, err = vless(lines[0]); err == nil || err == invalid {
		t.Fatal("missing provider-specific warning")
	}
}
func TestWireGuardConfig(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))
	out := object{"type": "wireguard", "tag": "vpn", "private_key": key, "address": []string{"10.17.0.2/32"}, "peers": []object{{"address": "192.0.2.1", "port": 51820, "public_key": key, "allowed_ips": []string{"0.0.0.0/0"}}}}
	cfg, err := config(out)
	if err != nil {
		t.Fatal(err)
	}
	if path, err := exec.LookPath("sing-box"); err == nil {
		cmd := exec.Command(path, "check", "-c", "stdin")
		cmd.Stdin = bytes.NewReader(cfg)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(b))
		}
	}
}
