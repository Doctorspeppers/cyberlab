import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, ExternalLink, Globe, Plus, Trash2 } from "lucide-react";
import { api, type ExposeMode, type Topology } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Badge, Input, Label, Separator, Spinner } from "@/components/ui/primitives";

const MODE_HELP: Record<ExposeMode, string> = {
  sidecar:
    "Sobe um proxy na frente. Instantâneo e não derruba o container — mas o alvo vê o tráfego com o IP do proxy.",
  native:
    "Recria o container com o binding real. O alvo vê o IP de origem verdadeiro, ao custo de perder o que estava em memória.",
  http: "Roteado pelo Traefik num subdomínio próprio, com TLS. Não consome porta do host.",
};

export function Exposures({ slug, topology }: { slug: string; topology: Topology }) {
  const qc = useQueryClient();
  const [error, setError] = useState("");
  const [node, setNode] = useState(topology.nodes?.[0]?.name ?? "");
  const [port, setPort] = useState("");
  const [mode, setMode] = useState<ExposeMode>("sidecar");
  const [subdomain, setSubdomain] = useState("");

  const list = useQuery({
    queryKey: ["exposures", slug],
    queryFn: () => api.listExposures(slug),
  });

  const create = useMutation({
    mutationFn: () =>
      api.createExposure(slug, node, Number(port), mode, mode === "http" ? subdomain : undefined),
    onSuccess: () => {
      setError("");
      setPort("");
      setSubdomain("");
      qc.invalidateQueries({ queryKey: ["exposures", slug] });
      qc.invalidateQueries({ queryKey: ["lab", slug] });
    },
    onError: (e) => setError(e instanceof Error ? e.message : "não foi possível expor a porta"),
  });

  const remove = useMutation({
    mutationFn: (id: string) => api.deleteExposure(slug, id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["exposures", slug] });
      qc.invalidateQueries({ queryKey: ["lab", slug] });
    },
    onError: (e) => setError(e instanceof Error ? e.message : "não foi possível remover"),
  });

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-sm">
          <Globe className="size-4" /> Portas publicadas
        </CardTitle>
        <CardDescription>
          Torne um serviço do lab alcançável de fora — para o navegador, ou para outra ferramenta.
        </CardDescription>
      </CardHeader>

      <CardContent className="flex flex-col gap-5">
        {error && <Alert variant="destructive">{error}</Alert>}

        {list.isLoading && <Spinner />}

        {list.data?.length === 0 && (
          <p className="text-sm text-muted-foreground">Nada publicado ainda.</p>
        )}

        {list.data?.map((e, i) => (
          <div key={e.id} className="flex flex-col gap-2">
            {i > 0 && <Separator />}
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-mono text-sm">
                {e.node}:{e.port}
              </span>
              <Badge variant={e.mode === "http" ? "accent" : "default"}>{e.mode}</Badge>

              <code className="ml-auto truncate font-mono text-xs text-muted-foreground">
                {e.address}
              </code>

              <Button
                variant="ghost"
                size="icon"
                aria-label="copiar endereço"
                onClick={() => navigator.clipboard.writeText(e.address)}
              >
                <Copy />
              </Button>
              {e.mode === "http" && (
                <Button variant="ghost" size="icon" asChild aria-label="abrir">
                  <a href={e.address} target="_blank" rel="noreferrer">
                    <ExternalLink />
                  </a>
                </Button>
              )}
              <Button
                variant="ghost"
                size="icon"
                className="text-destructive"
                aria-label="remover"
                disabled={remove.isPending}
                onClick={() => remove.mutate(e.id)}
              >
                <Trash2 />
              </Button>
            </div>
          </div>
        ))}

        <Separator />

        <form
          className="flex flex-col gap-3"
          onSubmit={(ev) => {
            ev.preventDefault();
            create.mutate();
          }}
        >
          <div className="flex flex-wrap items-end gap-3">
            <div className="flex flex-col gap-2">
              <Label htmlFor="exp-node">Nó</Label>
              <select
                id="exp-node"
                className="h-9 rounded-md border border-input bg-background px-3 text-sm"
                value={node}
                onChange={(e) => setNode(e.target.value)}
              >
                {(topology.nodes ?? []).map((n) => (
                  <option key={n.name} value={n.name}>
                    {n.name}
                  </option>
                ))}
              </select>
            </div>

            <div className="flex w-24 flex-col gap-2">
              <Label htmlFor="exp-port">Porta</Label>
              <Input
                id="exp-port"
                type="number"
                min={1}
                max={65535}
                required
                value={port}
                onChange={(e) => setPort(e.target.value)}
              />
            </div>

            <div className="flex flex-col gap-2">
              <Label htmlFor="exp-mode">Modo</Label>
              <select
                id="exp-mode"
                className="h-9 rounded-md border border-input bg-background px-3 text-sm"
                value={mode}
                onChange={(e) => setMode(e.target.value as ExposeMode)}
              >
                <option value="sidecar">proxy</option>
                <option value="native">binding nativo</option>
                <option value="http">HTTP com TLS</option>
              </select>
            </div>

            {mode === "http" && (
              <div className="flex flex-col gap-2">
                <Label htmlFor="exp-sub">Subdomínio</Label>
                <Input
                  id="exp-sub"
                  placeholder={node}
                  value={subdomain}
                  onChange={(e) => setSubdomain(e.target.value)}
                />
              </div>
            )}

            <Button type="submit" variant="accent" disabled={create.isPending}>
              {create.isPending ? <Spinner /> : <Plus />}
              Publicar
            </Button>
          </div>

          <p className="text-xs text-muted-foreground">{MODE_HELP[mode]}</p>
        </form>
      </CardContent>
    </Card>
  );
}
