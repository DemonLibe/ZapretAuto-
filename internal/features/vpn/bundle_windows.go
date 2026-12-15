//go:build bundled

package vpn

import _ "embed"

//go:embed sing-box.exe
var binary []byte
