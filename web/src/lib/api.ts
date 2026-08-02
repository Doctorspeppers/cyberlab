/** Cliente da API do cyberlabd. */

export type Role = "instructor" | "student";

export interface User {
  id: string;
  email: string;
  display_name: string;
  role: Role;
  max_labs: number;
}

export interface Template {
  name: string;
  description: string;
  nodes: string[];
  networks: string[];
  ttl_hours: number;
  /** Existe roteiro de aula para este cenário. O conteúdo é restrito a instrutores. */
  has_roteiro: boolean;
}

export interface Lab {
  id: string;
  slug: string;
  template: string;
  status: "provisioning" | "running" | "stopped" | "failed" | "destroying";
  owner_id: string;
  owner_email?: string;
  ttl_hours: number;
  created_at: string;
  last_seen_at: string;
}

export interface NodeNetwork {
  name: string;
  ipv4: string;
}

export interface NodeState {
  name: string;
  container_id: string;
  image: string;
  state: string;
  status: string;
  networks: NodeNetwork[];
}

export interface NetworkState {
  name: string;
  description: string;
  id: string;
  subnet: string;
  internal: boolean;
  members: string[];
}

export interface Topology {
  lab_id: string;
  slug: string;
  template: string;
  owner_id: string;
  nodes: NodeState[];
  networks: NetworkState[];
}

export type ExposeMode = "http" | "sidecar" | "native";

export interface Exposure {
  id: string;
  node: string;
  port: number;
  mode: ExposeMode;
  address: string;
  host_port?: number;
  subdomain?: string;
  created_at: string;
}

/** Valores desta instalação que o painel não tem como adivinhar. */
export interface ClientConfig {
  ssh_host: string;
  ssh_port: number;
  domain: string;
}

export type CoopRole = "driver" | "viewer";

export interface Participant {
  user_id: string;
  name: string;
  role: CoopRole;
}

export interface SharedSession {
  id: string;
  join_code: string;
  slug: string;
  node: string;
  owner_id: string;
  driver: string;
  started_at: string;
  participants: Participant[];
}

export interface SSHKey {
  id: string;
  label: string;
  fingerprint: string;
  created_at: string;
}

export interface LabChange {
  lab_id: string;
  node?: string;
  type: string;
  action: string;
  at: string;
}

/** Erro com o status HTTP preservado, para a UI distinguir 401 de falha real. */
export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

async function request<T>(
  path: string,
  init?: RequestInit & { json?: unknown },
): Promise<T> {
  const { json, ...rest } = init ?? {};

  const res = await fetch(path, {
    ...rest,
    // O cookie de sessão é HttpOnly; sem isto ele não acompanha a requisição.
    credentials: "same-origin",
    headers: json !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: json !== undefined ? JSON.stringify(json) : rest.body,
  });

  if (res.status === 204) return undefined as T;

  const text = await res.text();
  const body = text ? JSON.parse(text) : undefined;

  if (!res.ok) {
    throw new ApiError(res.status, body?.error ?? `erro ${res.status}`);
  }
  return body as T;
}

export const api = {
  login: (email: string, password: string) =>
    request<User>("/api/auth/login", { method: "POST", json: { email, password } }),

  logout: () => request<void>("/api/auth/logout", { method: "POST" }),

  me: () => request<User>("/api/auth/me"),

  acceptInvite: (token: string, password: string, display_name: string) =>
    request<User>("/api/invites/accept", {
      method: "POST",
      json: { token, password, display_name },
    }),

  createInvite: (email: string, role: Role) =>
    request<{ email: string; role: Role; token: string; url: string; expires_in: number }>(
      "/api/invites",
      { method: "POST", json: { email, role } },
    ),

  listUsers: () => request<User[]>("/api/users"),

  config: () => request<ClientConfig>("/api/config"),

  listTemplates: () => request<Template[]>("/api/templates"),

  /** Roteiro da aula. Só instrutores: o servidor devolve 403 para alunos. */
  getRoteiro: (template: string) =>
    request<{ template: string; roteiro: string }>(
      `/api/templates/${encodeURIComponent(template)}/roteiro`,
    ),

  listLabs: () => request<Lab[]>("/api/labs"),

  createLab: (template: string, owner_email?: string) =>
    request<{ id: string; slug: string; template: string; nodes: number; networks: number }>(
      "/api/labs",
      { method: "POST", json: owner_email ? { template, owner_email } : { template } },
    ),

  getLab: (slug: string) => request<Topology>(`/api/labs/${slug}`),

  deleteLab: (slug: string) => request<void>(`/api/labs/${slug}`, { method: "DELETE" }),

  connect: (slug: string, node: string, network: string) =>
    request<Topology>(`/api/labs/${slug}/connect`, {
      method: "POST",
      json: { node, network },
    }),

  disconnect: (slug: string, node: string, network: string) =>
    request<Topology>(`/api/labs/${slug}/disconnect`, {
      method: "POST",
      json: { node, network },
    }),

  listExposures: (slug: string) => request<Exposure[]>(`/api/labs/${slug}/exposures`),

  createExposure: (slug: string, node: string, port: number, mode: ExposeMode, subdomain?: string) =>
    request<Exposure>(`/api/labs/${slug}/exposures`, {
      method: "POST",
      json: subdomain ? { node, port, mode, subdomain } : { node, port, mode },
    }),

  deleteExposure: (slug: string, id: string) =>
    request<void>(`/api/labs/${slug}/exposures/${id}`, { method: "DELETE" }),

  shareTerminal: (slug: string, node: string) =>
    request<SharedSession>(`/api/labs/${slug}/nodes/${node}/share`, { method: "POST" }),

  listSessions: () => request<SharedSession[]>("/api/sessions"),

  resolveSession: (code: string) =>
    request<SharedSession>(`/api/sessions/resolve?code=${encodeURIComponent(code)}`),

  closeSession: (id: string) => request<void>(`/api/sessions/${id}`, { method: "DELETE" }),

  takeDriver: (id: string) =>
    request<SharedSession>(`/api/sessions/${id}/driver`, { method: "POST" }),

  listSSHKeys: () => request<SSHKey[]>("/api/ssh-keys"),

  addSSHKey: (label: string, public_key: string) =>
    request<{ id: string; fingerprint: string }>("/api/ssh-keys", {
      method: "POST",
      json: { label, public_key },
    }),

  deleteSSHKey: (id: string) => request<void>(`/api/ssh-keys/${id}`, { method: "DELETE" }),
};

/**
 * Abre o fluxo de eventos. Reconecta sozinho com espera crescente: a queda
 * mais comum é o backend reiniciando, e insistir a cada 100 ms só piora.
 */
export function subscribeToEvents(onChange: (c: LabChange) => void): () => void {
  let socket: WebSocket | null = null;
  let retry = 0;
  let timer: number | undefined;
  let closed = false;

  const connect = () => {
    if (closed) return;

    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    socket = new WebSocket(`${proto}//${location.host}/api/events`);

    socket.onopen = () => {
      retry = 0;
    };
    socket.onmessage = (ev) => {
      try {
        onChange(JSON.parse(ev.data) as LabChange);
      } catch {
        // Mensagem malformada não derruba a conexão.
      }
    };
    socket.onclose = () => {
      if (closed) return;
      const wait = Math.min(1000 * 2 ** retry, 30_000);
      retry += 1;
      timer = window.setTimeout(connect, wait);
    };
  };

  connect();

  return () => {
    closed = true;
    if (timer) window.clearTimeout(timer);
    socket?.close();
  };
}
