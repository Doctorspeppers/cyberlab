// Package config carrega a configuração do processo a partir do ambiente.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config reúne tudo que o cyberlabd precisa saber para subir.
type Config struct {
	// Addr é o endereço de escuta da API. Padrão 127.0.0.1:8080 — ligar em
	// 0.0.0.0 é decisão de deploy, feita pelo compose de produção.
	Addr string

	// DBDSN é a string de conexão do PostgreSQL.
	DBDSN string

	// DockerHost sobrescreve o endpoint do daemon. Vazio usa a descoberta
	// padrão do SDK (DOCKER_HOST, senão o socket unix).
	DockerHost string

	// LabPrefix prefixa todo container e rede criados, para não colidir com
	// outros projetos que já rodem no mesmo host.
	LabPrefix string

	// TemplatesDir é o diretório do catálogo de cenários.
	TemplatesDir string

	// BaseURL é a raiz pública do painel, usada nos links de convite.
	BaseURL string

	// SecureCookies marca os cookies de sessão como Secure. Precisa ficar
	// ligado em produção e desligado em desenvolvimento sobre HTTP puro,
	// senão o navegador descarta o cookie sem avisar.
	SecureCookies bool

	// SSHAddr é onde o bastion escuta. Fica em 2222 dentro do container; a
	// publicação para a porta do host é decisão do compose.
	SSHAddr string

	// SSHHostKey é o arquivo da chave de host do bastion. Precisa persistir
	// entre reinícios, senão todo cliente acusa mudança de chave — o mesmo
	// aviso que um ataque de interceptação produziria.
	SSHHostKey string

	// Domain é o domínio base dos labs, ex. labs.exemplo.com. Exige um
	// registro A wildcard apontando para o servidor.
	Domain string

	// TraefikDynamicPath é o arquivo de configuração dinâmica que o Traefik
	// observa. Vazio desliga o modo de exposição HTTP.
	TraefikDynamicPath string

	// TraefikCertResolver é o resolvedor ACME configurado no Traefik.
	TraefikCertResolver string

	// TraefikContainer é o nome do container do Traefik, conectado à rede de
	// borda de cada lab que exponha HTTP.
	TraefikContainer string

	// PanelService é host:porta do painel na rede do control plane, para o
	// Traefik roteá-lo no domínio raiz.
	PanelService string

	// RegistryDomain é o domínio do registry Docker privado (fase 13). Vazio
	// desliga a rota — o registry continua acessível só de dentro do host.
	RegistryDomain string

	// RegistryService é host:porta do registry na rede do control plane.
	RegistryService string

	// RegistryUser e RegistryPassword autenticam os pulls do próprio
	// cyberlabd contra o registry — ele exige credencial pra qualquer
	// operação, não só push. Uma conta de serviço própria, separada da
	// credencial humana de `docker login`, então trocar uma não derruba a
	// outra.
	RegistryUser     string
	RegistryPassword string

	// S3Endpoint, S3AccessKey e S3SecretKey são as credenciais do MinIO
	// usado tanto pelo storage do registry quanto pelo upload de cenários.
	// AccessKey/SecretKey vazios desligam /api/uploads: sem credencial não
	// há como abrir o cliente.
	S3Endpoint  string
	S3AccessKey string
	S3SecretKey string

	// S3Bucket é o bucket usado pelo cyberlabd para gravar cenários — não o
	// bucket do registry, que é interno à configuração dele mesmo.
	S3Bucket string

	// UploadMaxBytes é o teto de tamanho aceito por /api/uploads.
	UploadMaxBytes int64

	// ForceHTTP1 anuncia apenas http/1.1 no ALPN dos roteadores, o que faz o
	// WebSocket funcionar em navegador. Desligado por padrão.
	ForceHTTP1 bool

	// SSHPublicPort é a porta do bastion vista de fora. Difere da porta em
	// que ele escuta quando o compose republica noutra — o que acontece
	// sempre que o provedor bloqueia a 2222.
	SSHPublicPort int

	// SSHPublicHost é o host que o aluno usa no comando ssh. Vazio deriva do
	// domínio dos labs.
	SSHPublicHost string

	// PortMin e PortMax delimitam a faixa de portas de host usada pelos modos
	// TCP. Faixa dedicada mantém previsível o que liberar no firewall.
	PortMin int
	PortMax int

	// ShutdownTimeout é quanto o servidor espera as conexões em voo
	// terminarem antes de fechar à força.
	ShutdownTimeout time.Duration
}

