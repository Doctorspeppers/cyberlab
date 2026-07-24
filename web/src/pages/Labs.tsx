import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Boxes, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { api, type Lab } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Badge, Spinner } from "@/components/ui/primitives";

function statusBadge(status: Lab["status"]) {
  switch (status) {
    case "running":
      return <Badge variant="success">no ar</Badge>;
    case "provisioning":
      return <Badge variant="accent">subindo</Badge>;
    case "destroying":
      return <Badge variant="warning">removendo</Badge>;
    case "failed":
      return <Badge variant="destructive">com falha</Badge>;
    default:
      return <Badge>parado</Badge>;
  }
}

export function LabsPage() {
  const { user } = useAuth();
  const qc = useQueryClient();
  const [error, setError] = useState("");

  const labs = useQuery({ queryKey: ["labs"], queryFn: api.listLabs, refetchInterval: 10_000 });
  const templates = useQuery({ queryKey: ["templates"], queryFn: api.listTemplates });

  const create = useMutation({
    mutationFn: (template: string) => api.createLab(template),
    onSuccess: () => {
      setError("");
      qc.invalidateQueries({ queryKey: ["labs"] });
    },
    onError: (e) => setError(e instanceof Error ? e.message : "não foi possível criar o lab"),
  });

  const destroy = useMutation({
    mutationFn: (slug: string) => api.deleteLab(slug),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["labs"] }),
    onError: (e) => setError(e instanceof Error ? e.message : "não foi possível destruir o lab"),
  });

  const mine = labs.data ?? [];
  const atQuota = user ? user.role === "student" && mine.length >= user.max_labs : false;

  return (
    <div className="flex flex-col gap-8">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Laboratórios</h1>
          <p className="text-sm text-muted-foreground">
            {user?.role === "instructor"
              ? "Todos os labs da turma."
              : `Seus labs — até ${user?.max_labs ?? 0} ao mesmo tempo.`}
          </p>
        </div>
      </header>

      {error && <Alert variant="destructive">{error}</Alert>}

      {atQuota && (
        <Alert variant="warning">
          Você atingiu sua quota de {user?.max_labs} labs. Destrua um antes de criar outro.
        </Alert>
      )}

      <section className="flex flex-col gap-3">
        <h2 className="text-sm font-medium text-muted-foreground">Subir um cenário</h2>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {templates.data?.map((t) => (
            <Card key={t.name} className="flex flex-col">
              <CardHeader className="flex-1">
                <CardTitle className="text-base">{t.name}</CardTitle>
                <CardDescription>{t.description}</CardDescription>
              </CardHeader>
              <CardContent className="flex flex-wrap items-center gap-2">
                <Badge>{t.nodes.length} nós</Badge>
                <Badge>{t.networks.length} redes</Badge>
                <Badge>expira em {t.ttl_hours}h</Badge>
                <Button
                  size="sm"
                  variant="accent"
                  className="ml-auto"
                  disabled={create.isPending || atQuota}
                  onClick={() => create.mutate(t.name)}
                >
                  {create.isPending && create.variables === t.name ? <Spinner /> : <Plus />}
                  Subir
                </Button>
              </CardContent>
            </Card>
          ))}
        </div>
      </section>

      <section className="flex flex-col gap-3">
        <h2 className="text-sm font-medium text-muted-foreground">Ativos</h2>

        {labs.isLoading && <Spinner />}

        {!labs.isLoading && mine.length === 0 && (
          <Card>
            <CardContent className="flex flex-col items-center gap-2 py-10 text-center">
              <Boxes className="size-8 text-muted-foreground" />
              <p className="text-sm text-muted-foreground">
                Nenhum lab no ar. Escolha um cenário acima para começar.
              </p>
            </CardContent>
          </Card>
        )}

        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {mine.map((l) => (
            <Card key={l.id}>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <CardTitle className="font-mono text-base">{l.slug}</CardTitle>
                  {statusBadge(l.status)}
                </div>
                <CardDescription>
                  {l.template}
                  {l.owner_email && user?.role === "instructor" ? ` · ${l.owner_email}` : ""}
                </CardDescription>
              </CardHeader>
              <CardContent className="flex items-center gap-2">
                <Button asChild size="sm" variant="outline">
                  <Link to="/labs/$slug" params={{ slug: l.slug }}>
                    Abrir
                  </Link>
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  className="ml-auto text-destructive"
                  disabled={destroy.isPending}
                  onClick={() => {
                    if (confirm(`Destruir o lab ${l.slug}? Tudo que estiver dentro se perde.`)) {
                      destroy.mutate(l.slug);
                    }
                  }}
                >
                  <Trash2 />
                  Destruir
                </Button>
              </CardContent>
            </Card>
          ))}
        </div>
      </section>
    </div>
  );
}
