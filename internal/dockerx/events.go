package dockerx

import (
	"context"

	"github.com/docker/docker/api/types/events"
)

// Event é um acontecimento no daemon relativo a um objeto da plataforma,
// reduzido ao que interessa ao CyberLab.
type Event struct {
	// Type é o tipo do objeto: "container" ou "network".
	Type string
	// Action é o que aconteceu: "start", "die", "destroy", "connect"...
	Action string
	// ActorID é o ID do container ou da rede.
	ActorID string
	// LabID e Node vêm das labels, quando presentes.
	LabID string
	Node  string
	// Attributes traz as demais labels e atributos do evento.
	Attributes map[string]string
}

// WatchEvents assina o stream de eventos do daemon, já filtrado para objetos
// gerenciados pela plataforma. Os canais fecham quando ctx é cancelado.
//
// O filtro por label é feito pelo próprio daemon: eventos de containers de
// outros projetos no mesmo host nunca chegam aqui.
func (c *Client) WatchEvents(ctx context.Context) (<-chan Event, <-chan error) {
	msgs, errs := c.API.Events(ctx, events.ListOptions{Filters: ManagedFilter()})

	out := make(chan Event)
	outErr := make(chan error, 1)

	go func() {
		defer close(out)
		defer close(outErr)

		for {
			select {
			case <-ctx.Done():
				return

			case err, ok := <-errs:
				if !ok {
					return
				}
				if err != nil && ctx.Err() == nil {
					outErr <- err
				}
				return

			case msg, ok := <-msgs:
				if !ok {
					return
				}
				select {
				case out <- toEvent(msg):
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return out, outErr
}

func toEvent(m events.Message) Event {
	attrs := m.Actor.Attributes
	if attrs == nil {
		attrs = map[string]string{}
	}
	return Event{
		Type:       string(m.Type),
		Action:     string(m.Action),
		ActorID:    m.Actor.ID,
		LabID:      attrs[LabelLabID],
		Node:       attrs[LabelNode],
		Attributes: attrs,
	}
}
