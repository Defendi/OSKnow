package infrastructure

import "github.com/osknow/osknow/services/core/internal/domain"

// DetectAllowedAttachmentMIME delega a validação de magic bytes reais (PNG, JPEG, WebP, PDF) ao domínio.
func DetectAllowedAttachmentMIME(header []byte) (string, bool) {
	return domain.DetectAllowedAttachmentMIME(header)
}

// IsImageMIME indica se o MIME validado corresponde a uma imagem renderizável inline.
func IsImageMIME(contentType string) bool {
	return domain.IsImageMIME(contentType)
}
