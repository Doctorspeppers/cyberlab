import { useMemo } from "react";
import * as YAML from "yaml";
import { Plus, Trash2 } from "lucide-react";
import type { NetworkSpecDraft, NodeSpecDraft, TemplateDraft } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Input, Label, Separator, Textarea } from "@/components/ui/primitives";

function emptyNetwork(): NetworkSpecDraft {
  return { name: "", description: "", subnet: "", internal: true, shared: false };
}

function emptyNode(): NodeSpecDraft {
  return { name: "", image: "", networks: [], capabilities: [], env: {}, egress: false };
}

/**
 * Formulário para o caminho comum de edição de um cenário — o YAML continua
 * sendo a fonte da verdade. Toda mudança aqui reserializa o objeto inteiro
 * e substitui o YAML compartilhado com a aba de texto.
 */
export function ScenarioForm({
  yaml,
  onChange,
}: {
  yaml: string;
  onChange: (yaml: string) => void;
}) {
  const draft = useMemo<TemplateDraft | null>(() => {
    try {
      const parsed = YAML.parse(yaml);
      if (!parsed || typeof parsed !== "object") return null;
      return {
        name: parsed.name ?? "",
        description: parsed.description ?? "",
        ttl_hours: parsed.ttl_hours,
        networks: Array.isArray(parsed.networks) ? parsed.networks : [],
        nodes: Array.isArray(parsed.nodes) ? parsed.nodes : [],
        limits: parsed.limits,
      } satisfies TemplateDraft;
    } catch {
      return null;
    }
  }, [yaml]);

  if (!draft) {
    return (
      <Alert variant="warning">
        O YAML atual não pôde ser lido como um template — corrija na aba YAML antes de usar o
        formulário aqui.
      </Alert>
    );
  }

  function update(next: TemplateDraft) {
    onChange(YAML.stringify(next));
  }

  return (
    <div className="flex flex-col gap-6">
      <Alert variant="warning">
        Editar por aqui reescreve o YAML inteiro e descarta comentários e a ordem original. Se você
        escreveu o YAML à mão com comentários, continue editando na aba YAML.
      </Alert>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Cenário</CardTitle>
        </CardHeader>
        <CardContent className="grid gap-4 sm:grid-cols-2">
          <Field label="Nome (slug)">
            <Input
              value={draft.name}
              onChange={(e) => update({ ...draft, name: e.target.value })}
            />
          </Field>
          <Field label="Expira em (horas)">
            <Input
              type="number"
              min={1}
              value={draft.ttl_hours ?? ""}
              onChange={(e) => update({ ...draft, ttl_hours: Number(e.target.value) || undefined })}
            />
          </Field>
          <Field label="Descrição" className="sm:col-span-2">
            <Textarea
              rows={2}
              value={draft.description}
              onChange={(e) => update({ ...draft, description: e.target.value })}
            />
          </Field>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex-row items-center justify-between space-y-0">
          <CardTitle className="text-base">Redes</CardTitle>
          <Button
            size="sm"
            variant="outline"
            onClick={() => update({ ...draft, networks: [...draft.networks, emptyNetwork()] })}
          >
            <Plus /> Rede
          </Button>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {draft.networks.length === 0 && (
            <p className="text-sm text-muted-foreground">Nenhuma rede declarada ainda.</p>
          )}
          {draft.networks.map((net, i) => (
            <div key={i} className="flex flex-col gap-3">
              {i > 0 && <Separator />}
              <div className="grid gap-3 sm:grid-cols-[1fr_1fr_auto_auto_auto]">
                <Input
                  placeholder="nome"
                  value={net.name}
                  onChange={(e) =>
                    update({ ...draft, networks: replaceAt(draft.networks, i, { ...net, name: e.target.value }) })
                  }
                />
                <Input
                  placeholder="subnet (ex. 10.10.1.0/24)"
                  value={net.subnet ?? ""}
                  onChange={(e) =>
                    update({ ...draft, networks: replaceAt(draft.networks, i, { ...net, subnet: e.target.value }) })
                  }
                />
                <Checkbox
                  label="internal"
                  checked={net.internal ?? false}
                  onChange={(v) => update({ ...draft, networks: replaceAt(draft.networks, i, { ...net, internal: v }) })}
                />
                <Checkbox
                  label="shared"
                  checked={net.shared ?? false}
                  onChange={(v) => update({ ...draft, networks: replaceAt(draft.networks, i, { ...net, shared: v }) })}
                />
                <Button
                  variant="ghost"
                  size="icon"
                  className="text-destructive"
                  onClick={() => update({ ...draft, networks: removeAt(draft.networks, i) })}
                >
                  <Trash2 />
                </Button>
              </div>
              <Input
                placeholder="descrição da rede (aparece no painel do aluno)"
                value={net.description ?? ""}
                onChange={(e) =>
                  update({ ...draft, networks: replaceAt(draft.networks, i, { ...net, description: e.target.value }) })
                }
              />
            </div>
          ))}
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex-row items-center justify-between space-y-0">
          <CardTitle className="text-base">Nós</CardTitle>
          <Button
            size="sm"
            variant="outline"
            onClick={() => update({ ...draft, nodes: [...draft.nodes, emptyNode()] })}
          >
            <Plus /> Nó
          </Button>
        </CardHeader>
        <CardContent className="flex flex-col gap-5">
          {draft.nodes.length === 0 && (
            <p className="text-sm text-muted-foreground">Nenhum nó declarado ainda.</p>
          )}
          {draft.nodes.map((node, i) => (
            <div key={i} className="flex flex-col gap-3">
              {i > 0 && <Separator />}
              <div className="flex items-center justify-between">
                <span className="text-sm font-medium">{node.name || `nó ${i + 1}`}</span>
                <Button
                  variant="ghost"
                  size="icon"
                  className="text-destructive"
                  onClick={() => update({ ...draft, nodes: removeAt(draft.nodes, i) })}
                >
                  <Trash2 />
                </Button>
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                <Field label="Nome">
                  <Input
                    value={node.name}
                    onChange={(e) => update({ ...draft, nodes: replaceAt(draft.nodes, i, { ...node, name: e.target.value }) })}
                  />
                </Field>
                <Field label="Imagem">
                  <Input
                    placeholder="ex. alpine:3.22"
                    value={node.image}
                    onChange={(e) => update({ ...draft, nodes: replaceAt(draft.nodes, i, { ...node, image: e.target.value }) })}
                  />
                </Field>
              </div>

              <Field label="Redes deste nó">
                <div className="flex flex-wrap gap-3">
                  {draft.networks.length === 0 && (
                    <span className="text-xs text-muted-foreground">Declare uma rede acima primeiro.</span>
                  )}
                  {draft.networks.map((net) => (
                    <Checkbox
                      key={net.name}
                      label={net.name || "(sem nome)"}
                      checked={node.networks.includes(net.name)}
                      onChange={(checked) => {
                        const networks = checked
                          ? [...node.networks, net.name]
                          : node.networks.filter((n) => n !== net.name);
                        update({ ...draft, nodes: replaceAt(draft.nodes, i, { ...node, networks }) });
                      }}
                    />
                  ))}
                </div>
              </Field>

              <div className="grid gap-3 sm:grid-cols-2">
                <Field label="Capabilities (separadas por vírgula)">
                  <Input
                    placeholder="NET_ADMIN, NET_RAW"
                    value={(node.capabilities ?? []).join(", ")}
                    onChange={(e) =>
                      update({
                        ...draft,
                        nodes: replaceAt(draft.nodes, i, {
                          ...node,
                          capabilities: splitList(e.target.value),
                        }),
                      })
                    }
                  />
                </Field>
                <Field label="Shell">
                  <Input
                    placeholder="/bin/bash"
                    value={node.shell ?? ""}
                    onChange={(e) => update({ ...draft, nodes: replaceAt(draft.nodes, i, { ...node, shell: e.target.value }) })}
                  />
                </Field>
              </div>

              <Checkbox
                label="egress (saída para a internet)"
                checked={node.egress ?? false}
                onChange={(v) => update({ ...draft, nodes: replaceAt(draft.nodes, i, { ...node, egress: v }) })}
              />

              <Field label="Limites (opcional)">
                <div className="grid gap-3 sm:grid-cols-3">
                  <Input
                    placeholder="cpus, ex. 0.5"
                    value={node.limits?.cpus ?? ""}
                    onChange={(e) =>
                      update({
                        ...draft,
                        nodes: replaceAt(draft.nodes, i, { ...node, limits: { ...node.limits, cpus: e.target.value } }),
                      })
                    }
                  />
                  <Input
                    placeholder="memória, ex. 512m"
                    value={node.limits?.memory ?? ""}
                    onChange={(e) =>
                      update({
                        ...draft,
                        nodes: replaceAt(draft.nodes, i, { ...node, limits: { ...node.limits, memory: e.target.value } }),
                      })
                    }
                  />
                  <Input
                    type="number"
                    placeholder="pids"
                    value={node.limits?.pids ?? ""}
                    onChange={(e) =>
                      update({
                        ...draft,
                        nodes: replaceAt(draft.nodes, i, {
                          ...node,
                          limits: { ...node.limits, pids: Number(e.target.value) || undefined },
                        }),
                      })
                    }
                  />
                </div>
              </Field>
            </div>
          ))}
        </CardContent>
      </Card>
    </div>
  );
}

function Field({
  label,
  className,
  children,
}: {
  label: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div className={`flex flex-col gap-2 ${className ?? ""}`}>
      <Label>{label}</Label>
      {children}
    </div>
  );
}

function Checkbox({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <label className="flex items-center gap-2 text-sm whitespace-nowrap">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      {label}
    </label>
  );
}

function replaceAt<T>(arr: T[], i: number, value: T): T[] {
  const copy = [...arr];
  copy[i] = value;
  return copy;
}

function removeAt<T>(arr: T[], i: number): T[] {
  return arr.filter((_, idx) => idx !== i);
}

function splitList(s: string): string[] {
  return s
    .split(",")
    .map((v) => v.trim())
    .filter(Boolean);
}
