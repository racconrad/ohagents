package sdd

import "fmt"

// GenerateTasksTemplate generates a formal SDD Tasks.md template for Obsidian.
func GenerateTasksTemplate(featureName string) string {
	if featureName == "" {
		featureName = "Nueva Funcionalidad"
	}

	return fmt.Sprintf(`# Tareas: %s

## Resumen y Objetivo
Breve descripción técnica del objetivo, motivación y resultado observable esperado.

## Reglas de Ejecución y Restricciones
- **Convención de Commits:** Conventional Commits en inglés imperativo ('feat(scope): description').
- **Alcance Bounded:** Modificar únicamente los archivos listados en la superficie de cada paquete de trabajo.
- **Verificación:** Todo paquete de trabajo debe validar que su comando de prueba finalice con código de salida 0.

## Siguiente acción
- [ ] [WP-01] Definición de contratos y pruebas unitarias iniciales
  - **Superficie:** internal/%s/contract.go, internal/%s/contract_test.go
  - **Verificación:** go test -v ./internal/%s -run TestContract
  - **Restricciones:** No tocar capas de persistencia ni modificar configuraciones globales.

## Paquetes de Trabajo (Work Packages)

- [ ] [WP-02] Implementación de lógica interna y manejo de errores
  - **Superficie:** internal/%s/service.go, internal/%s/service_test.go
  - **Verificación:** go test -v ./internal/%s -run TestServiceLogic
  - **Restricciones:** Manejo explícito de errores de borde (valores nulos o vacíos).

- [ ] [WP-03] Integración y validación de configuración
  - **Superficie:** internal/config/config.go, internal/%s/
  - **Verificación:** go test -v ./...
  - **Restricciones:** No exponer secretos ni modificar puertos de red predeterminados.
`, featureName, featureName, featureName, featureName, featureName, featureName, featureName, featureName)
}
