package engine

import (
	"context"
	"fmt"
	"strings"
)

// HeuristicDiagnoser provides deterministic local diagnostics and catalog proposals as fallback.
type HeuristicDiagnoser struct{}

// Diagnose maps known anomaly kinds and log signatures to structured diagnoses.
func (HeuristicDiagnoser) Diagnose(_ context.Context, in IncidentContext) (Diagnosis, error) {
	var diag Diagnosis
	evidence := []string{in.LogLine}
	if strings.TrimSpace(in.LogLine) == "" {
		evidence = []string{"Evento detectado en el nodo " + in.NodeID}
	}

	switch in.Kind {
	case "node_offline":
		diag = Diagnosis{
			Cause:      "El nodo dejó de enviar heartbeat al servidor central.",
			Evidence:   evidence,
			Plan:       nodeOfflinePlan(in),
			Confidence: 0.85,
			ManualOnly: true,
		}
	case "docker_down", "container_down":
		act := "docker.start"
		diag = Diagnosis{
			Cause:      "El contenedor Docker se detuvo inesperadamente.",
			Evidence:   evidence,
			Plan:       dockerPlan("Iniciar el contenedor Docker detenido", in.Resource, "docker.start"),
			Confidence: 0.85,
			ActionID:   &act,
			Params:     map[string]string{"container": in.Resource},
		}
	case "docker_unhealthy", "docker_restart_loop":
		act := "docker.restart"
		diag = Diagnosis{
			Cause:      "El contenedor Docker presenta fallos de salud o reinicios repetidos.",
			Evidence:   evidence,
			Plan:       dockerPlan("Reiniciar el contenedor Docker con fallos", in.Resource, "docker.restart"),
			Confidence: 0.78,
			ActionID:   &act,
			Params:     map[string]string{"container": in.Resource},
		}
	case "disk_critical", "disk_warning":
		act := "docker.image_prune"
		diag = Diagnosis{
			Cause:    "Uso elevado de espacio en disco en el punto de montaje reportado.",
			Evidence: evidence,
			Plan: []string{
				"Revisar el uso de disco por punto de montaje y confirmar que el volumen afectado es el reportado.",
				"Depurar imágenes Docker antiguas y caché de build mediante la acción aprobada docker.image_prune.",
				"Verificar que el espacio libre se recuperó y que los servicios siguen saludables.",
			},
			Confidence: 0.70,
			ActionID:   &act,
			Params:     map[string]string{},
		}
	case "pve_probe_failed":
		diag = Diagnosis{
			Cause:    fmt.Sprintf("No se pudo consultar el estado de la VM %s en Proxmox tras varios intentos; el estado real es desconocido y no hay evidencia de que esté detenida.", in.Resource),
			Evidence: evidence,
			Plan: []string{
				fmt.Sprintf("Verificar en el nodo pve que 'qm status %s' responda y revisar carga, memoria disponible y latencia del host.", in.Resource),
				"No proponer ni aprobar vm.start hasta confirmar con una consulta exitosa que la VM está detenida.",
				fmt.Sprintf("Revisar logs de pve-cluster y qemu-server para la VM %s y repetir la verificación en solo lectura.", in.Resource),
			},
			Confidence: 0.40,
			ManualOnly: true,
		}
	case "vm_down":
		act := "vm.start"
		diag = Diagnosis{
			Cause:    "La máquina virtual Proxmox no se encuentra en ejecución.",
			Evidence: evidence,
			Plan: []string{
				fmt.Sprintf("Verificar en Proxmox el estado de la VM %s y si hubo un apagado inesperado.", in.Resource),
				fmt.Sprintf("Iniciar la VM %s mediante la acción aprobada vm.start.", in.Resource),
				"Confirmar que la VM arranca correctamente y que sus servicios reportan salud.",
			},
			Confidence: 0.90,
			ActionID:   &act,
			Params:     map[string]string{"vmid": in.Resource},
		}
	default:
		legacy := analyzeHeuristic(in.LogLine, in.Service)
		diag = Diagnosis{
			Cause:      legacy.Cause,
			Evidence:   evidence,
			Plan:       legacy.Steps,
			Confidence: 0.60,
			ManualOnly: true,
		}
	}

	return ValidateAndClampAction(diag, in.Allowlist), nil
}

func nodeOfflinePlan(in IncidentContext) []string {
	return []string{
		fmt.Sprintf("Verificar que el nodo %s esté encendido y accesible desde su consola o proveedor.", in.NodeID),
		"Comprobar la conectividad Tailscale del nodo y si la IP del tailnet responde.",
		"Revisar el estado del servicio ozyagent y sus logs en el nodo.",
		"Confirmar que el heartbeat del nodo reaparece en el panel de OzyShield.",
		"Validar el estado de los servicios del nodo una vez recuperada la conexión.",
	}
}

func dockerPlan(prefix, container, actionID string) []string {
	return []string{
		fmt.Sprintf("Revisar los logs y el estado actual del contenedor %s.", container),
		fmt.Sprintf("%s mediante la acción aprobada %s.", prefix, actionID),
		fmt.Sprintf("Confirmar que el contenedor %s queda activo y saludable.", container),
	}
}
