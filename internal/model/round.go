package model

type RoundStatus string

const (
	RoundPending RoundStatus = "pending" // ainda não é a vez dela
	RoundOpen    RoundStatus = "open"    // rodada corrente, aceita placares
	RoundClosed  RoundStatus = "closed"  // encerrada
)

type Round struct {
	ID           int64
	TournamentID int64
	Number       int    // 1..N
	Label        string // "Oitavas", "Semifinal", "Final", ...
	Status       RoundStatus
	Matches      []*Match
}

// PendingMatches conta os confrontos que ainda não têm resultado.
func (r *Round) PendingMatches() int {
	n := 0
	for _, m := range r.Matches {
		if m.Status != MatchDone {
			n++
		}
	}
	return n
}

func (r *Round) IsComplete() bool { return r.PendingMatches() == 0 }

// MatchAtSlot localiza o confronto pelo seu slot_index.
func (r *Round) MatchAtSlot(slot int) *Match {
	for _, m := range r.Matches {
		if m.SlotIndex == slot {
			return m
		}
	}
	return nil
}

// FindLinked resolve um Link dentro de uma lista de rodadas.
func FindLinked(rounds []*Round, l *Link) *Match {
	if l == nil {
		return nil
	}
	for _, r := range rounds {
		if r.Number == l.Round {
			return r.MatchAtSlot(l.Slot)
		}
	}
	return nil
}

// Propagate empurra vencedor e perdedor de m para os confrontos ligados a ele.
//
// É genérico de propósito: qualquer formato de chaveamento que preencha
// WinnerTo/LoserTo reaproveita esta função em vez de escrever a sua própria.
func Propagate(rounds []*Round, m *Match) {
	if m.WinnerID != nil {
		if dst := FindLinked(rounds, m.WinnerTo); dst != nil {
			dst.SetPlayer(m.WinnerTo.Pos, *m.WinnerID)
		}
	}
	if m.LoserID != nil {
		if dst := FindLinked(rounds, m.LoserTo); dst != nil {
			dst.SetPlayer(m.LoserTo.Pos, *m.LoserID)
		}
	}
}
