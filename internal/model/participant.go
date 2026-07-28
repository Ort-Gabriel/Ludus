package model

import "strings"

type ParticipantStatus string

const (
	ParticipantActive     ParticipantStatus = "active"
	ParticipantEliminated ParticipantStatus = "eliminated"
)

// Participant é uma pessoa inscrita no torneio.
//
// O MVP trabalha só com pessoas; se um dia existirem times, esta struct ganha
// um Kind e uma lista de integrantes sem que o motor de chaveamento mude.
type Participant struct {
	ID           int64
	TournamentID int64
	Name         string
	Nickname     string
	// Seed é a posição sorteada no chaveamento (1 = primeiro slot da rodada 1).
	Seed              int
	Status            ParticipantStatus
	EliminatedInRound int // 0 enquanto não for eliminado
}

// Display é o nome curto usado nas telas: apelido quando existir.
func (p *Participant) Display() string {
	if s := strings.TrimSpace(p.Nickname); s != "" {
		return s
	}
	return strings.TrimSpace(p.Name)
}

func (p *Participant) IsActive() bool { return p.Status != ParticipantEliminated }
