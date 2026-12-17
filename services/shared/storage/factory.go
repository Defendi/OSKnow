package storage

import (
	"fmt"
	"os"
	"strings"
)

const (
	DriverFilesystem   = "filesystem"
	DriverS3           = "s3"
	DefaultStorageRoot = "/var/lib/osknow/library"
)

// Config agrupa a configuração de seleção do driver de storage.
type Config struct {
	Driver  string
	RootDir string
	S3      S3Config
}

// LoadConfigFromEnv lê a configuração do StorageAdapter a partir das variáveis de ambiente.
func LoadConfigFromEnv() Config {
	driver := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_DRIVER")))
	if driver == "" {
		driver = DriverFilesystem
	}
	rootDir := strings.TrimSpace(os.Getenv("STORAGE_ROOT"))
	if rootDir == "" {
		rootDir = DefaultStorageRoot
	}
	return Config{
		Driver:  driver,
		RootDir: rootDir,
		S3: S3Config{
			Endpoint:        strings.TrimSpace(os.Getenv("S3_ENDPOINT")),
			Bucket:          strings.TrimSpace(os.Getenv("S3_BUCKET")),
			Region:          strings.TrimSpace(os.Getenv("S3_REGION")),
			AccessKeyID:     strings.TrimSpace(os.Getenv("S3_ACCESS_KEY_ID")),
			SecretAccessKey: strings.TrimSpace(os.Getenv("S3_SECRET_ACCESS_KEY")),
			UsePathStyle:    strings.EqualFold(strings.TrimSpace(os.Getenv("S3_USE_PATH_STYLE")), "true"),
		},
	}
}

// NewStorageAdapter instancia o adaptador configurado de forma fail-closed.
func NewStorageAdapter(cfg Config) (StorageAdapter, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Driver)) {
	case "", DriverFilesystem:
		return NewFilesystemStorageAdapter(cfg.RootDir)
	case DriverS3:
		return NewS3StorageAdapter(cfg.S3)
	default:
		return nil, fmt.Errorf("%w: driver de storage não suportado (%q)", ErrInvalidStorageConfig, cfg.Driver)
	}
}
