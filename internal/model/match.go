package model

type MatchStatus string

const (
	// MatchWaiting: ainda falta alguém chegar da rodada anterior.
	MatchWaiting MatchStatus = "waiting"
	// MatchReady: os dois participantes estão definidos e o placar pode ser lançado.
	MatchReady MatchStatus = "ready"
	// MatchDone: resultado registrado (ou bye resolvido).
	MatchDone MatchStatus = "done"
)

type MatchKind string

const (
	MatchNormal MatchKind = "normal"
	// MatchBye: participante sem adversário, avança sem jogar.
	MatchBye MatchKind = "bye"
	// MatchThirdPlace: disputa entre os perdedores da semifinal.
	MatchThirdPlace MatchKind = "third_place"
)

// Link aponta para uma posição do chaveamento por COORDENADA
// (rodada, slot, lado) em vez de por ID de confronto.
//
// Isso é deliberado: o motor de chaveamento é puro e monta a estrutura antes de
// qualquer coisa ser gravada no banco, então ainda não existem IDs para
// referenciar. Coordenadas também descrevem qualquer topologia de chaveamento —
// inclusive a chave de perdedores de uma Dupla Eliminação futura.
type Link struct {
	Round int // número da rodada de destino
	Slot  int // slot_index dentro da rodada
	Pos   int // 1 ou 2
}

// Score é o placar livre de um confronto: vitórias de cada lado.
type Score struct {
	Wins1 int
	Wins2 int
}

type Match struct {
	ID        int64
	RoundID   int64
	SlotIndex int
	Kind      MatchKind
	Status    MatchStatus

	// Section agrupa confrontos de contextos diferentes dentro da mesma rodada:
	// "Chave dos perdedores", "Grupo B", "Disputa de 3º lugar". Vazio quando a
	// rodada é homogênea e não há o que distinguir.
	//
	// É só apresentação — o encaminhamento continua sendo feito por Link.
	Section string

	P1ID *int64 // nil = slot ainda não preenchido
	P2ID *int64

	Score1 int
	Score2 int

	WinnerID *int64
	LoserID  *int64

	WinnerTo *Link // para onde vai quem vence
	LoserTo  *Link // para onde vai quem perde (hoje: disputa de 3º lugar)
}

func (m *Match) HasBothPlayers() bool { return m.P1ID != nil && m.P2ID != nil }

func (m *Match) SetPlayer(pos int, id int64) {
	switch pos {
	case 1:
		m.P1ID = Ptr(id)
	case 2:
		m.P2ID = Ptr(id)
	default:
		return
	}
	m.SyncStatus()
}

// SyncStatus recalcula o status a partir dos slots preenchidos.
// Confrontos já encerrados não são tocados.
func (m *Match) SyncStatus() {
	if m.Status == MatchDone {
		return
	}
	if m.HasBothPlayers() {
		m.Status = MatchReady
		return
	}
	m.Status = MatchWaiting
}

// PlayerIDs devolve os participantes presentes, ignorando slots vazios.
func (m *Match) PlayerIDs() []int64 {
	out := make([]int64, 0, 2)
	if m.P1ID != nil {
		out = append(out, *m.P1ID)
	}
	if m.P2ID != nil {
		out = append(out, *m.P2ID)
	}
	return out
}
