package dockerx

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
)

// EncodeRegistryAuth monta o valor do cabeçalho X-Registry-Auth a partir de
// usuário e senha em texto puro.
//
// Um registry rodando com REGISTRY_AUTH=htpasswd exige autenticação para
// QUALQUER operação — inclusive pull —, não só push. Não existe modo
// "leitura livre, escrita autenticada" no htpasswd puro do registry:2, então
// sem isso o provisionador falharia ao puxar uma imagem que só existe no
// registry, mesmo sem nada de errado no lado dele.
func EncodeRegistryAuth(username, password string) (string, error) {
	auth := struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{username, password}

	data, err := json.Marshal(auth)
	if err != nil {
		return "", fmt.Errorf("codificar credencial do registry: %w", err)
	}
	return base64.URLEncoding.EncodeToString(data), nil
}

// HasImage informa se a imagem já está presente localmente.
func (c *Client) HasImage(ctx context.Context, ref string) (bool, error) {
	imgs, err := c.API.ImageList(ctx, image.ListOptions{
		Filters: filters.NewArgs(filters.Arg("reference", ref)),
	})
	if err != nil {
		return false, fmt.Errorf("consultar imagem %s: %w", ref, err)
	}
	return len(imgs) > 0, nil
}

// PullImage baixa uma imagem, drenando o stream de progresso até o fim. O
// Docker só considera o pull concluído quando o corpo da resposta acaba, então
// descartar o stream antes da hora aborta o download.
//
// onProgress, se não for nil, recebe as mensagens de status para exibição.
func (c *Client) PullImage(ctx context.Context, ref string, onProgress func(status string)) error {
	// A credencial só vale para o registry privado. Mandá-la em toda imagem
	// quebraria o pull de imagens públicas: o Docker Hub, por exemplo, recusa
	// a requisição quando recebe Basic Auth com credencial que não é dele —
	// não ignora em silêncio e cai para anônimo.
	var auth string
	if c.RegistryHost != "" && strings.HasPrefix(ref, c.RegistryHost+"/") {
		auth = c.RegistryAuth
	}

	body, err := c.API.ImagePull(ctx, ref, image.PullOptions{RegistryAuth: auth})
	if err != nil {
		return fmt.Errorf("baixar imagem %s: %w", ref, err)
	}
	defer body.Close()

	dec := json.NewDecoder(body)
	for {
		var msg struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if err := dec.Decode(&msg); err != nil {
			if err == io.EOF {
				break
			}
			return fmt.Errorf("ler progresso do pull de %s: %w", ref, err)
		}
		if msg.Error != "" {
			return fmt.Errorf("baixar imagem %s: %s", ref, msg.Error)
		}
		if onProgress != nil && msg.Status != "" {
			onProgress(msg.Status)
		}
	}
	return nil
}

// EnsureImage baixa a imagem apenas se ela ainda não existir localmente.
func (c *Client) EnsureImage(ctx context.Context, ref string, onProgress func(status string)) error {
	has, err := c.HasImage(ctx, ref)
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	return c.PullImage(ctx, ref, onProgress)
}
