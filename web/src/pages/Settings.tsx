import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, KeyRound, Trash2, UserPlus, Check } from "lucide-react";
import { api, type Role } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Badge, Input, Label, Separator, Spinner, Textarea } from "@/components/ui/primitives";
import { useConfig } from "@/lib/useConfig";

export function SettingsPage() {
  const { user } = useAuth();
  const qc = useQueryClient();
  const [error, setError] = useState("");

  const keys = useQuery({ queryKey: ["ssh-keys"], queryFn: api.listSSHKeys });

  const [label, setLabel] = useState("");
  const [pubkey, setPubkey] = useState("");

  const addKey = useMutation({
    mutationFn: () => api.addSSHKey(label, pubkey),
    onSuccess: () => {
      setError("");
      setLabel("");
      setPubkey("");
      qc.invalidateQueries({ queryKey: ["ssh-keys"] });
    },
    onError: (e) => setError(e instanceof Error ? e.message : "não foi possível cadastrar a chave"),
  });

  const removeKey = useMutation({
    mutationFn: (id: string) => api.deleteSSHKey(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["ssh-keys"] }),
  });

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">Sua conta</h1>
        <p className="text-sm text-muted-foreground">
          {user?.email} · {user?.role === "instructor" ? "instrutor" : "aluno"}
        </p>
      </header>

      {error && <Alert variant="destructive">{error}</Alert>}

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <KeyRound className="size-4" /> Chaves SSH
          </CardTitle>
          <CardDescription>
            Cadastre sua chave pública para acessar os containers por SSH, sem senha.
          </CardDescription>
        </CardHeader>

        <CardContent className="flex flex-col gap-5">
          {keys.isLoading && <Spinner />}

          {keys.data?.length === 0 && (
            <p className="text-sm text-muted-foreground">Nenhuma chave cadastrada ainda.</p>
          )}

          {keys.data?.map((k, i) => (
            <div key={k.id} className="flex flex-col gap-2">
              {i > 0 && <Separator />}
              <div className="flex items-center gap-3">
                <div className="min-w-0 flex-1">
                  <div className="text-sm font-medium">{k.label}</div>
                  <div className="truncate font-mono text-xs text-muted-foreground">
                    {k.fingerprint}
                  </div>
                </div>
                <Button
                  variant="ghost"
                  size="icon"
                  className="text-destructive"
                  aria-label={`remover ${k.label}`}
                  onClick={() => removeKey.mutate(k.id)}
                >
                  <Trash2 />
                </Button>
              </div>
            </div>
          ))}

          <Separator />

          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              addKey.mutate();
            }}
          >
            <div className="flex flex-col gap-2">
              <Label htmlFor="label">Apelido</Label>
              <Input
                id="label"
                placeholder="notebook do trabalho"
                value={label}
                onChange={(e) => setLabel(e.target.value)}
              />
            </div>

            <div className="flex flex-col gap-2">
              <Label htmlFor="pubkey">Chave pública</Label>
              <Textarea
                id="pubkey"
                required
                rows={3}
                placeholder="ssh-ed25519 AAAA… voce@maquina"
                value={pubkey}
                onChange={(e) => setPubkey(e.target.value)}
              />
              <p className="text-xs text-muted-foreground">
                É o conteúdo de <code className="font-mono">~/.ssh/id_ed25519.pub</code> — o arquivo
                terminado em <code className="font-mono">.pub</code>, nunca a chave privada.
              </p>
            </div>

            <Button type="submit" disabled={addKey.isPending} className="self-start">
              {addKey.isPending && <Spinner />}
              Cadastrar chave
            </Button>
          </form>
        </CardContent>
      </Card>

      <SSHHelp />

      {user?.role === "instructor" && <InviteCard />}
    </div>
  );
}

/** Mostra ao aluno como conectar, com o bloco de config pronto para colar. */
function SSHHelp() {
  const { ssh_host, ssh_port } = useConfig();
  const config = `Host lab-*\n  HostName ${ssh_host}\n  Port ${ssh_port}\n  User %n`;

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Como acessar por SSH</CardTitle>
        <CardDescription>
          O destino vai no nome de usuário, no formato <code className="font-mono">slug-nó</code>.
        </CardDescription>
      </CardHeader>

      <CardContent className="flex flex-col gap-4">
        <div className="flex flex-col gap-2">
          <Label>Direto</Label>
          <CopyBox text={`ssh -p ${ssh_port} a1b2c3-kali@${ssh_host}`} />
        </div>

        <div className="flex flex-col gap-2">
          <Label>
            Ou cole isto no seu <code className="font-mono">~/.ssh/config</code>
          </Label>
          <CopyBox text={config} multiline />
          <p className="text-xs text-muted-foreground">
            Com isso, basta <code className="font-mono">ssh lab-a1b2c3-kali</code> — sem lembrar da
            porta.
          </p>
        </div>
      </CardContent>
    </Card>
  );
}

function CopyBox({ text, multiline }: { text: string; multiline?: boolean }) {
  const [copied, setCopied] = useState(false);

  return (
    <div className="flex items-start gap-2 rounded-md border border-border bg-muted/60 p-3">
      <pre className="min-w-0 flex-1 overflow-x-auto font-mono text-xs leading-relaxed">
        {multiline ? text : <span className="whitespace-nowrap">{text}</span>}
      </pre>
      <Button
        variant="ghost"
        size="icon"
        aria-label="copiar"
        onClick={() => {
          navigator.clipboard.writeText(text);
          setCopied(true);
          setTimeout(() => setCopied(false), 1500);
        }}
      >
        {copied ? <Check className="text-success" /> : <Copy />}
      </Button>
    </div>
  );
}

/** Geração de convites — só o instrutor enxerga este cartão. */
function InviteCard() {
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>("student");
  const [link, setLink] = useState("");
  const [error, setError] = useState("");

  const create = useMutation({
    mutationFn: () => api.createInvite(email, role),
    onSuccess: (res) => {
      setError("");
      setLink(res.url);
      setEmail("");
    },
    onError: (e) => setError(e instanceof Error ? e.message : "não foi possível criar o convite"),
  });

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <UserPlus className="size-4" /> Convidar alguém
        </CardTitle>
        <CardDescription>
          O link aparece uma única vez. Copie e entregue ao aluno.
        </CardDescription>
      </CardHeader>

      <CardContent className="flex flex-col gap-4">
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate();
          }}
        >
          <div className="flex min-w-56 flex-1 flex-col gap-2">
            <Label htmlFor="invite-email">E-mail</Label>
            <Input
              id="invite-email"
              type="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </div>

          <div className="flex flex-col gap-2">
            <Label htmlFor="invite-role">Papel</Label>
            <select
              id="invite-role"
              className="h-9 rounded-md border border-input bg-background px-3 text-sm"
              value={role}
              onChange={(e) => setRole(e.target.value as Role)}
            >
              <option value="student">aluno</option>
              <option value="instructor">instrutor</option>
            </select>
          </div>

          <Button type="submit" variant="accent" disabled={create.isPending}>
            {create.isPending && <Spinner />}
            Gerar link
          </Button>
        </form>

        {error && <Alert variant="destructive">{error}</Alert>}

        {link && (
          <div className="flex flex-col gap-2">
            <div className="flex items-center gap-2">
              <Badge variant="accent">válido por 7 dias</Badge>
              <span className="text-xs text-muted-foreground">
                não será mostrado de novo
              </span>
            </div>
            <CopyBox text={link} />
          </div>
        )}
      </CardContent>
    </Card>
  );
}
