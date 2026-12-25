package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolvePortalLang(t *testing.T) {
	reqPT := httptest.NewRequest("GET", "/pt-PT/vault", nil)
	if got := resolvePortalLang(reqPT); got != "pt-PT" {
		t.Fatalf("expected pt-PT from path, got %q", got)
	}

	reqCookie := httptest.NewRequest("GET", "/vault", nil)
	reqCookie.AddCookie(&http.Cookie{Name: "django_language", Value: "pt-BR"})
	if got := resolvePortalLang(reqCookie); got != "pt-BR" {
		t.Fatalf("expected pt-BR from cookie, got %q", got)
	}

	reqAccept := httptest.NewRequest("GET", "/accounts/login/", nil)
	reqAccept.Header.Set("Accept-Language", "pt-PT,pt;q=0.9,en;q=0.8")
	if got := resolvePortalLang(reqAccept); got != "pt-PT" {
		t.Fatalf("expected pt-PT from Accept-Language, got %q", got)
	}

	reqDefault := httptest.NewRequest("GET", "/accounts/login/", nil)
	if got := resolvePortalLang(reqDefault); got != "en-US" {
		t.Fatalf("expected en-US fallback, got %q", got)
	}
}

func TestVaultPortalIncludesSharedCSSAndDynamicLang(t *testing.T) {
	vh := NewVaultHandler(nil)
	req := httptest.NewRequest("GET", "/pt-PT/vault", nil)
	w := httptest.NewRecorder()
	vh.VaultPage(w, req)

	body := w.Body.String()
	if !strings.Contains(body, `lang="pt-PT"`) {
		t.Fatalf("expected dynamic lang=\"pt-PT\" on /vault portal")
	}
	if !strings.Contains(body, `/static/portals.css`) {
		t.Fatalf("expected shared /static/portals.css stylesheet link on /vault portal")
	}
	if !strings.Contains(body, "Voltar ao Painel") {
		t.Fatalf("expected localized pt-PT dashboard button on /vault portal")
	}
}
