import { useState } from "react";
import { UserPlus } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Alert, Input, Label, Spinner } from "@/components/ui/primitives";

export function AcceptInvitePage() {
  const qc = useQueryClient();
  const token = new URLSearchParams(location.search).get("token") ?? "";

  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError("");

    if (password !== confirm) {
      setError("as senhas não conferem");
      return;
    }

    setBusy(true);
    try {
      const user = await api.acceptInvite(token, password, name);
      // O aceite já autentica; semear o cache evita uma volta ao servidor e
      // leva direto ao painel.
      qc.setQueryData(["me"], user);
      history.replaceState(null, "", "/");
    } catch (err) {
      setError(err instanceof Error ? err.message : "não foi possível aceitar o convite");
    } finally {
      setBusy(false);
    }
  }

  if (!token) {
    return (
      <div className="flex min-h-dvh items-center justify-center p-6">
        <Card className="w-full max-w-sm">
          <CardHeader>
            <CardTitle>Convite inválido</CardTitle>
            <CardDescription>
              O link não traz um convite. Peça um novo link ao instrutor.
            </CardDescription>
          </CardHeader>
        </Card>
      </div>
    );
  }

  return (
    <div className="flex min-h-dvh items-center justify-center p-6">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <div className="mb-2 flex size-10 items-center justify-center rounded-lg bg-accent-soft">
            <UserPlus className="size-5 text-accent" />
          </div>
          <CardTitle className="text-xl">Criar sua conta</CardTitle>
          <CardDescription>Defina uma senha para começar a usar os labs.</CardDescription>
        </CardHeader>

        <CardContent>
          <form onSubmit={submit} className="flex flex-col gap-4">
            <div className="flex flex-col gap-2">
              <Label htmlFor="name">Como quer ser chamado</Label>
              <Input id="name" value={name} onChange={(e) => setName(e.target.value)} />
            </div>

            <div className="flex flex-col gap-2">
              <Label htmlFor="pw">Senha</Label>
              <Input
                id="pw"
                type="password"
                autoComplete="new-password"
                required
                minLength={8}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
              <p className="text-xs text-muted-foreground">Ao menos 8 caracteres.</p>
            </div>

            <div className="flex flex-col gap-2">
              <Label htmlFor="pw2">Repita a senha</Label>
              <Input
                id="pw2"
                type="password"
                autoComplete="new-password"
                required
                value={confirm}
                onChange={(e) => setConfirm(e.target.value)}
              />
            </div>

            {error && <Alert variant="destructive">{error}</Alert>}

            <Button type="submit" disabled={busy} className="mt-1">
              {busy && <Spinner />}
              Criar conta
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
