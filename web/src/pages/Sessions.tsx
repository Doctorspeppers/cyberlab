import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Eye, Users, RefreshCw, LogIn } from "lucide-react";
import { api, type SharedSession } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { CoopTerminal } from "@/components/CoopTerminal";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Badge, Input, Label, Separator, Spinner } from "@/components/ui/primitives";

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
  // O código acompanha a sessão aberta: quem entrou por convite precisa
  // reapresentá-lo ao anexar, já que não é dono nem instrutor.
  const [codigoAberto, setCodigoAberto] = useState<string | undefined>();
  const [codigo, setCodigo] = useState("");
  const [erro, setErro] = useState("");
  const [entrando, setEntrando] = useState(false);

  async function entrarPorCodigo(valor: string) {
    const limpo = valor.trim().toUpperCase();
    if (!limpo) return;

    setErro("");
    setEntrando(true);
    try {
      const s = await api.resolveSession(limpo);
      setAberta(s);
      setCodigoAberto(limpo);
      setCodigo("");
    } catch (e) {
      setErro(e instanceof Error ? e.message : "não foi possível entrar na sessão");
    } finally {
      setEntrando(false);
    }
  }

  // Link de convite: /sessoes?codigo=XXXX entra direto, sem o convidado
  // precisar digitar nada.
  useEffect(() => {
    const daURL = new URLSearchParams(location.search).get("codigo");
    if (daURL) {
      entrarPorCodigo(daURL);
      // Limpa a query para um recarregar não tentar reentrar num código que
      // pode já ter sido encerrado.
      history.replaceState(null, "", location.pathname);
    }
    // Roda uma vez, na chegada pelo link.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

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
              code={codigoAberto}
              onClose={() => {
                setAberta(null);
                setCodigoAberto(undefined);
              }}
            />
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle className="text-sm">Entrar com um código</CardTitle>
          <CardDescription>
            Quem compartilhou o terminal te passa um código de sete caracteres — ou um link que já
            traz o código pronto.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          <form
            className="flex flex-wrap items-end gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              entrarPorCodigo(codigo);
            }}
          >
            <div className="flex flex-col gap-2">
              <Label htmlFor="codigo">Código</Label>
              <Input
                id="codigo"
                className="w-44 font-mono uppercase tracking-widest"
                placeholder="A1B2C3D"
                value={codigo}
                onChange={(e) => setCodigo(e.target.value)}
              />
            </div>
            <Button type="submit" variant="accent" disabled={entrando || !codigo.trim()}>
              {entrando ? <Spinner /> : <LogIn />}
              Entrar
            </Button>
          </form>
          {erro && <Alert variant="destructive">{erro}</Alert>}
        </CardContent>
      </Card>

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
              <Button
                size="sm"
                variant="accent"
                onClick={() => {
                  setAberta(s);
                  setCodigoAberto(s.join_code);
                }}
              >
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
