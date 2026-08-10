import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { FileCode, Plus } from "lucide-react";
import { api } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Badge, Input, Label, Spinner, Textarea } from "@/components/ui/primitives";

const estadoVariant = {
  rascunho: "default",
  publicado: "success",
  arquivado: "warning",
} as const;

const estadoLabel = {
  rascunho: "rascunho",
  publicado: "publicado",
  arquivado: "arquivado",
} as const;

const templateInicial = `name: novo-cenario
description: descreva o cenário aqui
version: 1

networks:
  - name: rede
    subnet: 10.90.0.0/24
    internal: true

nodes:
  - name: host
    image: alpine:3.22
    networks: [rede]

ttl_hours: 8
`;

export function ScenariosPage() {
  const qc = useQueryClient();
  const [error, setError] = useState("");
  const [creating, setCreating] = useState(false);
  const [slug, setSlug] = useState("");
  const [nome, setNome] = useState("");
  const [descricao, setDescricao] = useState("");

  const scenarios = useQuery({ queryKey: ["scenarios"], queryFn: api.listScenarios });

  const create = useMutation({
    mutationFn: () => api.createScenario(slug, nome, descricao, templateInicial),
    onSuccess: (sc) => {
      setError("");
      setCreating(false);
      setSlug("");
      setNome("");
      setDescricao("");
      qc.invalidateQueries({ queryKey: ["scenarios"] });
      window.location.assign(`/cenarios/${sc.id}`);
    },
    onError: (e) => setError(e instanceof Error ? e.message : "não foi possível criar o cenário"),
  });

  return (
    <div className="flex flex-col gap-8">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Cenários</h1>
          <p className="text-sm text-muted-foreground">
            Crie, edite, teste e publique cenários direto pelo painel — sem tocar no servidor.
          </p>
        </div>
        <Button variant="accent" onClick={() => setCreating((v) => !v)}>
          <Plus /> Novo cenário
        </Button>
      </header>

      {error && <Alert variant="destructive">{error}</Alert>}

      {creating && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Novo cenário</CardTitle>
            <CardDescription>Começa com um template mínimo — edite depois de criado.</CardDescription>
          </CardHeader>
          <CardContent>
            <form
              className="flex flex-col gap-3"
              onSubmit={(e) => {
                e.preventDefault();
                create.mutate();
              }}
            >
              <div className="grid gap-3 sm:grid-cols-2">
                <div className="flex flex-col gap-2">
                  <Label htmlFor="slug">Slug</Label>
                  <Input
                    id="slug"
                    required
                    placeholder="minha-aula"
                    value={slug}
                    onChange={(e) => setSlug(e.target.value)}
                  />
                </div>
                <div className="flex flex-col gap-2">
                  <Label htmlFor="nome">Nome</Label>
                  <Input id="nome" required value={nome} onChange={(e) => setNome(e.target.value)} />
                </div>
              </div>
              <div className="flex flex-col gap-2">
                <Label htmlFor="descricao">Descrição</Label>
                <Textarea id="descricao" rows={2} value={descricao} onChange={(e) => setDescricao(e.target.value)} />
              </div>
              <Button type="submit" className="self-start" disabled={create.isPending}>
                {create.isPending && <Spinner />}
                Criar rascunho
              </Button>
            </form>
          </CardContent>
        </Card>
      )}

      {scenarios.isLoading && <Spinner />}

      {!scenarios.isLoading && scenarios.data?.length === 0 && (
        <Card>
          <CardContent className="flex flex-col items-center gap-2 py-10 text-center">
            <FileCode className="size-8 text-muted-foreground" />
            <p className="text-sm text-muted-foreground">Nenhum cenário autorado ainda.</p>
          </CardContent>
        </Card>
      )}

      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {scenarios.data?.map((sc) => (
          <Link key={sc.id} to="/cenarios/$id" params={{ id: sc.id }}>
            <Card className="flex h-full flex-col transition-colors hover:bg-muted/40">
              <CardHeader className="flex-1">
                <div className="flex items-center gap-2">
                  <CardTitle className="text-base">{sc.nome}</CardTitle>
                  <Badge variant={estadoVariant[sc.estado]}>{estadoLabel[sc.estado]}</Badge>
                </div>
                <CardDescription>{sc.descricao || sc.slug}</CardDescription>
              </CardHeader>
              <CardContent className="flex flex-wrap items-center gap-2">
                <Badge>versão {sc.versao_atual}</Badge>
                {sc.catalogo_erro && <Badge variant="destructive">erro no catálogo</Badge>}
              </CardContent>
            </Card>
          </Link>
        ))}
      </div>
    </div>
  );
}
