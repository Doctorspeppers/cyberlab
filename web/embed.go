// Package web serve o painel já compilado, embutido no binário.
//
// Um binário só, sem diretório de assets para copiar junto no deploy — é o
// mesmo motivo de o SQLite ser em Go puro.
package web

import (
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// O prefixo all: inclui arquivos começados com ponto, o que mantém o
// placeholder versionado e permite compilar num clone limpo, antes de
// qualquer `npm run build`.
//
//go:embed all:dist
var distFS embed.FS

// Available informa se há um painel compilado embutido. Sem ele o cyberlabd
// continua servindo a API normalmente — só o painel fica indisponível.
func Available() bool {
	_, err := distFS.Open("dist/index.html")
	return err == nil
}

// Handler serve o painel, com o comportamento que uma aplicação de página
// única precisa: caminho que não corresponde a arquivo devolve o index, para
// o roteador do cliente resolver a rota.
func Handler() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "painel não embutido neste binário", http.StatusNotFound)
		})
	}

	files := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !Available() {
			http.Error(w,
				"painel não compilado: rode `make web` e reconstrua o binário",
				http.StatusServiceUnavailable)
			return
		}

		clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if clean == "." || clean == "" {
			clean = "index.html"
		}

		if _, err := fs.Stat(sub, clean); err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				http.Error(w, "erro ao ler o painel", http.StatusInternalServerError)
				return
			}
			// Rota do cliente: entrega o index e deixa o roteador decidir.
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}

		// Os arquivos com hash no nome nunca mudam de conteúdo; o index não
		// pode ser cacheado, senão um deploy novo continuaria apontando para
		// os assets antigos.
		if strings.HasPrefix(clean, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}

		files.ServeHTTP(w, r)
	})
}
