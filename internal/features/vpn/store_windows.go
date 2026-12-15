package vpn

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.zx2c4.com/wireguard/windows/conf"
	"golang.zx2c4.com/wireguard/windows/conf/dpapi"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"zapretauto/internal/shared/windowsui"
)

type Profile struct {
	ID, Kind, Name string
	Plain          bool
}

var validID = regexp.MustCompile("^[a-f0-9]{16}$")

func parse(raw string) (object, error) {
	if strings.HasPrefix(raw, "vless://") {
		out, err := vless(raw)
		if err == nil {
			u, _ := url.Parse(raw)
			out["name"] = string([]rune(u.Fragment)[:min(48, len([]rune(u.Fragment)))])
		}
		return out, err
	}
	c, err := conf.FromWgQuick(raw, "ZapretAuto")
	if err != nil || len(c.Peers) != 1 {
		return nil, invalid
	}
	i, p := c.Interface, c.Peers[0]
	if i.PreUp+i.PostUp+i.PreDown+i.PostDown != "" || len(i.Addresses) == 0 || p.Endpoint.IsEmpty() || i.TableOff {
		return nil, invalid
	}
	full := false
	for _, a := range p.AllowedIPs {
		if a.Bits() == 0 && a.Addr().Is4() {
			full = true
		}
	}
	if !full {
		return nil, errors.New("нужен WireGuard с AllowedIPs 0.0.0.0/0")
	}
	peer := object{"address": p.Endpoint.Host, "port": p.Endpoint.Port, "public_key": p.PublicKey.String(), "allowed_ips": p.AllowedIPs, "persistent_keepalive_interval": p.PersistentKeepalive}
	if p.PresharedKey != (conf.Key{}) {
		peer["pre_shared_key"] = p.PresharedKey.String()
	}
	return object{"type": "wireguard", "tag": "vpn", "address": i.Addresses, "private_key": i.PrivateKey.String(), "peers": []object{peer}}, nil
}

func directory() (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "ZapretAuto", "Profiles")
	return dir, os.MkdirAll(dir, 0700)
}
func load(id string) (object, error) {
	if !validID.MatchString(id) {
		return nil, invalid
	}
	dir, err := directory()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, id+".dat"))
	if err != nil {
		return nil, err
	}
	raw, err := dpapi.Decrypt(data, id)
	if err != nil {
		return nil, err
	}
	return parse(string(raw))
}
func Import(text string) (string, error) {
	lines, err := subscription(text, deviceID)
	if err != nil {
		return "", err
	}
	dir, err := directory()
	if err != nil {
		return "", err
	}
	var first string
	var last error
	for _, raw := range lines {
		if _, err := parse(raw); err != nil {
			last = err
			continue
		}
		var buf [8]byte
		rand.Read(buf[:])
		id := hex.EncodeToString(buf[:])
		data, err := dpapi.Encrypt([]byte(raw), id)
		if err != nil {
			return "", err
		}
		if err = os.WriteFile(filepath.Join(dir, id+".dat"), data, 0600); err != nil {
			return "", err
		}
		if first == "" {
			first = id
		}
	}
	if first == "" {
		return "", last
	}
	return first, nil
}
func List() []Profile {
	var list = []Profile{}
	dir, err := directory()
	if err != nil {
		return list
	}
	files, _ := os.ReadDir(dir)
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".dat")
		if !ok {
			continue
		}
		out, err := load(id)
		if err != nil {
			continue
		}
		name, _ := out["name"].(string)
		list = append(list, Profile{id, out["type"].(string), name, out["type"] == "vless" && out["tls"] == nil})
	}
	return list
}
func Delete(id string) error {
	if !validID.MatchString(id) {
		return invalid
	}
	dir, err := directory()
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(dir, id+".dat"))
}

// Scope the device identifier to the subscription provider. Never send MachineGuid.
func deviceID() string {
	if !windowsui.AskYesNo("StealthSurf", "Разрешить привязку этого ПК к подписке? StealthSurf получит постоянный хеш идентификатора Windows и тип ОС. Это может занять место в списке устройств. При отказе запрос уйдёт без идентификатора.") {
		return ""
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer k.Close()
	id, _, err := k.GetStringValue("MachineGuid")
	if err != nil || id == "" {
		return ""
	}
	hash := sha256.Sum256([]byte("ZapretAuto/connect.stealthsurf.net/" + id))
	return hex.EncodeToString(hash[:])
}
