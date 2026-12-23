package catalog

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// RiskLevel represents the approval security tier of an action.
type RiskLevel string

const (
	// RiskMedium requires biometric hardware signature.
	RiskMedium RiskLevel = "medium"
	// RiskHigh requires biometric hardware signature plus a TOTP code.
	RiskHigh RiskLevel = "high"
)

// ActionSpec describes a whitelisted remediation action template.
type ActionSpec struct {
	ID          string
	NodeTypes   []string
	Risk        RiskLevel
	Description string
}

// NodeAllowlist mirrors /etc/ozyshield/allowlist.yaml on a node.
type NodeAllowlist struct {
	Version                 int      `yaml:"version" json:"version"`
	Mode                    string   `yaml:"mode" json:"mode"`
	NodeID                  string   `yaml:"node_id" json:"node_id"`
	Containers              []string `yaml:"containers" json:"containers"`
	SystemdUnits            []string `yaml:"systemd_units" json:"systemd_units"`
	JournalVacuumSizes      []string `yaml:"journal_vacuum_sizes" json:"journal_vacuum_sizes"`
	SelfImpactingContainers []string `yaml:"self_impacting_containers" json:"self_impacting_containers"`
	AllowedVMIDs            []string `yaml:"allowed_vm_ids" json:"allowed_vm_ids"`
}

var (
	ErrUnknownAction    = errors.New("unknown action_id")
	ErrInvalidParam     = errors.New("invalid action parameter")
	ErrNotAllowedByNode = errors.New("parameter not permitted by node allowlist")
)

var safeIdentifierRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

var registry = map[string]ActionSpec{
	"docker.restart": {
		ID:          "docker.restart",
		NodeTypes:   []string{"docker"},
		Risk:        RiskMedium,
		Description: "Restart a whitelisted Docker container (30s grace timeout)",
	},
	"docker.start": {
		ID:          "docker.start",
		NodeTypes:   []string{"docker"},
		Risk:        RiskMedium,
		Description: "Start a stopped whitelisted Docker container",
	},
	"docker.stop": {
		ID:          "docker.stop",
		NodeTypes:   []string{"docker"},
		Risk:        RiskMedium,
		Description: "Stop a whitelisted Docker container gracefully (30s timeout)",
	},
	"docker.image_prune": {
		ID:          "docker.image_prune",
		NodeTypes:   []string{"docker"},
		Risk:        RiskMedium,
		Description: "Prune unused Docker images older than 168h and build cache (never volumes)",
	},
	"logs.journal_vacuum": {
		ID:          "logs.journal_vacuum",
		NodeTypes:   []string{"docker", "pve"},
		Risk:        RiskMedium,
		Description: "Vacuum systemd journal logs to a whitelisted target size",
	},
	"logs.docker_truncate": {
		ID:          "logs.docker_truncate",
		NodeTypes:   []string{"docker"},
		Risk:        RiskMedium,
		Description: "Truncate json-file log of a whitelisted Docker container",
	},
	"systemd.restart": {
		ID:          "systemd.restart",
		NodeTypes:   []string{"docker", "pve"},
		Risk:        RiskHigh,
		Description: "Restart a whitelisted systemd unit",
	},
	"vm.start": {
		ID:          "vm.start",
		NodeTypes:   []string{"pve"},
		Risk:        RiskHigh,
		Description: "Start a whitelisted Proxmox VM via qm start",
	},
	"vm.reboot": {
		ID:          "vm.reboot",
		NodeTypes:   []string{"pve"},
		Risk:        RiskHigh,
		Description: "Reboot a whitelisted Proxmox VM via qm reboot",
	},
}

// GetSpec returns the catalog specification for actionID if it exists.
func GetSpec(actionID string) (ActionSpec, bool) {
	spec, ok := registry[actionID]
	return spec, ok
}

// AllSpecs returns a copy of all registered action specifications.
func AllSpecs() []ActionSpec {
	out := make([]ActionSpec, 0, len(registry))
	for _, s := range registry {
		out = append(out, s)
	}
	return out
}

// VerificationFor returns the deterministic post-action success check shown in approvals and plans.
func VerificationFor(actionID string, params map[string]string) string {
	container := strings.TrimSpace(params["container"])
	unit := strings.TrimSpace(params["unit"])
	vmid := strings.TrimSpace(params["vmid"])
	switch actionID {
	case "docker.restart", "docker.start":
		return fmt.Sprintf("El contenedor %s debe quedar Running y healthy (si tiene healthcheck) dentro de 60s.", container)
	case "docker.stop":
		return fmt.Sprintf("El contenedor %s debe quedar detenido sin reinicios inesperados.", container)
	case "docker.image_prune", "logs.docker_truncate":
		return "El uso del disco objetivo debe disminuir o quedar por debajo del umbral crítico dentro de 60s, sin afectar contenedores."
	case "logs.journal_vacuum":
		return "El uso del disco debe disminuir o quedar por debajo del umbral crítico dentro de 60s y el journal debe seguir operativo."
	case "systemd.restart":
		return fmt.Sprintf("La unidad systemd %s debe quedar active dentro de 60s.", unit)
	case "vm.start", "vm.reboot":
		return fmt.Sprintf("La VM %s debe reportar estado running en Proxmox dentro de 60s.", vmid)
	default:
		return "Verificación manual: confirmar que el servicio o recurso afectado responde correctamente después de la corrección."
	}
}

