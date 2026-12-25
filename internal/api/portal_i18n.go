package api

import (
	"net/http"
	"strings"
)

// PortalStrings holds localized UI copy for the custom Go-rendered HTML portals.
type PortalStrings struct {
	HTMLLang        string
	BackToDashboard string
	PageNotFound    string
	PageNotFoundMsg string
	ReturnHome      string
	ShareExpired    string
	ShareExpiredMsg string
	SignInTitle     string
	ProtectedDMS    string
	VaultTitle      string
	ScannerTitle    string
}

// resolvePortalLang determines the preferred portal locale (en-US, pt-PT, or pt-BR)
// from the URL prefix, django_language cookie, or Accept-Language header.
func resolvePortalLang(r *http.Request) string {
	if r == nil {
		return "en-US"
	}
	path := r.URL.Path
	if len(path) >= 6 && path[0] == '/' && path[3] == '-' {
		prefix := path[1:6]
		if prefix == "pt-PT" || prefix == "pt-BR" || prefix == "en-US" {
			return prefix
		}
	}
	if c, err := r.Cookie("django_language"); err == nil {
		switch c.Value {
		case "pt-PT", "pt-BR", "en-US":
			return c.Value
		}
	}
	accept := strings.ToLower(r.Header.Get("Accept-Language"))
	if strings.Contains(accept, "pt-br") {
		return "pt-BR"
	}
	if strings.Contains(accept, "pt") {
		return "pt-PT"
	}
	return "en-US"
}

func getPortalStrings(r *http.Request) PortalStrings {
	switch resolvePortalLang(r) {
	case "pt-PT":
		return PortalStrings{
			HTMLLang:        "pt-PT",
			BackToDashboard: "← Voltar ao Painel",
			PageNotFound:    "Página não encontrada",
			PageNotFoundMsg: "A página ou recurso solicitado não foi encontrado nesta instância do Paperless.",
			ReturnHome:      "← Voltar ao Painel",
			ShareExpired:    "Link de partilha expirado",
			ShareExpiredMsg: "Este link de partilha expirou e já não está acessível. Peça um novo link ao proprietário.",
			SignInTitle:     "Iniciar sessão - Paperless-ngx",
			ProtectedDMS:    "Gestão Documental Protegida",
			VaultTitle:      "Cofre Criptográfico - Paperless-ngx",
			ScannerTitle:    "Digitalizador de Rede - Paperless-ngx",
		}
	case "pt-BR":
		return PortalStrings{
			HTMLLang:        "pt-BR",
			BackToDashboard: "← Voltar ao Painel",
			PageNotFound:    "Página não encontrada",
			PageNotFoundMsg: "A página ou recurso solicitado não foi encontrado nesta instância do Paperless.",
			ReturnHome:      "← Voltar ao Painel",
			ShareExpired:    "Link de compartilhamento expirado",
			ShareExpiredMsg: "Este link expirou e não está mais acessível. Solicite um novo link ao proprietário.",
			SignInTitle:     "Entrar - Paperless-ngx",
			ProtectedDMS:    "Gestão Documental Protegida",
			VaultTitle:      "Cofre Criptográfico - Paperless-ngx",
			ScannerTitle:    "Scanner de Rede - Paperless-ngx",
		}
	default:
		return PortalStrings{
			HTMLLang:        "en",
			BackToDashboard: "← Back to Dashboard",
			PageNotFound:    "Page Not Found",
			PageNotFoundMsg: "The page or resource you requested could not be found on this Paperless instance.",
			ReturnHome:      "← Return to Dashboard",
			ShareExpired:    "Share Link Expired",
			ShareExpiredMsg: "This document share link has expired and is no longer accessible. Please contact the owner for a new link.",
			SignInTitle:     "Sign in - Paperless-ngx",
			ProtectedDMS:    "Protected Document Management",
			VaultTitle:      "Cryptographic Vault - Paperless-ngx",
			ScannerTitle:    "Network Scanner - Paperless-ngx",
		}
	}
}
