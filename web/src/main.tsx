import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";

import "./index.css";
import { router } from "@/router";
import { AuthProvider, useAuth } from "@/lib/auth";
import { LoginPage } from "@/pages/Login";
import { AcceptInvitePage } from "@/pages/AcceptInvite";
import { Spinner } from "@/components/ui/primitives";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      refetchOnWindowFocus: false,
      retry: 1,
    },
  },
});

/**
 * Decide o que mostrar antes de o roteador entrar em cena.
 *
 * O aceite de convite fica fora do roteador de propósito: quem chega por esse
 * link ainda não tem conta, então não faz sentido passar pela camada que exige
 * sessão.
 */
function App() {
  const { user, loading } = useAuth();

  if (location.pathname === "/convite") {
    return <AcceptInvitePage />;
  }

  if (loading) {
    return (
      <div className="flex min-h-dvh items-center justify-center">
        <Spinner className="size-6 text-muted-foreground" />
      </div>
    );
  }

  if (!user) {
    return <LoginPage />;
  }

  return <RouterProvider router={router} />;
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <AuthProvider>
        <App />
      </AuthProvider>
    </QueryClientProvider>
  </StrictMode>,
);
