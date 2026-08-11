package capture

import (
	"context"
	"fmt"
	"io"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
)

// Flow resume uma conversa observada numa captura: quem falou com quem, em
// que porta, quantos bytes.
type Flow struct {
	SrcIP    string `json:"src_ip"`
	DstIP    string `json:"dst_ip"`
	SrcPort  int    `json:"src_port,omitempty"`
	DstPort  int    `json:"dst_port,omitempty"`
	Protocol string `json:"protocol"`
	Packets  int    `json:"packets"`
	Bytes    int64  `json:"bytes"`
}

type flowKey struct {
	srcIP, dstIP     string
	srcPort, dstPort int
	proto            string
}

// parseFlows lê um pcap e agrega por (origem, destino, portas, protocolo) —
// puro Go via gopacket/pcapgo, sem depender de tshark/libpcap externos.
func parseFlows(r io.Reader) ([]Flow, error) {
	pr, err := pcapgo.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("interpretar pcap: %w", err)
	}

	agg := map[flowKey]*Flow{}

	for {
		data, _, err := pr.ReadPacketData()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ler pacote do pcap: %w", err)
		}

		pkt := gopacket.NewPacket(data, pr.LinkType(), gopacket.NoCopy)

		net := pkt.NetworkLayer()
		if net == nil {
			continue // sem camada de rede, não dá pra montar um fluxo útil
		}
		flow := net.NetworkFlow()
		k := flowKey{srcIP: flow.Src().String(), dstIP: flow.Dst().String(), proto: "outro"}

		switch {
		case pkt.Layer(layers.LayerTypeTCP) != nil:
			tcp := pkt.Layer(layers.LayerTypeTCP).(*layers.TCP)
			k.proto, k.srcPort, k.dstPort = "tcp", int(tcp.SrcPort), int(tcp.DstPort)
		case pkt.Layer(layers.LayerTypeUDP) != nil:
			udp := pkt.Layer(layers.LayerTypeUDP).(*layers.UDP)
			k.proto, k.srcPort, k.dstPort = "udp", int(udp.SrcPort), int(udp.DstPort)
		case pkt.Layer(layers.LayerTypeICMPv4) != nil:
			k.proto = "icmp"
		}

		f, ok := agg[k]
		if !ok {
			f = &Flow{SrcIP: k.srcIP, DstIP: k.dstIP, SrcPort: k.srcPort, DstPort: k.dstPort, Protocol: k.proto}
			agg[k] = f
		}
		f.Packets++
		f.Bytes += int64(len(data))
	}

	out := make([]Flow, 0, len(agg))
	for _, f := range agg {
		out = append(out, *f)
	}
	return out, nil
}

// Flows lê o pcap de uma captura e devolve os fluxos agregados.
func (m *Manager) Flows(ctx context.Context, id string) ([]Flow, error) {
	rc, err := m.Download(ctx, id)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return parseFlows(rc)
}
