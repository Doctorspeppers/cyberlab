package api

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/google/uuid"

	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// formValueLimit é o teto de tamanho para campos de texto do multipart (nome,
// versão). Não são arquivos; não têm motivo para passar de uma linha.
const formValueLimit = 256

// handleUpload recebe um bundle de cenário via multipart streaming e grava no
// MinIO. Fica fora do grupo com Timeout(30s) — um upload de centenas de MB
// não cabe num prazo pensado para chamadas de API comuns — e não usa
// decodeJSON/maxBodyBytes, que valem 64KB e são para corpos JSON.
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r)

	// Rede de segurança além do limite por parte, aplicado mais abaixo: nada
	// de deixar o corpo inteiro sem teto algum por causa de um bug no loop.
	r.Body = http.MaxBytesReader(w, r.Body, s.UploadMaxBytes+(1<<20))

	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "corpo não é multipart/form-data: "+err.Error())
		return
	}

	var nome, versao, chave, sha string
	var tamanho int64
	var recebeuArquivo bool
	id := uuid.NewString()

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "multipart malformado: "+err.Error())
			return
		}

		switch part.FormName() {
		case "nome":
			nome, err = readFormValue(part)
		case "versao":
			versao, err = readFormValue(part)
		case "arquivo":
			if nome == "" || versao == "" {
				err = fmt.Errorf("envie nome e versao antes do arquivo")
				break
			}
			chave, tamanho, sha, err = s.receiveScenarioFile(r, id, versao, part)
			recebeuArquivo = err == nil
		}
		part.Close()

		if err != nil {
			var tooLarge *tooLargeError
			if errors.As(err, &tooLarge) {
				writeError(w, http.StatusRequestEntityTooLarge, "arquivo maior que o limite permitido")
				return
			}
			writeError(w, http.StatusBadRequest, "campo inválido: "+err.Error())
			return
		}
	}

	if !recebeuArquivo {
		writeError(w, http.StatusBadRequest, "nenhum arquivo enviado no campo \"arquivo\"")
		return
	}

	sc := store.ScenarioUpload{
		ID:           id,
		Nome:         nome,
		Versao:       versao,
		AutorID:      user.ID,
		ChaveObjeto:  chave,
		TamanhoBytes: tamanho,
		SHA256:       sha,
	}
	if _, err := s.Store.CreateScenarioUpload(r.Context(), sc); err != nil {
		// O objeto já está gravado no MinIO; não desfazemos o upload por uma
		// falha só de metadado — é mais fácil recuperar reenviando o registro
		// do que perder um upload de centenas de MB por um erro no Postgres.
		s.Log.Error("registrar cenário", "error", err, "chave", chave)
		writeError(w, http.StatusInternalServerError, "arquivo gravado, mas falhou ao registrar o metadado")
		return
	}

	s.Log.Info("cenário enviado", "nome", nome, "versao", versao, "tamanho_bytes", tamanho, "por", user.Email)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":            id,
		"sha256":        sha,
		"tamanho_bytes": tamanho,
	})
}

// tooLargeError marca que a parte excedeu o teto configurado.
type tooLargeError struct{}

func (*tooLargeError) Error() string { return "arquivo acima do limite permitido" }

// receiveScenarioFile grava o conteúdo de part no MinIO, sob a chave
// cenarios/<id>/<versao>/<arquivo>, aplicando o teto de UploadMaxBytes.
func (s *Server) receiveScenarioFile(r *http.Request, id, versao string, part *multipart.Part) (chave string, tamanho int64, sha string, err error) {
	nomeArquivo := part.FileName()
	if nomeArquivo == "" {
		return "", 0, "", fmt.Errorf("a parte \"arquivo\" precisa de um nome de arquivo")
	}
	chave = fmt.Sprintf("cenarios/%s/%s/%s", id, versao, nomeArquivo)

	// N = teto + 1: se o Put consumir tudo isso, o arquivo tem pelo menos
	// UploadMaxBytes+1 bytes, ou seja, estourou.
	limited := &io.LimitedReader{R: part, N: s.UploadMaxBytes + 1}

	sum, err := s.Objects.Put(r.Context(), chave, limited, -1)
	if err != nil {
		return "", 0, "", fmt.Errorf("gravar arquivo: %w", err)
	}

	escrito := (s.UploadMaxBytes + 1) - limited.N
	if escrito > s.UploadMaxBytes {
		_ = s.Objects.Delete(r.Context(), chave)
		return "", 0, "", &tooLargeError{}
	}
	return chave, escrito, sum, nil
}

// readFormValue lê um campo de texto do multipart, com teto de tamanho.
func readFormValue(part *multipart.Part) (string, error) {
	limited := &io.LimitedReader{R: part, N: formValueLimit + 1}
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", fmt.Errorf("ler campo %q: %w", part.FormName(), err)
	}
	if limited.N <= 0 {
		return "", fmt.Errorf("campo %q maior que %d bytes", part.FormName(), formValueLimit)
	}
	return string(data), nil
}
