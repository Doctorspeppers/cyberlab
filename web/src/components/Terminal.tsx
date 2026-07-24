import { useEffect, useRef, useState } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import { Badge } from "@/components/ui/primitives";

interface Props {
  slug: string;
  node: string;
}

type Status = "conectando" | "conectado" | "encerrado" | "erro";

/**
 * Terminal ligado ao container por WebSocket.
 *
 * O protocolo espelha o do servidor: binário é o fluxo do terminal, texto é
 * controle. Assim cada tecla digitada não paga custo de codificação.
 */
export function ContainerTerminal({ slug, node }: Props) {
  const host = useRef<HTMLDivElement>(null);
  const [status, setStatus] = useState<Status>("conectando");

  useEffect(() => {
    if (!host.current) return;

    const term = new Terminal({
      fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
      fontSize: 13,
      cursorBlink: true,
      convertEol: true,
      theme: readTheme(),
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(host.current);
    fit.fit();

    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(
      `${proto}//${location.host}/api/labs/${slug}/nodes/${node}/terminal`,
    );
    ws.binaryType = "arraybuffer";

    const sendResize = () => {
      if (ws.readyState !== WebSocket.OPEN) return;
      ws.send(JSON.stringify({ type: "resize", rows: term.rows, cols: term.cols }));
    };

    ws.onopen = () => {
      setStatus("conectado");
      sendResize();
      term.focus();
    };

    ws.onmessage = (ev) => {
      if (typeof ev.data === "string") {
        term.write(ev.data);
      } else {
        term.write(new Uint8Array(ev.data));
      }
    };

    ws.onerror = () => setStatus("erro");

    ws.onclose = () => {
      setStatus((s) => (s === "erro" ? s : "encerrado"));
      term.write("\r\n\x1b[2m— sessão encerrada —\x1b[0m\r\n");
    };

    const onData = term.onData((data) => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(new TextEncoder().encode(data));
      }
    });

    // Redimensionar o elemento precisa refletir no pty do container, senão
    // vim e htop desenham fora do lugar.
    const observer = new ResizeObserver(() => {
      try {
        fit.fit();
        sendResize();
      } catch {
        // O observer dispara enquanto o elemento ainda está oculto; ignorar.
      }
    });
    observer.observe(host.current);

    return () => {
      observer.disconnect();
      onData.dispose();
      ws.close();
      term.dispose();
    };
  }, [slug, node]);

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-2">
        <span className="font-mono text-sm">
          {slug}-{node}
        </span>
        <Badge
          variant={
            status === "conectado" ? "success" : status === "erro" ? "destructive" : "default"
          }
        >
          {status}
        </Badge>
      </div>

      <div
        ref={host}
        className="h-[420px] overflow-hidden rounded-lg border border-border bg-[#101014] p-2"
      />
    </div>
  );
}

/** Cores do xterm alinhadas ao tema da página. */
function readTheme() {
  const dark = matchMedia("(prefers-color-scheme: dark)").matches;
  return dark
    ? { background: "#101014", foreground: "#fafafa", cursor: "#2dd4bf" }
    : { background: "#101014", foreground: "#e4e4e7", cursor: "#2dd4bf" };
}
