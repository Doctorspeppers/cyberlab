import { useEffect, useState } from "react";
import { Link, useParams } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  Trash2,
  RefreshCw,
  Info,
  SquareTerminal as TerminalIcon,
  Users,
} from "lucide-react";
import { api, subscribeToEvents } from "@/lib/api";
import { useConfig } from "@/lib/useConfig";
import { useAuth } from "@/lib/auth";
import { TopologyGraph } from "@/components/Topology";
import { ContainerTerminal } from "@/components/Terminal";
import { CoopTerminal } from "@/components/CoopTerminal";
import { Exposures } from "@/components/Exposures";
import { Captures } from "@/components/Captures";
import { Roteiro } from "@/components/Roteiro";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Alert, Badge, Separator, Spinner } from "@/components/ui/primitives";

export function LabDetailPage() {
  // O "/layout" no caminho vem da rota de layout sem path declarada no
  // roteador; é o id interno da rota, não a URL que o usuário vê.
  const { slug } = useParams({ from: "/layout/labs/$slug" });
  const qc = useQueryClient();
  const [error, setError] = useState("");
  const [terminalNode, setTerminalNode] = useState<string | null>(null);
  const cfg = useConfig();
  const { user } = useAuth();
  const [coop, setCoop] = useState<Awaited<ReturnType<typeof api.shareTerminal>> | null>(null);

  const lab = useQuery({
    queryKey: ["lab", slug],
    queryFn: () => api.getLab(slug),
    refetchInterval: 15_000,
  });

  // O fluxo de eventos evita depender do intervalo de recarga: uma mudança
  // feita pela CLI, ou por outro aluno, aparece aqui na hora.
  useEffect(() => {
    return subscribeToEvents((change) => {
      if (change.lab_id === lab.data?.lab_id) {
        qc.invalidateQueries({ queryKey: ["lab", slug] });
      }
    });
  }, [qc, slug, lab.data?.lab_id]);

  // A resposta de connect/disconnect já é a topologia nova, então dá para
  // gravá-la direto no cache em vez de refazer a consulta.
  const applyTopology = (top: Awaited<ReturnType<typeof api.connect>>) => {
    setError("");
    qc.setQueryData(["lab", slug], top);
  };
  const reportError = (e: unknown) =>
    setError(e instanceof Error ? e.message : "a operação falhou");

  const connectMut = useMutation({
    mutationFn: ({ node, network }: { node: string; network: string }) =>
      api.connect(slug, node, network),
    onSuccess: applyTopology,
    onError: reportError,
  });

  const disconnectMut = useMutation({
    mutationFn: ({ node, network }: { node: string; network: string }) =>
      api.disconnect(slug, node, network),
    onSuccess: applyTopology,
    onError: reportError,
  });

  const destroy = useMutation({
    mutationFn: () => api.deleteLab(slug),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["labs"] });
      history.pushState(null, "", "/");
      location.reload();
    },
  });

  if (lab.isLoading) {
    return (
      <div className="flex items-center gap-2 text-muted-foreground">
        <Spinner /> carregando a topologia…
      </div>
    );
  }

  if (lab.isError || !lab.data) {
    return (
      <div className="flex flex-col gap-4">
        <Alert variant="destructive">
          {lab.error instanceof Error ? lab.error.message : "lab não encontrado"}
        </Alert>
        <Button asChild variant="outline" className="self-start">
          <Link to="/">
            <ArrowLeft /> Voltar
          </Link>
        </Button>
      </div>
    );
  }

  const top = lab.data;

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-center gap-3">
        <Button asChild variant="ghost" size="icon" aria-label="voltar">
          <Link to="/">
            <ArrowLeft />
          </Link>
        </Button>

        <div>
          <h1 className="font-mono text-2xl font-semibold tracking-tight">{top.slug}</h1>
          <p className="text-sm text-muted-foreground">{top.template}</p>
        </div>

        <div className="ml-auto flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => qc.invalidateQueries({ queryKey: ["lab", slug] })}
          >
            <RefreshCw /> Atualizar
          </Button>
          <Button
            variant="ghost"
            size="sm"
            className="text-destructive"
            onClick={() => {
              if (confirm(`Destruir o lab ${slug}? Tudo que estiver dentro se perde.`)) {
                destroy.mutate();
              }
            }}
          >
            <Trash2 /> Destruir
          </Button>
        </div>
      </header>

      {error && <Alert variant="destructive">{error}</Alert>}

      {/* Fica acima da topologia porque, durante a aula, é o que o instrutor
          consulta entre um bloco e outro. Recolhido ocupa uma linha, e o
          componente não renderiza nada para aluno. */}
      <Roteiro template={top.template} />

      <Alert variant="accent" className="flex items-start gap-2">
        <Info className="mt-0.5 size-4 shrink-0" />
        <span>
          Arraste do ponto de um host até uma rede para conectá-lo ao vivo. Clique numa linha —
          ou numa rede — para selecioná-la e desconectar. O container não é recriado em nenhum dos
          dois casos.
        </span>
      </Alert>

      <TopologyGraph
        topology={top}
        onConnectNode={(node, network) => connectMut.mutate({ node, network })}
        onDisconnectNode={(node, network) => disconnectMut.mutate({ node, network })}
      />

      {coop && (
        <Card>
          <CardHeader>
            <CardTitle className="text-sm">Terminal compartilhado</CardTitle>
            <CardDescription>
              Passe o código de entrada a quem for acompanhar. Todos veem quem está anexado — não
              há como assistir sem aparecer na lista.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <CoopTerminal
              session={coop}
              meID={user?.id ?? ""}
              onClose={() => {
                api.closeSession(coop.id).catch(() => {});
                setCoop(null);
              }}
            />
          </CardContent>
        </Card>
      )}

      {terminalNode && !coop && (
        <Card>
          <CardHeader className="flex-row items-center justify-between">
            <CardTitle className="text-sm">Terminal</CardTitle>
            <Button variant="ghost" size="sm" onClick={() => setTerminalNode(null)}>
              Fechar
            </Button>
          </CardHeader>
          <CardContent>
            <ContainerTerminal slug={slug} node={terminalNode} />
          </CardContent>
        </Card>
      )}

      <Exposures slug={slug} topology={top} />

      <Captures slug={slug} topology={top} />

      <div className="grid gap-4 md:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="text-sm">Hosts</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            {(top.nodes ?? []).map((n, i) => (
              <div key={n.name} className="flex flex-col gap-1">
                {i > 0 && <Separator className="mb-2" />}
                <div className="flex items-center gap-2">
                  <span className="font-medium text-sm">{n.name}</span>
                  <Badge variant={n.state === "running" ? "success" : "destructive"}>
                    {n.state}
                  </Badge>
                  <div className="ml-auto flex items-center gap-2">
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={n.state !== "running"}
                      onClick={() => {
                        setCoop(null);
                        setTerminalNode(n.name);
                      }}
                    >
                      <TerminalIcon /> Terminal
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={n.state !== "running"}
                      title="Abre um terminal que outra pessoa pode acompanhar"
                      onClick={() => {
                        setTerminalNode(null);
                        api
                          .shareTerminal(slug, n.name)
                          .then(setCoop)
                          .catch((e) => setError(e instanceof Error ? e.message : "falhou"));
                      }}
                    >
                      <Users /> Compartilhar
                    </Button>
                  </div>
                </div>
                <div className="font-mono text-xs text-muted-foreground">{n.image}</div>
                <div className="font-mono text-xs text-muted-foreground">
                  {(n.networks ?? []).map((nn) => `${nn.name}: ${nn.ipv4}`).join("  ·  ") ||
                    "sem rede"}
                </div>
                <div className="font-mono text-xs text-muted-foreground">
                  ssh -p {cfg.ssh_port} {slug}-{n.name}@{cfg.ssh_host}
                </div>
              </div>
            ))}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-sm">Redes</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            {(top.networks ?? []).map((n, i) => (
              <div key={n.name} className="flex flex-col gap-1">
                {i > 0 && <Separator className="mb-2" />}
                <div className="flex items-center gap-2">
                  <span className="font-medium text-sm">{n.name}</span>
                  {n.internal ? (
                    <Badge variant="accent">isolada</Badge>
                  ) : (
                    <Badge variant="warning">com saída</Badge>
                  )}
                </div>
                {n.description && (
                  <p className="text-xs leading-relaxed text-muted-foreground">{n.description}</p>
                )}
                <div className="font-mono text-xs text-muted-foreground">
                  {n.subnet || "sem CIDR"} · {(n.members ?? []).join(", ") || "sem membros"}
                </div>
              </div>
            ))}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
