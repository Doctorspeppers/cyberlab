package capture

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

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

// classifyPacket extrai origem, destino, portas e protocolo de um pacote já
// decodificado. Usado tanto pela agregação de fluxos quanto pela listagem de
// pacotes — as duas leem o mesmo tipo de informação, só organizam diferente.
// ok é falso quando o pacote não tem camada de rede reconhecível.
func classifyPacket(pkt gopacket.Packet) (srcIP, dstIP string, srcPort, dstPort int, proto string, ok bool) {
	net := pkt.NetworkLayer()
	if net == nil {
		return "", "", 0, 0, "", false
	}
	flow := net.NetworkFlow()
	srcIP, dstIP = flow.Src().String(), flow.Dst().String()
	proto = "outro"

	switch {
	case pkt.Layer(layers.LayerTypeTCP) != nil:
		tcp := pkt.Layer(layers.LayerTypeTCP).(*layers.TCP)
		proto, srcPort, dstPort = "tcp", int(tcp.SrcPort), int(tcp.DstPort)
	case pkt.Layer(layers.LayerTypeUDP) != nil:
		udp := pkt.Layer(layers.LayerTypeUDP).(*layers.UDP)
		proto, srcPort, dstPort = "udp", int(udp.SrcPort), int(udp.DstPort)
	case pkt.Layer(layers.LayerTypeICMPv4) != nil:
		proto = "icmp"
	}
	return srcIP, dstIP, srcPort, dstPort, proto, true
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
		srcIP, dstIP, srcPort, dstPort, proto, ok := classifyPacket(pkt)
		if !ok {
			continue // sem camada de rede, não dá pra montar um fluxo útil
		}
		k := flowKey{srcIP: srcIP, dstIP: dstIP, srcPort: srcPort, dstPort: dstPort, proto: proto}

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

// Packet é um pacote individual, com hexdump e o detalhe de cada camada
// decodificada — o detalhe por trás de um fluxo agregado.
type Packet struct {
	Index     int    `json:"index"`
	Timestamp string `json:"timestamp"`
	SrcIP     string `json:"src_ip"`
	DstIP     string `json:"dst_ip"`
	SrcPort   int    `json:"src_port,omitempty"`
	DstPort   int    `json:"dst_port,omitempty"`
	Protocol  string `json:"protocol"`
	Length    int    `json:"length"`
	Hex       string `json:"hex"`
	// Details lista os campos de cada camada decodificada (link, IP,
	// TCP/UDP/ICMP) — o gopacket já faz essa decodificação pra classificar o
	// pacote; isto só expõe o que já estava calculado, sem re-parsear nada.
	Details string `json:"details"`
}

// maxPacketsReturned é o teto de pacotes devolvidos por captura. Uma
// captura de até 10 minutos numa aula não deveria chegar perto disso; se
// chegar, o response sinaliza truncated em vez de crescer sem limite.
const maxPacketsReturned = 2000

// hexdump formata bytes no jeito clássico: offset, 16 bytes em hex, coluna
// ASCII — o mesmo formato de `hexdump -C`.
func hexdump(data []byte) string {
	var b strings.Builder
	for i := 0; i < len(data); i += 16 {
		end := min(i+16, len(data))
		chunk := data[i:end]

		fmt.Fprintf(&b, "%08x  ", i)
		for j := 0; j < 16; j++ {
			if j < len(chunk) {
				fmt.Fprintf(&b, "%02x ", chunk[j])
			} else {
				b.WriteString("   ")
			}
			if j == 7 {
				b.WriteByte(' ')
			}
		}
		b.WriteString(" |")
		for _, c := range chunk {
			if c >= 32 && c < 127 {
				b.WriteByte(c)
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteString("|\n")
	}
	return b.String()
}

// parsePackets lê um pcap e devolve cada pacote individualmente, com
// hexdump. truncated vem true quando maxPacketsReturned foi atingido antes
// do fim do arquivo.
func parsePackets(r io.Reader) (packets []Packet, truncated bool, err error) {
	pr, err := pcapgo.NewReader(r)
	if err != nil {
		return nil, false, fmt.Errorf("interpretar pcap: %w", err)
	}
	// Inicializado vazio, não nil: uma captura sem pacote nenhum deve
	// responder "packets": [], não "packets": null — o cliente já assume
	// que pode chamar métodos de array direto no resultado.
	packets = []Packet{}

	for i := 0; ; i++ {
		data, ci, err := pr.ReadPacketData()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, fmt.Errorf("ler pacote do pcap: %w", err)
		}

		if len(packets) >= maxPacketsReturned {
			truncated = true
			break
		}

		pkt := gopacket.NewPacket(data, pr.LinkType(), gopacket.NoCopy)
		srcIP, dstIP, srcPort, dstPort, proto, ok := classifyPacket(pkt)
		if !ok {
			continue
		}

		packets = append(packets, Packet{
			Index:     i,
			Timestamp: ci.Timestamp.Format(time.RFC3339Nano),
			SrcIP:     srcIP,
			DstIP:     dstIP,
			SrcPort:   srcPort,
			DstPort:   dstPort,
			Protocol:  proto,
			Length:    len(data),
			Hex:       hexdump(data),
			Details:   pkt.String(),
		})
	}
	return packets, truncated, nil
}

// Packets lê o pcap de uma captura e devolve cada pacote, com hexdump —
// o detalhe por trás de um fluxo, pra quem clicar nele.
func (m *Manager) Packets(ctx context.Context, id string) ([]Packet, bool, error) {
	rc, err := m.Download(ctx, id)
	if err != nil {
		return nil, false, err
	}
	defer rc.Close()
	return parsePackets(rc)
}
