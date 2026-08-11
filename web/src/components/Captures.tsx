import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, Radio, Square, Waypoints } from "lucide-react";
import { api, type Flow, type Topology } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Badge, Label, Separator, Spinner } from "@/components/ui/primitives";

type FlowKey = Pick<Flow, "src_ip" | "dst_ip" | "src_port" | "dst_port" | "protocol">;

function sameFlow(a: FlowKey, b: FlowKey) {
  return (
    a.src_ip === b.src_ip &&
    a.dst_ip === b.dst_ip &&
    a.src_port === b.src_port &&
    a.dst_port === b.dst_port &&
    a.protocol === b.protocol
  );
}

export function Captures({ slug, topology }: { slug: string; topology: Topology }) {
  const qc = useQueryClient();
  const [error, setError] = useState("");
  const [node, setNode] = useState(topology.nodes?.[0]?.name ?? "");
  const [flowsOf, setFlowsOf] = useState<string | null>(null);
  const [selectedFlow, setSelectedFlow] = useState<Flow | null>(null);
  const [selectedPacket, setSelectedPacket] = useState<number | null>(null);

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

  // Uma busca só por captura — clicar em fluxos diferentes da mesma captura
  // reusa o mesmo resultado, só filtrando no cliente.
  const packets = useQuery({
    queryKey: ["capture-packets", slug, flowsOf],
    queryFn: () => api.capturePackets(slug, flowsOf as string),
    enabled: flowsOf !== null && selectedFlow !== null,
  });

  const matchingPackets =
    packets.data?.packets.filter((p) => selectedFlow && sameFlow(selectedFlow, p)) ?? [];
  const selectedPacketData = matchingPackets.find((p) => p.index === selectedPacket) ?? null;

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

  function toggleFlows(id: string) {
    setFlowsOf(flowsOf === id ? null : id);
    setSelectedFlow(null);
    setSelectedPacket(null);
  }

  function toggleFlow(f: Flow) {
    setSelectedFlow(selectedFlow && sameFlow(selectedFlow, f) ? null : f);
    setSelectedPacket(null);
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-sm">
          <Radio className="size-4" /> Captura de tráfego
        </CardTitle>
        <CardDescription>
          Captura o que um nó vê na rede — trava sozinha depois de 10 minutos. Clique num fluxo
          pra ver os pacotes, e num pacote pra ver o hexdump.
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
                  onClick={() => toggleFlows(c.id)}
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
                        <tr
                          key={idx}
                          className={`cursor-pointer border-t border-border font-mono hover:bg-muted/40 ${
                            selectedFlow && sameFlow(selectedFlow, f) ? "bg-muted/60" : ""
                          }`}
                          onClick={() => toggleFlow(f)}
                        >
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

            {flowsOf === c.id && selectedFlow && (
              <div className="ml-4 flex flex-col gap-2 border-l-2 border-border pl-4">
                <p className="text-xs font-medium text-muted-foreground">
                  Pacotes de {selectedFlow.src_ip}
                  {selectedFlow.src_port ? `:${selectedFlow.src_port}` : ""} →{" "}
                  {selectedFlow.dst_ip}
                  {selectedFlow.dst_port ? `:${selectedFlow.dst_port}` : ""}
                </p>

                {packets.isLoading && <Spinner />}

                {packets.data?.truncated && (
                  <Alert variant="warning">
                    A captura tem mais de 2000 pacotes — mostrando só os primeiros. Pode faltar
                    pacote no fim da conversa.
                  </Alert>
                )}

                <div className="flex flex-col gap-1">
                  {matchingPackets.map((p) => (
                    <button
                      key={p.index}
                      type="button"
                      className={`rounded px-2 py-1 text-left font-mono text-xs hover:bg-muted/40 ${
                        selectedPacket === p.index ? "bg-muted/60" : ""
                      }`}
                      onClick={() => setSelectedPacket(selectedPacket === p.index ? null : p.index)}
                    >
                      #{p.index} · {p.length}B · {new Date(p.timestamp).toLocaleTimeString()}
                    </button>
                  ))}
                </div>

                {selectedPacketData && (
                  <div className="flex flex-col gap-3">
                    <div className="flex flex-col gap-1">
                      <Label className="text-xs text-muted-foreground">Camadas decodificadas</Label>
                      <pre className="overflow-x-auto rounded-md border border-border bg-muted/60 p-3 font-mono text-xs leading-relaxed whitespace-pre-wrap">
                        {selectedPacketData.details}
                      </pre>
                    </div>
                    <div className="flex flex-col gap-1">
                      <Label className="text-xs text-muted-foreground">Hexdump</Label>
                      <pre className="overflow-x-auto rounded-md border border-border bg-muted/60 p-3 font-mono text-xs leading-relaxed">
                        {selectedPacketData.hex}
                      </pre>
                    </div>
                  </div>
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