// Load lê a configuração do ambiente, aplicando padrões de desenvolvimento.
func Load() (Config, error) {
	c := Config{
		Addr:          env("CYBERLAB_ADDR", "127.0.0.1:8080"),
		DBDSN:         env("CYBERLAB_DB", "postgres://cyberlab:cyberlab@127.0.0.1:5432/cyberlab?sslmode=disable"),
		DockerHost:    os.Getenv("CYBERLAB_DOCKER_HOST"),
		LabPrefix:     env("CYBERLAB_PREFIX", "cl"),
		TemplatesDir:  env("CYBERLAB_TEMPLATES", "./templates"),
		BaseURL:       env("CYBERLAB_BASE_URL", "http://127.0.0.1:8080"),
		SecureCookies: os.Getenv("CYBERLAB_SECURE_COOKIES") == "true",
		SSHAddr:       env("CYBERLAB_SSH_ADDR", "0.0.0.0:2222"),
		SSHHostKey:    env("CYBERLAB_SSH_HOSTKEY", "./data/ssh_host_ed25519_key"),

		Domain:              os.Getenv("CYBERLAB_DOMAIN"),
		TraefikDynamicPath:  os.Getenv("CYBERLAB_TRAEFIK_DYNAMIC"),
		TraefikCertResolver: env("CYBERLAB_TRAEFIK_RESOLVER", "cloudflare"),
		TraefikContainer:    env("CYBERLAB_TRAEFIK_CONTAINER", "traefik"),
		PanelService:        env("CYBERLAB_PANEL_SERVICE", "cyberlabd:8080"),
		ForceHTTP1:          os.Getenv("CYBERLAB_FORCE_HTTP1") == "true",
		SSHPublicPort:       2222,
		SSHPublicHost:       os.Getenv("CYBERLAB_SSH_PUBLIC_HOST"),
		PortMin:             30000,
		PortMax:             32000,
		ShutdownTimeout:     15 * time.Second,

		RegistryDomain:   os.Getenv("CYBERLAB_REGISTRY_DOMAIN"),
		RegistryService:  env("CYBERLAB_REGISTRY_SERVICE", "registry:5000"),
		RegistryUser:     os.Getenv("CYBERLAB_REGISTRY_USER"),
		RegistryPassword: os.Getenv("CYBERLAB_REGISTRY_PASSWORD"),
		S3Endpoint:       env("CYBERLAB_S3_ENDPOINT", "minio:9000"),
		S3AccessKey:      os.Getenv("MINIO_ROOT_USER"),
		S3SecretKey:      os.Getenv("MINIO_ROOT_PASSWORD"),
		S3Bucket:         env("CYBERLAB_S3_BUCKET", "cyberlab"),
		UploadMaxBytes:   838860800, // 800MB, o teto que a issue do registry já definiu
	}

	if v := os.Getenv("CYBERLAB_UPLOAD_MAX_BYTES"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("CYBERLAB_UPLOAD_MAX_BYTES deve ser um número positivo de bytes, recebido %q", v)
		}
		c.UploadMaxBytes = n
	}

	if v := os.Getenv("CYBERLAB_SHUTDOWN_TIMEOUT"); v != "" {
		secs, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("CYBERLAB_SHUTDOWN_TIMEOUT deve ser um número de segundos, recebido %q", v)
		}
		c.ShutdownTimeout = time.Duration(secs) * time.Second
	}

	for _, p := range []struct {
		key string
		dst *int
	}{
		{"CYBERLAB_PORT_MIN", &c.PortMin},
		{"CYBERLAB_PORT_MAX", &c.PortMax},
		{"CYBERLAB_SSH_PORT", &c.SSHPublicPort},
	} {
		if v := os.Getenv(p.key); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 65535 {
				return Config{}, fmt.Errorf("%s deve ser uma porta válida, recebido %q", p.key, v)
			}
			*p.dst = n
		}
	}
	if c.PortMax < c.PortMin {
		return Config{}, fmt.Errorf("CYBERLAB_PORT_MAX (%d) não pode ser menor que CYBERLAB_PORT_MIN (%d)", c.PortMax, c.PortMin)
	}

	if c.SSHPublicHost == "" {
		c.SSHPublicHost = c.Domain
	}

	if c.LabPrefix == "" {
		return Config{}, fmt.Errorf("CYBERLAB_PREFIX não pode ser vazio: é ele que separa os objetos do CyberLab dos demais containers do host")
	}

	return c, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
