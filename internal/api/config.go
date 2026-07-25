package api

import "net/http"

// clientConfig são os valores que o painel precisa saber sobre esta
// instalação e não tem como adivinhar.
//
// Existe porque o painel monta comandos que o aluno copia e cola. Chutar a
// porta do bastion — como fazia antes, fixando 2222 no código — entrega ao
// aluno um comando que não conecta, e ele não tem como saber por quê. Vários
// provedores filtram portas alternativas de SSH, então a porta real varia por
// instalação.
type clientConfig struct {
	// SSHHost é o nome que o aluno usa no comando ssh.
	SSHHost string `json:"ssh_host"`
	// SSHPort é a porta publicada do bastion, vista de fora.
	SSHPort int `json:"ssh_port"`
	// Domain é o domínio base dos labs; vazio quando a exposição HTTP não
	// está configurada.
	Domain string `json:"domain"`
}

func (s *Server) handleClientConfig(w http.ResponseWriter, r *http.Request) {
	cfg := clientConfig{
		SSHHost: s.SSHHost,
		SSHPort: s.SSHPort,
		Domain:  s.Domain,
	}

	// Sem host configurado, o melhor palpite é o mesmo host do painel — é
	// verdade na instalação de desenvolvimento e num deploy de host único.
	if cfg.SSHHost == "" {
		cfg.SSHHost = r.Host
		if h, _, ok := splitHostPort(r.Host); ok {
			cfg.SSHHost = h
		}
	}
	if cfg.SSHPort == 0 {
		cfg.SSHPort = 2222
	}

	writeJSON(w, http.StatusOK, cfg)
}

// splitHostPort separa host e porta sem falhar quando não há porta.
func splitHostPort(hostport string) (host, port string, ok bool) {
	for i := len(hostport) - 1; i >= 0; i-- {
		switch hostport[i] {
		case ':':
			return hostport[:i], hostport[i+1:], true
		case ']':
			return hostport, "", false
		}
	}
	return hostport, "", false
}
