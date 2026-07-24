package dockerx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
)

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
	body, err := c.API.ImagePull(ctx, ref, image.PullOptions{})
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
