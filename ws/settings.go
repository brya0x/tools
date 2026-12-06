package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// writeSettings escribe el bloqueo de secrets: deny para las herramientas y sandbox para lo que se
// ejecute. allowWrite son las rutas con escritura extra (los .git de los repos de una rama, para
// poder hacer commit desde la carpeta de la rama).
func writeSettings(path, root string, allowWrite []string) error {
	secrets := filepath.Join(root, ".secrets")
	if allowWrite == nil {
		allowWrite = []string{}
	}
	s := map[string]any{
		"permissions": map[string]any{"deny": []string{
			"Read(**/.env*)", "Edit(**/.env*)",
			"Read(/" + secrets + "/**)", "Edit(/" + secrets + "/**)", // "//ruta" absoluta, como en ws.sh
		}},
		"sandbox": map[string]any{
			"enabled":                  true,
			"allowUnsandboxedCommands": false,
			"failIfUnavailable":        true,
			"filesystem": map[string]any{
				"denyRead":   []string{secrets},
				"allowWrite": allowWrite,
			},
		},
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
