import { useCallback, useEffect, useMemo, useState } from "react";
import {
  ReactFlow,
  Background,
  BaseEdge,
  Controls,
  Handle,
  Panel,
  Position,
  getBezierPath,
  type Edge,
  type EdgeProps,
  type Node,
  type Connection,
  type NodeProps,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { Server, Network, Lock, Globe, Unplug, X } from "lucide-react";
import type { Topology } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

/* Nós customizados ------------------------------------------------------- */

type HostData = { label: string; image: string; state: string; ips: string[] };
type NetData = { label: string; subnet: string; internal: boolean; description: string };

function HostNode({ data, selected }: NodeProps & { data: HostData }) {
  const running = data.state === "running";
  return (
    <div
      className={cn(
        "w-48 rounded-lg border bg-card px-3 py-2 shadow-sm",
        running ? "border-border" : "border-destructive/50",
        selected && "ring-2 ring-ring",
      )}
    >
      <Handle type="source" position={Position.Top} />
      <div className="flex items-center gap-2">
        <Server className={cn("size-4 shrink-0", running ? "text-accent" : "text-destructive")} />
        <span className="truncate font-medium text-sm">{data.label}</span>
        <span
          className={cn(
            "ml-auto size-2 shrink-0 rounded-full",
            running ? "bg-success" : "bg-destructive",
          )}
          title={data.state}
        />
      </div>
      <div className="mt-1 truncate font-mono text-[11px] text-muted-foreground">{data.image}</div>
      {data.ips.length > 0 && (
        <div className="mt-1 truncate font-mono text-[11px] text-muted-foreground">
          {data.ips.join(" · ")}
        </div>
      )}
    </div>
  );
}

function NetworkNode({ data, selected }: NodeProps & { data: NetData }) {
  return (
    <div
      className={cn(
        "w-48 rounded-lg border border-accent/40 bg-accent-soft px-3 py-2 shadow-sm",
        selected && "ring-2 ring-ring",
      )}
      // O texto completo no title resolve o caso comum sem gastar espaço no
      // diagrama, que já é o elemento mais denso da tela.
      title={data.description}
    >
      <Handle type="target" position={Position.Bottom} />
      <div className="flex items-center gap-2">
        <Network className="size-4 shrink-0 text-accent" />
        <span className="truncate text-sm font-medium text-accent">{data.label}</span>
        {data.internal ? (
          <Lock className="ml-auto size-3.5 shrink-0 text-accent" aria-label="isolada" />
        ) : (
          <Globe
            className="ml-auto size-3.5 shrink-0 text-warning"
            aria-label="com saída para a internet"
          />
        )}
      </div>
      <div className="mt-1 font-mono text-[11px] text-accent/80">{data.subnet || "sem CIDR"}</div>
    </div>
  );
}

const nodeTypes = { host: HostNode, network: NetworkNode };

/* Aresta ------------------------------------------------------------------ */

type EdgeData = { ipv4: string };

/**
 * Liga host a rede, mostrando o IP e destacando quando selecionada.
 *
 * A ação de desconectar não vive aqui: com vários nós, um botão por linha
 * empilha rótulos sobrepostos e polui justamente o diagrama que a aula usa
 * para explicar a rede. Selecionar mostra uma única ação no canto.
 */
function LabEdge({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourcePosition,
  targetPosition,
  selected,
  data,
}: EdgeProps & { data?: EdgeData }) {
  const [path, labelX, labelY] = getBezierPath({
    sourceX,
    sourceY,
    sourcePosition,
    targetX,
    targetY,
    targetPosition,
  });

  return (
    <>
      <BaseEdge
        id={id}
        path={path}
        style={{
          stroke: selected ? "var(--color-accent)" : "var(--color-muted-foreground)",
          strokeWidth: selected ? 2.5 : 1.5,
        }}
      />
      {/* Faixa invisível e larga sobre a linha: acertar 1,5 px com o mouse é
          frustrante, ainda mais no meio de uma demonstração. */}
      <path d={path} fill="none" strokeWidth={20} stroke="transparent" className="cursor-pointer" />
      {data?.ipv4 && (
        <text
          x={labelX}
          y={labelY}
          className="pointer-events-none fill-muted-foreground font-mono"
          style={{ fontSize: 10 }}
          textAnchor="middle"
          dominantBaseline="middle"
        >
          {data.ipv4}
        </text>
      )}
    </>
  );
}

const edgeTypes = { lab: LabEdge };

/* Grafo ------------------------------------------------------------------ */

interface Props {
  topology: Topology;
  onConnectNode: (node: string, network: string) => void;
  onDisconnectNode: (node: string, network: string) => void;
  readOnly?: boolean;
}

// Largura do cartão mais folga. Menos que isto e os nós se encostam.
const COL = 224;
const ROW = 260;

/**
 * Desenha o lab como duas fileiras: redes em cima, hosts embaixo.
 *
 * Os hosts são ordenados pela primeira rede a que pertencem, o que reduz o
 * cruzamento de linhas sem precisar de um algoritmo de layout. As fileiras são
 * centradas entre si para o diagrama não ficar torto quando há mais hosts que
 * redes, que é o caso comum.
 */
export function TopologyGraph({ topology, onConnectNode, onDisconnectNode, readOnly }: Props) {
  // O React Flow estiliza os controles para tema claro por padrão; sem
  // informar o modo, no escuro os ícones somem no fundo.
  const colorMode = useColorMode();
  const [selected, setSelected] = useState<string | null>(null);

  const { nodes, edges } = useMemo(() => {
    const nets = topology.networks ?? [];
    const hosts = topology.nodes ?? [];
    const netIndex = new Map(nets.map((n, i) => [n.name, i]));

    const ordered = [...hosts].sort((a, b) => {
      const ai = netIndex.get(a.networks?.[0]?.name ?? "") ?? 99;
      const bi = netIndex.get(b.networks?.[0]?.name ?? "") ?? 99;
      return ai - bi || a.name.localeCompare(b.name);
    });

    // Centra a fileira menor em relação à maior.
    const width = Math.max(nets.length, ordered.length, 1);
    const netOffset = ((width - nets.length) * COL) / 2;
    const hostOffset = ((width - ordered.length) * COL) / 2;

    const netNodes: Node[] = nets.map((n, i) => ({
      id: `net:${n.name}`,
      type: "network",
      position: { x: netOffset + i * COL, y: 0 },
      data: {
        label: n.name,
        subnet: n.subnet,
        internal: n.internal,
        description: n.description ?? "",
      },
    }));

    const hostNodes: Node[] = ordered.map((n, i) => ({
      id: `host:${n.name}`,
      type: "host",
      position: { x: hostOffset + i * COL, y: ROW },
      data: {
        label: n.name,
        image: n.image,
        state: n.state,
        ips: (n.networks ?? []).map((nn) => nn.ipv4).filter(Boolean),
      },
    }));

    const links: Edge[] = [];
    for (const host of hosts) {
      for (const net of host.networks ?? []) {
        links.push({
          id: `${host.name}->${net.name}`,
          type: "lab",
          source: `host:${host.name}`,
          target: `net:${net.name}`,
          deletable: !readOnly,
          data: { ipv4: net.ipv4 },
        });
      }
    }

    return { nodes: [...netNodes, ...hostNodes], edges: links };
  }, [topology, readOnly]);

  // Arrastar de um host até uma rede é o gesto que a aula usa para demonstrar
  // segmentação e pivoting.
  const handleConnect = useCallback(
    (c: Connection) => {
      if (readOnly) return;
      const host = c.source?.startsWith("host:") ? c.source.slice(5) : null;
      const net = c.target?.startsWith("net:") ? c.target.slice(4) : null;
      if (host && net) onConnectNode(host, net);
    },
    [onConnectNode, readOnly],
  );

  const disconnect = useCallback(
    (edgeId: string) => {
      const [host, net] = edgeId.split("->");
      if (host && net) onDisconnectNode(host, net);
      setSelected(null);
    },
    [onDisconnectNode],
  );

  const shown = edges.map((e) => ({ ...e, selected: e.id === selected }));
  const [selHost, selNet] = (selected ?? "").split("->");

  return (
    <div className="h-[540px] w-full overflow-hidden rounded-lg border border-border bg-card">
      <ReactFlow
        nodes={nodes}
        edges={shown}
        nodeTypes={nodeTypes}
        edgeTypes={edgeTypes}
        colorMode={colorMode}
        onConnect={handleConnect}
        onEdgeClick={(_, edge) => setSelected(edge.id)}
        onNodeClick={(_, node) => {
          // Clicar numa rede seleciona a primeira conexão dela, para ver de
          // onde vem o tráfego sem caçar linha por linha.
          if (node.id.startsWith("net:")) {
            const net = node.id.slice(4);
            setSelected(edges.find((e) => e.id.endsWith(`->${net}`))?.id ?? null);
          } else {
            setSelected(null);
          }
        }}
        onPaneClick={() => setSelected(null)}
        onEdgesDelete={(removed) => removed.forEach((e) => disconnect(e.id))}
        fitView
        fitViewOptions={{ padding: 0.25 }}
        proOptions={{ hideAttribution: true }}
        nodesConnectable={!readOnly}
        elementsSelectable
      >
        <Background gap={16} size={1} color="var(--color-border)" />
        <Controls showInteractive={false} />

        {selected && !readOnly && (
          <Panel position="top-right">
            <div className="flex items-center gap-3 rounded-lg border border-border bg-card px-3 py-2 shadow-md">
              <span className="text-sm">
                <span className="font-medium">{selHost}</span>
                <span className="mx-1.5 text-muted-foreground">na rede</span>
                <span className="font-medium">{selNet}</span>
              </span>
              <Button size="sm" variant="destructive" onClick={() => disconnect(selected)}>
                <Unplug /> Desconectar
              </Button>
              <Button
                size="icon"
                variant="ghost"
                aria-label="fechar"
                onClick={() => setSelected(null)}
              >
                <X />
              </Button>
            </div>
          </Panel>
        )}
      </ReactFlow>
    </div>
  );
}

/** Acompanha a preferência de tema do sistema, para o grafo seguir a página. */
function useColorMode(): "light" | "dark" {
  const [dark, setDark] = useState(
    () => typeof matchMedia === "function" && matchMedia("(prefers-color-scheme: dark)").matches,
  );

  useEffect(() => {
    const mq = matchMedia("(prefers-color-scheme: dark)");
    const onChange = (e: MediaQueryListEvent) => setDark(e.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

  return dark ? "dark" : "light";
}
