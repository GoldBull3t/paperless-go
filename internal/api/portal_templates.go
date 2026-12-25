package api

import (
	"embed"
	"html/template"
	"net/http"
)

//go:embed templates/*.html
var portalTemplatesFS embed.FS

var portalTemplates = template.Must(template.ParseFS(portalTemplatesFS, "templates/*.html"))

func renderPortalTemplate(w http.ResponseWriter, status int, name string, data interface{}) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := portalTemplates.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "Template render error", http.StatusInternalServerError)
	}
}
