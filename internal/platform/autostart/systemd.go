package autostart

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
)

func makeSystemdUnit(executable string) []byte {
	executable = strings.ReplaceAll(executable, "%", "%%")
	return []byte(fmt.Sprintf(`[Unit]
Description=%s
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
ExecStart=%s --background
Restart=on-failure
RestartSec=60s

[Install]
WantedBy=default.target
`, i18n.Text("en", "platform.metadataSystemdDescription"), strconv.Quote(executable)))
}