// RequiresTOTP reports whether an action requires TOTP verification in addition to biometric signature.
func RequiresTOTP(actionID string) bool {
	spec, ok := registry[actionID]
	if !ok {
		return true
	}
	return spec.Risk == RiskHigh
}

// IsSelfImpacting reports whether executing the action may temporarily interrupt OzyShield or Tailscale.
func IsSelfImpacting(actionID string, params map[string]string, allowlist NodeAllowlist) bool {
	switch actionID {
	case "vm.reboot":
		return true
	case "systemd.restart":
		unit := params["unit"]
		return unit == "docker" || unit == "tailscaled"
	case "docker.restart", "docker.stop":
		container := params["container"]
		return matchesAnyPattern(container, allowlist.SelfImpactingContainers)
	default:
		return false
	}
}

// Validate checks that actionID is in the catalog and all parameters satisfy strict format and allowlist rules.
func Validate(actionID string, params map[string]string, allowlist NodeAllowlist) error {
	if _, ok := registry[actionID]; !ok {
		return fmt.Errorf("%w: %s", ErrUnknownAction, actionID)
	}

	switch actionID {
	case "docker.restart", "docker.start", "docker.stop", "logs.docker_truncate":
		container := strings.TrimSpace(params["container"])
		if !safeIdentifierRe.MatchString(container) || len(params) != 1 {
			return fmt.Errorf("%w: container", ErrInvalidParam)
		}
		if !matchesAnyPattern(container, allowlist.Containers) {
			return fmt.Errorf("%w: container %q", ErrNotAllowedByNode, container)
		}
		return nil

	case "docker.image_prune":
		if len(params) != 0 {
			return fmt.Errorf("%w: docker.image_prune takes no parameters", ErrInvalidParam)
		}
		return nil

	case "logs.journal_vacuum":
		size := strings.TrimSpace(params["size"])
		if len(params) != 1 || !inSet(size, allowlist.JournalVacuumSizes) {
			if !inSlice(size, []string{"200M", "500M", "1G"}) {
				return fmt.Errorf("%w: size", ErrInvalidParam)
			}
			return fmt.Errorf("%w: size %q", ErrNotAllowedByNode, size)
		}
		if !inSlice(size, []string{"200M", "500M", "1G"}) {
			return fmt.Errorf("%w: size %q", ErrInvalidParam, size)
		}
		return nil

	case "systemd.restart":
		unit := strings.TrimSpace(params["unit"])
		if !safeIdentifierRe.MatchString(unit) || len(params) != 1 {
			return fmt.Errorf("%w: unit", ErrInvalidParam)
		}
		if !inSet(unit, allowlist.SystemdUnits) {
			return fmt.Errorf("%w: unit %q", ErrNotAllowedByNode, unit)
		}
		return nil

	case "vm.start", "vm.reboot":
		vmid := strings.TrimSpace(params["vmid"])
		if len(params) != 1 || !isDigitsOnly(vmid) {
			return fmt.Errorf("%w: vmid", ErrInvalidParam)
		}
		allowed := allowlist.AllowedVMIDs
		if len(allowed) == 0 {
			allowed = []string{"100"}
		}
		if !inSet(vmid, allowed) {
			return fmt.Errorf("%w: vmid %q", ErrNotAllowedByNode, vmid)
		}
		return nil
	}

	return ErrUnknownAction
}

func matchesAnyPattern(value string, patterns []string) bool {
	for _, p := range patterns {
		if p == "" {
			continue
		}
		// Anchor pattern if caller forgot ^/$
		anchored := p
		if !strings.HasPrefix(anchored, "^") {
			anchored = "^" + anchored
		}
		if !strings.HasSuffix(anchored, "$") {
			anchored += "$"
		}
		re, err := regexp.Compile(anchored)
		if err != nil {
			continue
		}
		if re.MatchString(value) {
			return true
		}
	}
	return false
}

func inSet(value string, allowed []string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}

func inSlice(value string, allowed []string) bool {
	return inSet(value, allowed)
}

func isDigitsOnly(s string) bool {
	if s == "" || len(s) > 6 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
