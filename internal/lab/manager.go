package lab

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// ErrQuotaExceeded é devolvido quando o usuário já atingiu seu teto de labs
// ativos.
var ErrQuotaExceeded = errors.New("quota de labs ativos atingida")

// Manager amarra catálogo, Docker e banco. É o ponto de entrada de tudo que
// mexe no ciclo de vida de um lab — a CLI e a API passam por aqui, para que a
// quota e o registro nunca sejam contornados.
type Manager struct {
	Catalog     *Catalog
	Provisioner *Provisioner
	Store       *store.Store
	Log         *slog.Logger

	// AfterDestroy roda depois de o lab sair do Docker, para limpezas que
	// este pacote não pode fazer sozinho — hoje, o registro de exposições e a
	// configuração do Traefik.
	//
	// É um gancho, e não uma dependência direta, porque o pacote de exposição
	// já depende deste: chamá-lo daqui fecharia um ciclo de importação.
	AfterDestroy func(ctx context.Context, labID string) error
}

// TestLabTTLHours é o TTL de um lab de teste (ver CreateTest) — curto o
// bastante para o reaper (varre a cada 5min) limpar logo, já que existe só
// pra um instrutor conferir um rascunho antes de publicar.
const TestLabTTLHours = 1

// Create provisiona um lab para um usuário a partir de um template do
// catálogo, pelo nome, respeitando a quota dele.
func (m *Manager) Create(ctx context.Context, templateName, ownerID string) (*Provisioned, error) {
	tmpl, err := m.Catalog.Get(templateName)
	if err != nil {
		return nil, err
	}
	return m.create(ctx, tmpl, ownerID, store.LabKindNormal)
}

// CreateTest provisiona um lab de teste a partir de um *Template resolvido
// diretamente — sem passar pelo catálogo. É o que o editor de cenários (fase
// 15) usa pra testar um rascunho antes de publicar: o template nunca precisa
// estar no catálogo pra isto funcionar. Ganha TTL curto e a marca "test".
func (m *Manager) CreateTest(ctx context.Context, tmpl *Template, ownerID string) (*Provisioned, error) {
	return m.create(ctx, tmpl, ownerID, store.LabKindTest)
}

func (m *Manager) create(ctx context.Context, tmpl *Template, ownerID, kind string) (*Provisioned, error) {
	owner, err := m.Store.GetUser(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("carregar dono do lab: %w", err)
	}
	if owner.Disabled {
		return nil, fmt.Errorf("conta %s está desativada", owner.Email)
	}

	// Instrutor não tem teto: é ele quem prepara os cenários da aula (e é o
	// único que chega em CreateTest).
	if !owner.IsInstructor() {
		active, err := m.Store.CountActiveLabsByOwner(ctx, ownerID)
		if err != nil {
			return nil, err
		}
		if active >= owner.MaxLabs {
			return nil, fmt.Errorf("%w: %d de %d em uso", ErrQuotaExceeded, active, owner.MaxLabs)
		}
	}

	prov, err := m.Provisioner.Provision(ctx, ProvisionRequest{Template: tmpl, OwnerID: ownerID})
	if err != nil {
		return nil, err
	}

	ttl := tmpl.TTLHours
	if kind == store.LabKindTest {
		ttl = TestLabTTLHours
	}

	// O provisionamento no Docker já terminou; se o registro falhar aqui,
	// sobram containers sem dono no banco. Desfazer é mais seguro que
	// deixar órfãos consumindo o VPS.
	rec := store.Lab{
		ID:       prov.LabID,
		Slug:     prov.Slug,
		OwnerID:  ownerID,
		Template: tmpl.Name,
		Status:   store.LabRunning,
		Kind:     kind,
		TTLHours: ttl,
	}
	if err := m.Store.CreateLab(ctx, rec); err != nil {
		if dErr := m.Provisioner.Destroy(context.WithoutCancel(ctx), prov.LabID); dErr != nil {
			m.Log.Error("lab provisionado mas não registrado, e a limpeza falhou",
				"lab", prov.Slug, "error", dErr)
		}
		return nil, err
	}

	return prov, nil
}

// Destroy remove o lab do Docker e encerra seu registro. É idempotente.
func (m *Manager) Destroy(ctx context.Context, labID string) error {
	// Marcar antes de mexer no Docker: se o processo morrer no meio, o
	// estado no banco já indica que este lab estava sendo removido.
	if err := m.Store.UpdateLabStatus(ctx, labID, store.LabDestroying); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}

	if err := m.Provisioner.Destroy(ctx, labID); err != nil {
		if sErr := m.Store.UpdateLabStatus(ctx, labID, store.LabFailed); sErr != nil {
			m.Log.Error("falha ao registrar erro de destruição", "lab", labID, "error", sErr)
		}
		return err
	}

	if m.AfterDestroy != nil {
		// Uma falha aqui deixa lixo de configuração, não containers no ar;
		// registrar e seguir é melhor que abortar a destruição pela metade.
		if err := m.AfterDestroy(ctx, labID); err != nil {
			m.Log.Error("limpeza pós-destruição", "lab", labID, "error", err)
		}
	}

	return m.Store.MarkDestroyed(ctx, labID)
}

// Topology devolve o estado observado de um lab.
func (m *Manager) Topology(ctx context.Context, labID string) (*Topology, error) {
	return m.Provisioner.Inspect(ctx, labID)
}

// CanAccess informa se o usuário pode operar o lab. Instrutor alcança
// qualquer lab; aluno, apenas os próprios.
func (m *Manager) CanAccess(ctx context.Context, userID, labID string) (bool, error) {
	user, err := m.Store.GetUser(ctx, userID)
	if err != nil {
		return false, err
	}
	if user.IsInstructor() {
		return true, nil
	}

	l, err := m.Store.GetLab(ctx, labID)
	if err != nil {
		return false, err
	}
	return l.OwnerID == userID, nil
}
