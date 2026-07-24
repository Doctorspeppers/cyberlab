package auth

import (
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

// ParsePublicKey valida uma chave pública SSH e devolve a forma canônica junto
// da impressão digital SHA-256.
//
// Guardar a forma canônica em vez do texto colado pelo usuário garante que a
// mesma chave sempre produza a mesma linha, independente de comentário ou
// espaços — e a impressão digital é o que o bastion usa para resolver quem
// está conectando.
func ParsePublicKey(input string) (canonical, fingerprint string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", fmt.Errorf("cole a chave pública, o conteúdo do arquivo terminado em .pub")
	}

	key, comment, _, _, err := ssh.ParseAuthorizedKey([]byte(input))
	if err != nil {
		return "", "", fmt.Errorf("isso não é uma chave pública SSH válida (esperado algo como \"ssh-ed25519 AAAA... voce@maquina\")")
	}

	// Chave privada colada por engano é um acidente comum e caro; o parser
	// acima já teria falhado, mas a mensagem explícita ajuda.
	if strings.Contains(input, "PRIVATE KEY") {
		return "", "", fmt.Errorf("isso é uma chave privada: cole o arquivo .pub, não a chave secreta")
	}

	canonical = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
	if comment != "" {
		canonical += " " + comment
	}
	return canonical, ssh.FingerprintSHA256(key), nil
}

// FingerprintOf devolve a impressão digital de uma chave já interpretada. É o
// caminho usado pelo bastion a cada tentativa de conexão.
func FingerprintOf(key ssh.PublicKey) string {
	return ssh.FingerprintSHA256(key)
}
