import { useQuery } from "@tanstack/react-query";
import { api, type ClientConfig } from "@/lib/api";

/**
 * Configuração desta instalação.
 *
 * A porta do bastion varia por servidor — vários provedores filtram portas
 * alternativas de SSH —, então o painel pergunta em vez de fixar 2222 e
 * entregar ao aluno um comando que não conecta.
 */
export function useConfig(): ClientConfig {
  const { data } = useQuery({
    queryKey: ["config"],
    queryFn: api.config,
    staleTime: Infinity,
  });

  return data ?? { ssh_host: location.hostname, ssh_port: 2222, domain: "" };
}
