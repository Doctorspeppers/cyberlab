import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Eye, Users, RefreshCw } from "lucide-react";
import { api, type SharedSession } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { CoopTerminal } from "@/components/CoopTerminal";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge, Separator, Spinner } from "@/components/ui/primitives";

/**
 * Terminais que estão sendo compartilhados agora.
 *
 * Para o instrutor, é o painel da aula: quem está mexendo em quê, e um clique
 * para acompanhar. Só aparece o que alguém decidiu compartilhar — a lista não é
 * um espelho de tudo que a turma faz.
 */
export function SessionsPage() {
  const { user } = useAuth();
  const [aberta, setAberta] = useState<SharedSession | null>(null);

  const sessions = useQuery({
    queryKey: ["sessions"],
    queryFn: api.listSessions,
    // Sessão abre e fecha durante a aula; recarregar de perto mantém a lista
    // útil sem exigir que o professor aperte atualizar.
    refetchInterval: 5_000,
  });

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Terminais compartilhados</h1>
          <p className="text-sm text-muted-foreground">
            {user?.role === "instructor"
              ? "O que a turma está compartilhando neste momento."
              : "Os terminais que você compartilhou ou foi convidado a acompanhar."}
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={() => sessions.refetch()}
          disabled={sessions.isFetching}
        >
          {sessions.isFetching ? <Spinner /> : <RefreshCw />}
          Atualizar
        </Button>
      </header>

      {aberta && (
        <Card>
          <CardHeader>
            <CardTitle className="text-sm">
              Acompanhando {aberta.slug}-{aberta.node}
            </CardTitle>
            <CardDescription>
              Você entra assistindo. Para digitar, assuma o teclado — todos os participantes são
              avisados quando ele troca de mão.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <CoopTerminal
              session={aberta}
              meID={user?.id ?? ""}
              onClose={() => setAberta(null)}
            />
          </CardContent>
        </Card>
      )}

      {sessions.isLoading && <Spinner />}

      {sessions.data?.length === 0 && (
        <Card>
          <CardContent className="flex flex-col items-center gap-2 py-10 text-center">
            <Users className="size-8 text-muted-foreground" />
            <p className="text-sm text-muted-foreground">
              Nenhum terminal compartilhado agora.
            </p>
            <p className="max-w-md text-xs text-muted-foreground">
              Na página de um lab, o botão <strong>Compartilhar</strong> ao lado de cada host abre
              um terminal que outra pessoa pode acompanhar.
            </p>
          </CardContent>
        </Card>
      )}

      <div className="grid gap-3 sm:grid-cols-2">
        {sessions.data?.map((s) => (
          <Card key={s.id}>
            <CardHeader>
              <div className="flex items-center gap-2">
                <CardTitle className="font-mono text-base">
                  {s.slug}-{s.node}
                </CardTitle>
                {s.owner_id === user?.id && <Badge variant="accent">seu</Badge>}
              </div>
              <CardDescription>
                {(s.participants ?? []).length === 0
                  ? "ninguém anexado"
                  : (s.participants ?? [])
                      .map((p) => `${p.name}${p.role === "driver" ? " (digitando)" : ""}`)
                      .join(" · ")}
              </CardDescription>
            </CardHeader>
            <CardContent className="flex items-center gap-2">
              <Button size="sm" variant="accent" onClick={() => setAberta(s)}>
                <Eye /> Acompanhar
              </Button>
              <Separator className="mx-1 hidden h-4 w-px sm:block" />
              <span className="text-xs text-muted-foreground">
                código <code className="font-mono">{s.join_code}</code>
              </span>
              {(s.owner_id === user?.id || user?.role === "instructor") && (
                <Button
                  size="sm"
                  variant="ghost"
                  className="ml-auto text-destructive"
                  onClick={() => {
                    api.closeSession(s.id).then(() => {
                      if (aberta?.id === s.id) setAberta(null);
                      sessions.refetch();
                    });
                  }}
                >
                  Encerrar
                </Button>
              )}
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  );
}
