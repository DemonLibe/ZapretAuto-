package vpn

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const limit = 512 << 10

var invalid = errors.New("нужен VLESS TCP, подписка HTTPS или конфиг WireGuard")
var uuid = regexp.MustCompile("(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$")

type object = map[string]any

// Never propagate URL parsing or HTTP errors: they can contain credentials.
func subscription(raw string, device func() string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "https://") {
		client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil || req.URL.User != nil {
			return nil, invalid
		}
		req.Header.Set("User-Agent", "ZapretAuto/3.0")
		if req.URL.Host == "connect.stealthsurf.net" && device != nil {
			if id := device(); id != "" {
				req.Header.Set("X-Hwid", id)
				req.Header.Set("X-Device-OS", "Windows")
				req.Header.Set("X-Device-Model", "PC")
			}
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, errors.New("не удалось загрузить подписку")
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, errors.New("сервер отклонил запрос подписки")
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
		if err != nil || len(data) > limit {
			return nil, invalid
		}
		raw = strings.TrimSpace(string(data))
	}
	if len(raw) > limit {
		return nil, invalid
	}
	if !strings.Contains(raw, "://") && !strings.Contains(strings.ToLower(raw), "[interface]") {
		for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
			if b, err := enc.DecodeString(strings.TrimRight(raw, "=")); err == nil {
				raw = string(b)
				break
			}
		}
	}
	if strings.Contains(strings.ToLower(raw), "[interface]") {
		return []string{raw}, nil
	}
	var profiles []string
	for _, s := range strings.Split(raw, "\n") {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "vless://") {
			profiles = append(profiles, s)
		}
	}
	if len(profiles) == 0 || len(profiles) > 64 {
		return nil, invalid
	}
	return profiles, nil
}

func vless(raw string) (object, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "vless" || u.Hostname() == "" || !uuid.MatchString(u.User.Username()) {
		return nil, invalid
	}
	if u.Hostname() == "0.0.0.0" || u.Hostname() == "::" || u.User.Username() == "00000000-0000-0000-0000-000000000000" {
		return nil, errors.New("провайдер вернул заглушку. Проверьте привязку устройства и подписку в личном кабинете")
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 {
		return nil, invalid
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, invalid
	}
	for k, values := range q {
		if len(values) != 1 {
			return nil, invalid
		}
		switch k {
		case "path", "host":
			if values[0] != "" {
				return nil, invalid
			}
		case "type":
			if values[0] != "tcp" && values[0] != "raw" {
				return nil, invalid
			}
		case "headerType", "encryption":
			if values[0] != "" && values[0] != "none" {
				return nil, invalid
			}
		case "flow":
			if values[0] != "" && values[0] != "xtls-rprx-vision" {
				return nil, invalid
			}
		case "security", "sni", "fp", "pbk", "sid", "spx", "remarks":
		default:
			return nil, invalid
		}
	}
	out := object{"type": "vless", "tag": "vpn", "uuid": u.User.Username(), "server": u.Hostname(), "server_port": port, "flow": q.Get("flow")}
	switch q.Get("security") {
	case "", "none":
		if q.Get("pbk")+q.Get("sni")+q.Get("flow") != "" {
			return nil, invalid
		}
	case "tls", "reality":
		tls := object{"enabled": true, "server_name": q.Get("sni")}
		if fp := q.Get("fp"); fp != "" {
			tls["utls"] = object{"enabled": true, "fingerprint": fp}
		}
		if q.Get("security") == "reality" {
			if q.Get("pbk") == "" || tls["utls"] == nil {
				return nil, invalid
			}
			tls["reality"] = object{"enabled": true, "public_key": q.Get("pbk"), "short_id": q.Get("sid")}
		}
		out["tls"] = tls
	default:
		return nil, invalid
	}
	return out, nil
}

// Only generate known sing-box fields. Never execute arbitrary subscription JSON.
func config(out object) ([]byte, error) {
	delete(out, "name")
	cfg := object{"log": object{"disabled": true},
		"inbounds": []object{{"type": "tun", "interface_name": "ZapretAutoVPN", "address": []string{"172.29.231.1/30", "fd17:2a::1/126"}, "auto_route": true, "strict_route": true}},
		"route":    object{"auto_detect_interface": true, "final": "vpn", "rules": []object{{"port": 53, "action": "hijack-dns"}}},
		"dns":      object{"servers": []object{{"type": "udp", "tag": "remote", "server": "1.1.1.1", "detour": "vpn"}, {"type": "local", "tag": "bootstrap"}}, "final": "remote"}}
	cfg["route"].(object)["default_domain_resolver"] = "bootstrap"
	if out["type"] == "wireguard" {
		cfg["endpoints"] = []object{out}
	} else {
		cfg["outbounds"] = []object{out}
	}
	return json.Marshal(cfg)
}
