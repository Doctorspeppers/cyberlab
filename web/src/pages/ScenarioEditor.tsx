import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useParams } from "@tanstack/react-router";
import CodeMirror from "@uiw/react-codemirror";
import { langs } from "@uiw/codemirror-extensions-langs";
import { Archive, Check, FlaskConical, Rocket, Save } from "lucide-react";
import { api } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Badge, Spinner, Textarea } from "@/components/ui/primitives";
import { ScenarioForm } from "@/components/ScenarioForm";

type View = "yaml" | "formulario";

function errorMessage(e: unknown, fallback: string): string {
  return e instanceof Error ? e.message : fallback;
}

export function ScenarioEditorPage() {
  const { id } = useParams({ from: "/layout/cenarios/$id" });
  const qc = useQueryClient();

  const [view, setView] = useState<View>("yaml");
  const [yaml, setYaml] = useState("");
  const [notas, setNotas] = useState("");
  const [validation, setValidation] = useState<{ ok: boolean; message: string } | null>(null);
  const [testResult, setTestResult] = useState<{ lab: string } | null>(null);
  const [banner, setBanner] = useState<{ variant: "accent" | "destructive"; text: string } | null>(null);

  const detail = useQuery({ queryKey: ["scenario", id], queryFn: () => api.getScenario(id) });
  const versions = useQuery({ queryKey: ["scenario-versions", id], queryFn: () => api.listScenarioVersions(id) });

  // Carrega o YAML da última versão salva quando o cenário chega — só na
  // primeira vez, pra não sobrescrever o que o instrutor está digitando se o
  // fetch reexecutar em segundo plano.
  useEffect(() => {
    if (detail.data && yaml === "") {
      setYaml(detail.data.versao_editando.yaml);
      setNotas("");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [detail.data]);

  const validate = useMutation({
    mutationFn: () => api.validateScenario(yaml),
    onSuccess: () => setValidation({ ok: true, message: "YAML válido." }),
    onError: (e) => setValidation({ ok: false, message: errorMessage(e, "YAML inválido") }),
  });

  const save = useMutation({
    mutationFn: () => api.saveScenarioVersion(id, yaml, notas),
    onSuccess: () => {
      setBanner({ variant: "accent", text: "Rascunho salvo." });
      qc.invalidateQueries({ queryKey: ["scenario", id] });
      qc.invalidateQueries({ queryKey: ["scenario-versions", id] });
    },
    onError: (e) => setBanner({ variant: "destructive", text: errorMessage(e, "não foi possível salvar") }),
  });

  const test = useMutation({
    mutationFn: () => api.testScenario(id),
    onSuccess: (res) => {
      setTestResult({ lab: res.lab });
      setBanner(null);
    },
    onError: (e) => setBanner({ variant: "destructive", text: errorMessage(e, "não foi possível testar o cenário") }),
  });

  const publish = useMutation({
    mutationFn: (versao?: number) => api.publishScenario(id, versao),
    onSuccess: () => {
      setBanner({ variant: "accent", text: "Cenário publicado." });
      qc.invalidateQueries({ queryKey: ["scenario", id] });
      qc.invalidateQueries({ queryKey: ["scenarios"] });
    },
    onError: (e) => setBanner({ variant: "destructive", text: errorMessage(e, "não foi possível publicar") }),
  });

  const archive = useMutation({
    mutationFn: () => api.archiveScenario(id),
    onSuccess: () => {
      setBanner({ variant: "accent", text: "Cenário arquivado." });
      qc.invalidateQueries({ queryKey: ["scenario", id] });
      qc.invalidateQueries({ queryKey: ["scenarios"] });
    },
    onError: (e) => setBanner({ variant: "destructive", text: errorMessage(e, "não foi possível arquivar") }),
  });

  if (detail.isLoading) return <Spinner />;
  if (!detail.data) return <Alert variant="destructive">Cenário não encontrado.</Alert>;

  const sc = detail.data.scenario;

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="text-2xl font-semibold tracking-tight">{sc.nome}</h1>
            <Badge>{sc.estado}</Badge>
          </div>
          <p className="text-sm text-muted-foreground">
            {sc.slug} · versão publicada: {sc.estado === "publicado" ? sc.versao_atual : "nenhuma"}
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          <Button variant="outline" disabled={validate.isPending} onClick={() => validate.mutate()}>
            {validate.isPending ? <Spinner /> : <Check />}
            Validar
          </Button>
          <Button variant="outline" disabled={save.isPending} onClick={() => save.mutate()}>
            {save.isPending ? <Spinner /> : <Save />}
            Salvar
          </Button>
          <Button variant="outline" disabled={test.isPending} onClick={() => test.mutate()}>
            {test.isPending ? <Spinner /> : <FlaskConical />}
            Testar
          </Button>
          <Button variant="accent" disabled={publish.isPending} onClick={() => publish.mutate(undefined)}>
            {publish.isPending ? <Spinner /> : <Rocket />}
            Publicar
          </Button>
          <Button
            variant="ghost"
            className="text-destructive"
            disabled={archive.isPending}
            onClick={() => {
              if (confirm(`Arquivar ${sc.nome}? Ele some do catálogo, mas as versões continuam guardadas.`)) {
                archive.mutate();
              }
            }}
          >
            <Archive />
            Arquivar
          </Button>
        </div>
      </header>

      {banner && <Alert variant={banner.variant}>{banner.text}</Alert>}

      {validation && (
        <Alert variant={validation.ok ? "accent" : "destructive"}>{validation.message}</Alert>
      )}

      {testResult && (
        <Alert variant="accent">
          Lab de teste <span className="font-mono">{testResult.lab}</span> no ar — expira em ~1h.{" "}
          <Link className="underline" to="/labs/$slug" params={{ slug: testResult.lab }}>
            Abrir
          </Link>
        </Alert>
      )}

      <div className="flex gap-2">
        <Button
          size="sm"
          variant={view === "yaml" ? "secondary" : "ghost"}
          onClick={() => setView("yaml")}
        >
          YAML
        </Button>
        <Button
          size="sm"
          variant={view === "formulario" ? "secondary" : "ghost"}
          onClick={() => setView("formulario")}
        >
          Formulário
        </Button>
      </div>

      {view === "yaml" ? (
        <Card>
          <CardContent className="p-0">
            <CodeMirror
              value={yaml}
              height="480px"
              extensions={[langs.yaml()]}
              onChange={(value) => setYaml(value)}
            />
          </CardContent>
        </Card>
      ) : (
        <ScenarioForm yaml={yaml} onChange={setYaml} />
      )}

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Notas desta versão</CardTitle>
        </CardHeader>
        <CardContent>
          <Textarea
            rows={2}
            placeholder="o que mudou nesta versão"
            value={notas}
            onChange={(e) => setNotas(e.target.value)}
          />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Histórico de versões</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-col gap-2">
          {versions.data?.length === 0 && (
            <p className="text-sm text-muted-foreground">Nenhuma versão salva ainda.</p>
          )}
          {versions.data?.map((v) => (
            <div key={v.versao} className="flex items-center gap-3 rounded-md border border-border p-3 text-sm">
              <Badge variant={v.versao === sc.versao_atual && sc.estado === "publicado" ? "success" : "default"}>
                v{v.versao}
              </Badge>
              <div className="min-w-0 flex-1">
                <div className="truncate">{v.notas || "sem notas"}</div>
                <div className="text-xs text-muted-foreground">{new Date(v.criado_em).toLocaleString()}</div>
              </div>
              {!(v.versao === sc.versao_atual && sc.estado === "publicado") && (
                <Button size="sm" variant="outline" disabled={publish.isPending} onClick={() => publish.mutate(v.versao)}>
                  Publicar esta versão
                </Button>
              )}
            </div>
          ))}
        </CardContent>
      </Card>
    </div>
  );
}

