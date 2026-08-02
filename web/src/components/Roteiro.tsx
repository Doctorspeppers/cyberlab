import { useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { BookOpen, ChevronDown, ChevronRight, EyeOff, List } from "lucide-react";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Badge, Spinner } from "@/components/ui/primitives";
import { cn } from "@/lib/utils";

/** Preferência de aberto/fechado, para o painel não recolher a cada recarga
 *  no meio da aula. */
const STORAGE_KEY = "cyberlab.roteiro.aberto";

/** slugify gera o id de âncora de um título, para o índice poder rolar até ele. */
function slugify(children: React.ReactNode): string {
  return String(children)
    .toLowerCase()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/(^-|-$)/g, "");
}

/**
 * Roteiro mostra o guia da aula do cenário — apenas para instrutores.
 *
 * O componente nem tenta buscar quando quem está logado é aluno: o servidor já
 * recusaria, mas pedir e receber 403 deixaria o papel do usuário visível no
 * DevTools de quem estiver com o painel aberto na sala.
 */
export function Roteiro({ template }: { template: string }) {
  const { user } = useAuth();
  const isInstructor = user?.role === "instructor";

  const [open, setOpen] = useState(() => localStorage.getItem(STORAGE_KEY) === "1");
  const [showToc, setShowToc] = useState(false);
  const bodyRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    localStorage.setItem(STORAGE_KEY, open ? "1" : "0");
  }, [open]);

  const roteiro = useQuery({
    queryKey: ["roteiro", template],
    queryFn: () => api.getRoteiro(template),
    enabled: isInstructor && open,
    // O roteiro só muda quando o arquivo muda no servidor; não faz sentido
    // recarregar durante a aula.
    staleTime: Infinity,
    retry: false,
  });

  // Índice montado a partir dos títulos de segundo nível, que são os blocos de
  // tempo da aula. Numa aula de 1h30 rolar o documento inteiro para achar o
  // bloco seguinte é justamente o que não dá para fazer na frente da turma.
  const toc = useMemo(() => {
    const md = roteiro.data?.roteiro;
    if (!md) return [];
    return md
      .split("\n")
      .filter((l) => l.startsWith("## "))
      .map((l) => l.slice(3).trim())
      .map((title) => ({ title, id: slugify(title) }));
  }, [roteiro.data?.roteiro]);

  if (!isInstructor) return null;

  // Rola só o container do roteiro, calculando o deslocamento à mão.
  //
  // scrollIntoView não serve aqui: ele rola todos os ancestrais roláveis até
  // deixar o elemento visível, então além da caixa do roteiro ele arrastava a
  // página inteira — e no meio da aula o painel saía debaixo do cursor.
  const scrollTo = (id: string) => {
    const box = bodyRef.current;
    const alvo = box?.querySelector(`#${CSS.escape(id)}`);
    if (!box || !alvo) return;

    const topo = alvo.getBoundingClientRect().top - box.getBoundingClientRect().top + box.scrollTop;
    box.scrollTo({ top: topo, behavior: "smooth" });
  };

  return (
    <Card className="border-accent/40">
      <CardHeader className="flex-row items-center gap-2 space-y-0">
        <BookOpen className="size-4 shrink-0 text-accent" />
        <CardTitle className="text-sm">Roteiro da aula</CardTitle>
        <Badge variant="accent" className="gap-1">
          <EyeOff className="size-3" /> só instrutores
        </Badge>

        <div className="ml-auto flex items-center gap-2">
          {open && toc.length > 0 && (
            <Button variant="ghost" size="sm" onClick={() => setShowToc((v) => !v)}>
              <List /> Blocos
            </Button>
          )}
          <Button variant="outline" size="sm" onClick={() => setOpen((v) => !v)}>
            {open ? <ChevronDown /> : <ChevronRight />}
            {open ? "Recolher" : "Abrir"}
          </Button>
        </div>
      </CardHeader>

      {open && (
        <CardContent className="flex flex-col gap-4">
          {roteiro.isLoading && (
            <div className="flex items-center gap-2 text-sm text-muted-foreground">
              <Spinner /> carregando o roteiro…
            </div>
          )}

          {roteiro.isError && (
            <Alert variant="destructive">
              {roteiro.error instanceof ApiError && roteiro.error.status === 404
                ? "Este cenário não tem roteiro de aula."
                : "Não foi possível carregar o roteiro."}
            </Alert>
          )}

          {showToc && toc.length > 0 && (
            <nav className="flex flex-col gap-1 rounded-md border border-border bg-muted/40 p-3">
              {toc.map((h) => (
                <button
                  key={h.id}
                  type="button"
                  onClick={() => scrollTo(h.id)}
                  className={cn(
                    "rounded px-2 py-1 text-left text-xs text-muted-foreground transition-colors",
                    "hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring",
                  )}
                >
                  {h.title}
                </button>
              ))}
            </nav>
          )}

          {roteiro.data && (
            <div
              ref={bodyRef}
              className="max-h-[32rem] overflow-y-auto overflow-x-hidden pr-2 text-sm leading-relaxed"
            >
              <ReactMarkdown
                remarkPlugins={[remarkGfm]}
                components={{
                  h1: ({ children }) => (
                    <h1 className="mb-3 text-lg font-semibold tracking-tight">{children}</h1>
                  ),
                  h2: ({ children }) => (
                    <h2
                      id={slugify(children)}
                      className="mt-6 mb-2 scroll-mt-2 border-t border-border pt-4 text-base font-semibold tracking-tight first:mt-0 first:border-0 first:pt-0"
                    >
                      {children}
                    </h2>
                  ),
                  h3: ({ children }) => (
                    <h3 className="mt-4 mb-1.5 text-sm font-semibold">{children}</h3>
                  ),
                  p: ({ children }) => <p className="mb-3">{children}</p>,
                  strong: ({ children }) => (
                    <strong className="font-semibold text-foreground">{children}</strong>
                  ),
                  ul: ({ children }) => (
                    <ul className="mb-3 ml-5 list-disc space-y-1">{children}</ul>
                  ),
                  ol: ({ children }) => (
                    <ol className="mb-3 ml-5 list-decimal space-y-1">{children}</ol>
                  ),
                  // Uma citação no roteiro é sempre uma fala para a turma ou um
                  // aviso de condução; o destaque é o que faz ela ser achável
                  // de relance no meio da aula.
                  blockquote: ({ children }) => (
                    <blockquote className="mb-3 border-l-2 border-accent bg-accent/5 py-1 pl-3 text-muted-foreground">
                      {children}
                    </blockquote>
                  ),
                  code: ({ className, children }) =>
                    className?.includes("language-") ? (
                      <code className="font-mono">{children}</code>
                    ) : (
                      <code className="rounded border border-border bg-muted px-1 py-0.5 font-mono text-xs">
                        {children}
                      </code>
                    ),
                  pre: ({ children }) => (
                    <pre className="mb-3 overflow-x-auto rounded-md border border-border bg-muted/60 p-3 font-mono text-xs">
                      {children}
                    </pre>
                  ),
                  table: ({ children }) => (
                    <div className="mb-3 overflow-x-auto rounded-md border border-border">
                      <table className="w-full border-collapse text-xs">{children}</table>
                    </div>
                  ),
                  th: ({ children }) => (
                    <th className="border-b border-border bg-muted/50 px-3 py-2 text-left font-medium">
                      {children}
                    </th>
                  ),
                  td: ({ children }) => (
                    <td className="border-b border-border px-3 py-2 align-top last:border-0">
                      {children}
                    </td>
                  ),
                  hr: () => <hr className="my-4 border-border" />,
                  a: ({ children, href }) => (
                    <a href={href} className="text-accent underline underline-offset-2">
                      {children}
                    </a>
                  ),
                }}
              >
                {roteiro.data.roteiro}
              </ReactMarkdown>
            </div>
          )}
        </CardContent>
      )}
    </Card>
  );
}
