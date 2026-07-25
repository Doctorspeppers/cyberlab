import { useCallback, useEffect, useMemo, useState } from "react";
import {
  ReactFlow,
  Background,
  BaseEdge,
  Controls,
  EdgeLabelRenderer,
  Handle,
  Position,
  getBezierPath,
  type Edge,
  type EdgeProps,
  type Node,
  type Connection,
  type NodeProps,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { Server, Network, Lock, Globe, X } from "lucide-react";
import type { Topology } from "@/lib/api";
import { cn } from "@/lib/utils";

/* Nós customizados ------------------------------------------------------- */

type HostData = { label: string; image: string; state: string; ips: string[] };
type NetData = { label: string; subnet: string; internal: boolean };

function HostNode({ data }: NodeProps & { data: HostData }) {
  const running = data.state === "running";
  return (
    <div
      className={cn(
        "min-w-44 rounded-lg border bg-card px-3 py-2 shadow-sm",
        running ? "border-border" : "border-destructive/50",
      )}
    >
      <Handle type="source" position={Position.Top} />
      <div className="flex items-center gap-2">
        <Server className={cn("size-4", running ? "text-accent" : "text-destructive")} />
        <span className="font-medium text-sm">{data.label}</span>
        <span
          className={cn(
            "ml-auto size-2 rounded-full",
            running ? "bg-success" : "bg-destructive",
          )}
          title={data.state}
        />
      </div>
      <div className="mt-1 truncate font-mono text-[11px] text-muted-foreground">{data.image}</div>
      {data.ips.length > 0 && (
        <div className="mt-1 font-mono text-[11px] text-muted-foreground">
          {data.ips.join(" · ")}
        </div>
      )}
    </div>
  );
}

function NetworkNode({ data }: NodeProps & { data: NetData }) {
  return (
    <div className="min-w-44 rounded-lg border border-accent/40 bg-accent-soft px-3 py-2 shadow-sm">
      <Handle type="target" position={Position.Bottom} />
      <div className="flex items-center gap-2">
        <Network className="size-4 text-accent" />
        <span className="text-sm font-medium text-accent">{data.label}</span>
        {data.internal ? (
          <Lock className="ml-auto size-3.5 text-accent" aria-label="isolada" />
        ) : (
          <Globe className="ml-auto size-3.5 text-warning" aria-label="com saída para a internet" />
        )}
      </div>
      <div className="mt-1 font-mono text-[11px] text-accent/80">{data.subnet || "sem CIDR"}</div>
    </div>
  );
}

const nodeTypes = { host: HostNode, network: NetworkNode };

/* Aresta com botão de desconectar ---------------------------------------- */

type EdgeData = {
  ipv4: string;
  onDisconnect?: () => void;
};

/**
 * Liga host a rede mostrando o IP e um botão de desconectar.
 *
 * O botão existe porque selecionar a linha e apertar Delete — o gesto padrão
 * do React Flow — não é descobrível nem funciona em quem opera o painel sem
 * teclado, projetando numa tela.
 */
function LabEdge({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourcePosition,
  targetPosition,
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

  const [host, net] = id.split("->");

  return (
    <>
      <BaseEdge id={id} path={path} />
      <EdgeLabelRenderer>
        <div
          className="nodrag nopan pointer-events-auto absolute flex items-center gap-1"
          style={{ transform: `translate(-50%, -50%) translate(${labelX}px, ${labelY}px)` }}
        >
          {data?.ipv4 && (
            <span className="rounded bg-background px-1 font-mono text-[10px] text-muted-foreground">
              {data.ipv4}
            </span>
          )}
          {data?.onDisconnect && (
            <button
              type="button"
              onClick={data.onDisconnect}
              title={`Desconectar ${host} da rede ${net}`}
              aria-label={`Desconectar ${host} da rede ${net}`}
              className="grid size-5 place-items-center rounded-full border border-border bg-card text-muted-foreground shadow-sm transition-colors hover:border-destructive hover:bg-destructive hover:text-destructive-foreground"
            >
              <X className="size-3" />
            </button>
          )}
        </div>
      </EdgeLabelRenderer>
    </>
  );
}

const edgeTypes = { lab: LabEdge };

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

/* Grafo ------------------------------------------------------------------ */

interface Props {
  topology: Topology;
  onConnectNode: (node: string, network: string) => void;
  onDisconnectNode: (node: string, network: string) => void;
  readOnly?: boolean;
}

/**
 * Desenha o lab como duas fileiras: redes em cima, hosts embaixo.
 *
 * Os hosts são ordenados pela primeira rede a que pertencem, o que reduz o
 * cruzamento de linhas sem precisar de um algoritmo de layout — em cenários
 * de aula, com poucos nós, isso já produz um diagrama legível.
 */
export function TopologyGraph({ topology, onConnectNode, onDisconnectNode, readOnly }: Props) {
  // O React Flow traz controles com estilo claro fixo. Sem informar o modo,
  // no tema escuro os ícones ficam escuros sobre fundo escuro — botões
  // aparentemente vazios.
  const colorMode = useColorMode();

  const { nodes, edges } = useMemo(() => {
    const netIndex = new Map(topology.networks.map((n, i) => [n.name, i]));

    const netNodes: Node[] = topology.networks.map((n, i) => ({
      id: `net:${n.name}`,
      type: "network",
      position: { x: i * 260, y: 0 },
      data: { label: n.name, subnet: n.subnet, internal: n.internal },
      draggable: true,
    }));

    const ordered = [...topology.nodes].sort((a, b) => {
      const ai = netIndex.get(a.networks[0]?.name ?? "") ?? 99;
      const bi = netIndex.get(b.networks[0]?.name ?? "") ?? 99;
      return ai - bi || a.name.localeCompare(b.name);
    });

    const hostNodes: Node[] = ordered.map((n, i) => ({
      id: `host:${n.name}`,
      type: "host",
      position: { x: i * 230, y: 260 },
      data: {
        label: n.name,
        image: n.image,
        state: n.state,
        ips: n.networks.map((nn) => nn.ipv4).filter(Boolean),
      },
      draggable: true,
    }));

    const links: Edge[] = [];
    for (const host of topology.nodes) {
      for (const net of host.networks) {
        links.push({
          id: `${host.name}->${net.name}`,
          type: "lab",
          source: `host:${host.name}`,
          target: `net:${net.name}`,
          deletable: !readOnly,
          data: {
            ipv4: net.ipv4,
            onDisconnect: readOnly
              ? undefined
              : () => onDisconnectNode(host.name, net.name),
          },
        });
      }
    }

    return { nodes: [...netNodes, ...hostNodes], edges: links };
  }, [topology, readOnly, onDisconnectNode]);

  // Ligar um host a uma rede arrastando entre os pontos de conexão é o gesto
  // que a aula usa para demonstrar segmentação e pivoting.
  const handleConnect = useCallback(
    (c: Connection) => {
      if (readOnly) return;
      const host = c.source?.startsWith("host:") ? c.source.slice(5) : null;
      const net = c.target?.startsWith("net:") ? c.target.slice(4) : null;
      if (host && net) onConnectNode(host, net);
    },
    [onConnectNode, readOnly],
  );

  const handleDelete = useCallback(
    (removed: Edge[]) => {
      if (readOnly) return;
      for (const e of removed) {
        const [host, net] = e.id.split("->");
        if (host && net) onDisconnectNode(host, net);
      }
    },
    [onDisconnectNode, readOnly],
  );

  return (
    <div className="h-[540px] w-full overflow-hidden rounded-lg border border-border bg-card">
      <ReactFlow
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        edgeTypes={edgeTypes}
        colorMode={colorMode}
        onConnect={handleConnect}
        onEdgesDelete={handleDelete}
        fitView
        fitViewOptions={{ padding: 0.2 }}
        proOptions={{ hideAttribution: true }}
        nodesConnectable={!readOnly}
        elementsSelectable
      >
        <Background gap={16} size={1} color="var(--color-border)" />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  );
}
