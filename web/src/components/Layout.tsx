import { Link, Outlet, useRouterState } from "@tanstack/react-router";
import { ShieldCheck, LogOut, Boxes, FileCode, Users, Settings as SettingsIcon } from "lucide-react";
import { useAuth } from "@/lib/auth";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/primitives";
import { cn } from "@/lib/utils";

export function Layout() {
  const { user, logout } = useAuth();
  const path = useRouterState({ select: (s) => s.location.pathname });

  const links = [
    { to: "/", label: "Labs", icon: Boxes, active: path === "/" || path.startsWith("/labs") },
    ...(user?.role === "instructor"
      ? [{ to: "/cenarios", label: "Cenários", icon: FileCode, active: path.startsWith("/cenarios") }]
      : []),
    { to: "/sessoes", label: "Compartilhados", icon: Users, active: path === "/sessoes" },
    { to: "/conta", label: "Conta", icon: SettingsIcon, active: path === "/conta" },
  ];

  return (
    <div className="min-h-dvh">
      <header className="sticky top-0 z-40 border-b border-border bg-background/90 backdrop-blur">
        <div className="mx-auto flex h-14 max-w-6xl items-center gap-4 px-6">
          <Link to="/" className="flex items-center gap-2">
            <ShieldCheck className="size-5 text-accent" />
            <span className="font-semibold tracking-tight">CyberLab</span>
          </Link>

          <nav className="flex items-center gap-1">
            {links.map((l) => (
              <Button
                key={l.to}
                asChild
                variant="ghost"
                size="sm"
                className={cn(l.active && "bg-muted")}
              >
                <Link to={l.to}>
                  <l.icon />
                  {l.label}
                </Link>
              </Button>
            ))}
          </nav>

          <div className="ml-auto flex items-center gap-3">
            {user?.role === "instructor" && <Badge variant="accent">instrutor</Badge>}
            <span className="hidden text-sm text-muted-foreground sm:inline">
              {user?.display_name}
            </span>
            <Button variant="ghost" size="icon" aria-label="sair" onClick={() => logout()}>
              <LogOut />
            </Button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-6 py-8">
        <Outlet />
      </main>
    </div>
  );
}
