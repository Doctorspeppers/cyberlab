import { useEffect, useRef, useState } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import { Copy, Eye, Keyboard, Check, Users } from "lucide-react";
import { api, type Participant, type SharedSession } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Alert, Badge, Separator } from "@/components/ui/primitives";

type Status = "conectando" | "conectado" | "encerrado" | "erro";

interface Props {
  session: SharedSession;
  /** ID de quem está olhando, para saber se tem o teclado. */
  meID: string;
  /** Código de entrada, obrigatório para quem foi convidado. */
  code?: string;
  onClose?: () => void;
}

/**
 * Terminal cooperativo: uma execução no container, várias pessoas vendo.
 *
 * Quem não tem o teclado continua enxergando tudo, e a interface diz isso em
 * vez de simplesmente engolir as teclas — terminal que não responde sem
 * explicar parece quebrado.
 */
export function CoopTerminal({ session, meID, code, onClose }: Props) {
  const host = useRef<HTMLDivElement>(null);
  const [status, setStatus] = useState<Status>("conectando");
  const [participants, setParticipants] = useState<Participant[]>(session.participants ?? []);
  const [driver, setDriver] = useState(session.driver);
  const [notice, setNotice] = useState("");
  const [copied, setCopied] = useState(false);

  const souDriver = driver === meID;

  useEffect(() => {
    if (!host.current) return;

    const term = new Terminal({
      fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
      fontSize: 13,
      cursorBlink: true,
      convertEol: true,
      // Rolagem generosa: quem entra depois recebe o histórico recente de uma
      // vez, e precisa poder voltar nele.
      scrollback: 5000,
      theme: { background: "#101014", foreground: "#e4e4e7", cursor: "#2dd4bf" },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(host.current);
    fit.fit();

    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    const qs = code ? `?code=${encodeURIComponent(code)}` : "";
    const ws = new WebSocket(`${proto}//${location.host}/api/sessions/${session.id}/attach${qs}`);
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
      // Binário é o fluxo do terminal; texto é controle.
      if (typeof ev.data === "string") {
        try {
          const msg = JSON.parse(ev.data);
          if (msg.type === "participants") setParticipants(msg.participants ?? []);
          if (msg.type === "driver") {
            setDriver(msg.driver);
            setNotice(msg.text ?? "");
          }
          if (msg.type === "notice") setNotice(msg.text ?? "");
          if (msg.type === "closed") {
            setStatus("encerrado");
            term.write(`\r\n\x1b[2m— ${msg.text ?? "sessão encerrada"} —\x1b[0m\r\n`);
          }
        } catch {
          // Controle malformado não derruba a sessão.
        }
        return;
      }
      term.write(new Uint8Array(ev.data));
    };

    ws.onerror = () => setStatus("erro");
    ws.onclose = () => setStatus((s) => (s === "erro" ? s : "encerrado"));

    const onData = term.onData((data) => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(new TextEncoder().encode(data));
      }
    });

    const observer = new ResizeObserver(() => {
      try {
        fit.fit();
        sendResize();
      } catch {
        // Dispara enquanto o elemento ainda está oculto; ignorar.
      }
    });
    observer.observe(host.current);

    return () => {
      observer.disconnect();
      onData.dispose();
      ws.close();
      term.dispose();
    };
  }, [session.id, code]);

  const linkConvite = `${location.origin}/?sessao=${session.id}&codigo=${session.join_code}`;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-mono text-sm">
          {session.slug}-{session.node}
        </span>

        <Badge variant={status === "conectado" ? "success" : status === "erro" ? "destructive" : "default"}>
          {status}
        </Badge>

        {souDriver ? (
          <Badge variant="accent">
            <Keyboard className="size-3" /> você está digitando
          </Badge>
        ) : (
          <Badge>
            <Eye className="size-3" /> assistindo
          </Badge>
        )}

        <div className="ml-auto flex items-center gap-2">
          {!souDriver && status === "conectado" && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => api.takeDriver(session.id).then((s) => setDriver(s.driver))}
            >
              <Keyboard /> Assumir o teclado
            </Button>
          )}
          {onClose && (
            <Button size="sm" variant="ghost" onClick={onClose}>
              Fechar
            </Button>
          )}
        </div>
      </div>

      {notice && <Alert variant="accent">{notice}</Alert>}

      <div
        ref={host}
        className="h-[420px] overflow-hidden rounded-lg border border-border bg-[#101014] p-2"
      />

      <div className="flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
        <span className="flex items-center gap-1.5">
          <Users className="size-3.5" />
          {participants.length === 0
            ? "ninguém anexado"
            : participants
                .map((p) => `${p.name}${p.role === "driver" ? " (digitando)" : ""}`)
                .join(" · ")}
        </span>

        <Separator className="hidden h-4 w-px sm:block" />

        <span className="flex items-center gap-1.5">
          código de entrada: <code className="font-mono text-foreground">{session.join_code}</code>
          <Button
            size="icon"
            variant="ghost"
            className="size-6"
            aria-label="copiar link de convite"
            onClick={() => {
              navigator.clipboard.writeText(linkConvite);
              setCopied(true);
              setTimeout(() => setCopied(false), 1500);
            }}
          >
            {copied ? <Check className="size-3 text-success" /> : <Copy className="size-3" />}
          </Button>
        </span>
      </div>
    </div>
  );
}
