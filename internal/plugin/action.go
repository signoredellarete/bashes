package plugin

import "errors"

// Only the host chooses which services are exposed. A toolbar action is
// presentation metadata, not permission to execute commands or receive keys.
type Action struct {
	Placement    string `json:"placement"`
	Context      string `json:"context"`
	Icon         string `json:"icon"`
	Connection   string `json:"connection"`
	RequiresHint string `json:"requiresHint,omitempty"`
	Instance     string `json:"instance"`
	Badge        bool   `json:"badge"`
}

func (m Manifest) ToolbarAction() *Action {
	if m.Action != nil {
		return m.Action
	}
	// Compatibility with installed API 1 editors without toolbar metadata.
	if m.Supports("remote-editor") {
		return &Action{Placement: "session-toolbar", Context: "ssh", Icon: "file-code", Connection: "on-demand", Instance: "tab", Badge: true}
	}
	return nil
}

func (a Action) validate(m Manifest) error {
	if a.Placement != "session-toolbar" || a.Instance != "tab" ||
		(a.Context != "ssh" && a.Context != "local") ||
		!pluginIDPattern.MatchString(a.Icon) || len(a.Icon) > 64 || hasControl(a.RequiresHint) || len(a.RequiresHint) > 256 {
		return errors.New("invalid plugin toolbar action")
	}
	switch a.Connection {
	case "none":
		return nil
	case "existing", "on-demand":
		if a.Context == "ssh" && (m.Supports("sftp") || m.Supports("remote-editor")) {
			for _, p := range m.Permissions {
				if p == PermissionNetworkConnect {
					return nil
				}
			}
		}
	}
	return errors.New("invalid plugin connection or missing SFTP capability/network permission")
}
