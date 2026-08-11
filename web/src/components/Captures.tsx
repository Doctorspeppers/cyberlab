import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, Radio, Square, Waypoints } from "lucide-react";
import { api, type Topology } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Badge, Label, Separator, Spinner } from "@/components/ui/primitives";

export function Captures({ slug, topology }: { slug: string; topology: Topology }) {
  const qc = useQueryClient();
  const [error, setError] = useState("");
  const [node, setNode] = useState(topology.nodes?.[0]?.name ?? "");
  const [flowsOf, setFlowsOf] = useState<string | null>(null);

  const list = useQuery({
    queryKey: ["captures", slug],
    queryFn: () => api.listCaptures(slug),
    // Uma captura rodando some sozinha (teto de 10min); acompanhar de perto
    // evita o botão "parar" continuar visível numa que já encerrou.
    refetchInterval: 10_000,
  });

  const flows = useQuery({
    queryKey: ["capture-flows", slug, flowsOf],
    queryFn: () => api.captureFlows(slug, flowsOf as string),
    enabled: flowsOf !== null,
  });

  const start = useMutation({
    mutationFn: () => api.createCapture(slug, node),
    onSuccess: () => {
      setError("");
      qc.invalidateQueries({ queryKey: ["captures", slug] });
    },
    onError: (e) => setError(e instanceof Error ? e.message : "não foi possível iniciar a captura"),
  });

  const stop = useMutation({
    mutationFn: (id: string) => api.stopCapture(slug, id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["captures", slug] }),
    onError: (e) => setError(e instanceof Error ? e.message : "não foi possível parar a captura"),
  });

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-sm">
          <Radio className="size-4" /> Captura de tráfego
        </CardTitle>
        <CardDescription>
          Captura o que um nó vê na rede — trava sozinha depois de 10 minutos.
        </CardDescription>
      </CardHeader>

      <CardContent className="flex flex-col gap-5">
        {error && <Alert variant="destructive">{error}</Alert>}

        {list.isLoading && <Spinner />}

        {list.data?.length === 0 && (
          <p className="text-sm text-muted-foreground">Nenhuma captura ainda.</p>
        )}

        {list.data?.map((c, i) => (
          <div key={c.id} className="flex flex-col gap-2">
            {i > 0 && <Separator />}
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-mono text-sm">{c.node}</span>
              <Badge variant={c.running ? "accent" : "default"}>
                {c.running ? "capturando" : "parada"}
              </Badge>

              <div className="ml-auto flex items-center gap-1">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="ver fluxos"
                  onClick={() => setFlowsOf(flowsOf === c.id ? null : c.id)}
                >
                  <Waypoints />
                </Button>
                <Button variant="ghost" size="icon" asChild aria-label="baixar pcap">
                  <a href={api.captureDownloadUrl(slug, c.id)} download>
                    <Download />
                  </a>
                </Button>
                {c.running && (
                  <Button
                    variant="ghost"
                    size="icon"
                    className="text-destructive"
                    aria-label="parar"
                    disabled={stop.isPending}
                    onClick={() => stop.mutate(c.id)}
                  >
                    <Square />
                  </Button>
                )}
              </div>
            </div>

            {flowsOf === c.id && (
              <div className="overflow-x-auto rounded-md border border-border">
                {flows.isLoading && <Spinner className="m-3" />}
                {flows.data?.length === 0 && (
                  <p className="p-3 text-xs text-muted-foreground">
                    Nenhum fluxo — capture algum tráfego antes de olhar aqui.
                  </p>
                )}
                {flows.data && flows.data.length > 0 && (
                  <table className="w-full text-xs">
                    <thead className="bg-muted/60 text-muted-foreground">
                      <tr>
                        <th className="p-2 text-left">Origem</th>
                        <th className="p-2 text-left">Destino</th>
                        <th className="p-2 text-left">Protocolo</th>
                        <th className="p-2 text-right">Pacotes</th>
                        <th className="p-2 text-right">Bytes</th>
                      </tr>
                    </thead>
                    <tbody>
                      {flows.data.map((f, idx) => (
                        <tr key={idx} className="border-t border-border font-mono">
                          <td className="p-2">
                            {f.src_ip}
                            {f.src_port ? `:${f.src_port}` : ""}
                          </td>
                          <td className="p-2">
                            {f.dst_ip}
                            {f.dst_port ? `:${f.dst_port}` : ""}
                          </td>
                          <td className="p-2">{f.protocol}</td>
                          <td className="p-2 text-right">{f.packets}</td>
                          <td className="p-2 text-right">{f.bytes}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
            )}
          </div>
        ))}

        <Separator />

        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            start.mutate();
          }}
        >
          <div className="flex flex-col gap-2">
            <Label htmlFor="cap-node">Nó</Label>
            <select
              id="cap-node"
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

          <Button type="submit" variant="accent" disabled={start.isPending}>
            {start.isPending ? <Spinner /> : <Radio />}
            Capturar
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
