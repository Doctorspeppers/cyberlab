// Package objects embrulha o cliente S3/MinIO com o que o CyberLab precisa.
//
// Existe pra dar às fases de autoria de cenários (14-16) um lugar pra guardar
// artefatos maiores que o limite de 64KB do corpo JSON da API — bundles de
// cenário, hoje; o que mais vier depois usa o mesmo caminho. O registry
// Docker privado (fase 13) também fala com o MinIO, mas direto, pelo próprio
// driver de storage S3 do `registry:2` — este pacote é só para o que o
// próprio cyberlabd lê e escreve.
package objects

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Client é o acesso ao armazenamento de objetos.
type Client struct {
	API    *minio.Client
	Bucket string
}

// New conecta ao MinIO e confirma que o bucket existe antes de devolver o
// cliente — um cliente que não consegue gravar nada não deve nem sair daqui.
func New(ctx context.Context, endpoint, accessKey, secretKey, bucket string, useSSL bool) (*Client, error) {
	api, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("criar cliente MinIO: %w", err)
	}

	c := &Client{API: api, Bucket: bucket}
	if err := c.Health(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// Health confirma que o bucket configurado existe e está acessível. Usado
// pelo /healthz.
func (c *Client) Health(ctx context.Context) error {
	ok, err := c.API.BucketExists(ctx, c.Bucket)
	if err != nil {
		return fmt.Errorf("MinIO não responde (endpoint e credenciais corretos?): %w", err)
	}
	if !ok {
		return fmt.Errorf("bucket %q não existe no MinIO — crie com `mc mb` antes de subir o cyberlabd", c.Bucket)
	}
	return nil
}

// Put grava r sob key, calculando o sha256 em streaming — o mesmo passe de
// leitura que sobe o objeto também produz o hash, sem buferizar o conteúdo
// inteiro em memória. size é o tamanho esperado do conteúdo; use -1 quando
// não for conhecido de antemão (ex.: lendo direto de uma parte multipart).
func (c *Client) Put(ctx context.Context, key string, r io.Reader, size int64) (sum string, err error) {
	h := sha256.New()
	tee := io.TeeReader(r, h)

	if _, err := c.API.PutObject(ctx, c.Bucket, key, tee, size, minio.PutObjectOptions{}); err != nil {
		return "", fmt.Errorf("gravar objeto %q: %w", key, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Get abre o objeto em key para leitura. Quem chama é responsável por fechar.
func (c *Client) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	obj, err := c.API.GetObject(ctx, c.Bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("abrir objeto %q: %w", key, err)
	}
	// GetObject só falha de verdade no primeiro Read/Stat — confirma aqui
	// pra quem chama não receber um ReadCloser que vai falhar mais tarde.
	if _, err := obj.Stat(); err != nil {
		obj.Close()
		return nil, fmt.Errorf("objeto %q não encontrado: %w", key, err)
	}
	return obj, nil
}

// Delete remove o objeto em key. Não é erro remover algo que já não existe.
func (c *Client) Delete(ctx context.Context, key string) error {
	if err := c.API.RemoveObject(ctx, c.Bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("remover objeto %q: %w", key, err)
	}
	return nil
}

// Presign gera uma URL temporária de download para key, válida por ttl.
func (c *Client) Presign(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := c.API.PresignedGetObject(ctx, c.Bucket, key, ttl, nil)
	if err != nil {
		return "", fmt.Errorf("gerar link temporário para %q: %w", key, err)
	}
	return u.String(), nil
}
