package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ServiceConfig contém a configuração básica validada na inicialização de um microsserviço.
type ServiceConfig struct {
	ServiceName string
	Port        int
	AppEnv      string
	LogLevel    string
	Values      map[string]string
}

// LoadServiceConfig carrega e valida variáveis de ambiente obrigatórias em modo fail-closed.
// Caso PORT ou qualquer variável em required esteja ausente ou vazia, retorna erro explícito.
func LoadServiceConfig(serviceName string, required []string) (*ServiceConfig, error) {
	if strings.TrimSpace(serviceName) == "" {
		return nil, fmt.Errorf("config: serviceName obrigatório")
	}

	var missing []string
	values := make(map[string]string, len(required)+1)

	portRaw := strings.TrimSpace(os.Getenv("PORT"))
	if portRaw == "" {
		missing = append(missing, "PORT")
	}

	for _, key := range required {
		val := strings.TrimSpace(os.Getenv(key))
		if val == "" {
			missing = append(missing, key)
			continue
		}
		values[key] = val
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("config[%s]: variáveis de ambiente obrigatórias ausentes: %s", serviceName, strings.Join(missing, ", "))
	}

	port, err := strconv.Atoi(portRaw)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("config[%s]: PORT inválida (%q): deve estar entre 1 e 65535", serviceName, portRaw)
	}

	appEnv := strings.TrimSpace(os.Getenv("APP_ENV"))
	if appEnv == "" {
		appEnv = "development"
	}

	logLevel := strings.ToUpper(strings.TrimSpace(os.Getenv("LOG_LEVEL")))
	if logLevel == "" {
		logLevel = "INFO"
	}

	return &ServiceConfig{
		ServiceName: serviceName,
		Port:        port,
		AppEnv:      appEnv,
		LogLevel:    logLevel,
		Values:      values,
	}, nil
}

// Require retorna o valor de uma variável previamente validada.
func (c *ServiceConfig) Require(key string) string {
	if c == nil || c.Values == nil {
		return ""
	}
	return c.Values[key]
}
