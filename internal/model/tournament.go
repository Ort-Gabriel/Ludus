package model

import "time"

type Status string

const (
	StatusDraft      Status = "draft"       // criado, chaveamento ainda não montado
	StatusInProgress Status = "in_progress" // rodadas em andamento
	StatusFinished   Status = "finished"    // campeão definido
)

// Tournament é a raiz de agregação: carregar um torneio traz participantes,
// rodadas e confrontos juntos. O volume é pequeno (dezenas de registros), então
// vale a simplicidade de trabalhar com o objeto inteiro em memória.
type Tournament struct {
	ID           int64
	Name         string
	FormatID     string // id do motor de chaveamento, ex: "single_elimination"
	Options      Options
	Status       Status
	CurrentRound int
	// PlannedRounds é quantas rodadas o torneio terá ao todo, definido na
	// criação. Em formatos que montam tudo de uma vez é igual a len(Rounds);
	// no suíço, que cria uma rodada por vez, é maior enquanto o torneio corre.
	//
	// Existe para que o histórico não diga "rodada 2 de 2" num torneio de três.
	// Zero em torneios criados antes deste campo existir.
	PlannedRounds int
	ChampionID    *int64
	CreatedAt     time.Time
	FinishedAt    *time.Time

	Participants []*Participant
	Rounds       []*Round
}

func (t *Tournament) Participant(id int64) *Participant {
	for _, p := range t.Participants {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// DisplayOf resolve o nome de exibição de um participante, tolerando nil.
func (t *Tournament) DisplayOf(id *int64) string {
	if id == nil {
		return ""
	}
	if p := t.Participant(*id); p != nil {
		return p.Display()
	}
	return ""
}

func (t *Tournament) RoundByNumber(n int) *Round {
	for _, r := range t.Rounds {
		if r.Number == n {
			return r
		}
	}
	return nil
}

func (t *Tournament) CurrentRoundObj() *Round { return t.RoundByNumber(t.CurrentRound) }

// FindMatch devolve o confronto e a rodada a que ele pertence.
func (t *Tournament) FindMatch(id int64) (*Match, *Round) {
	for _, r := range t.Rounds {
		for _, m := range r.Matches {
			if m.ID == id {
				return m, r
			}
		}
	}
	return nil, nil
}

func (t *Tournament) TotalRounds() int { return len(t.Rounds) }

// ActiveParticipants são os que ainda não foram eliminados.
func (t *Tournament) ActiveParticipants() []*Participant {
	out := make([]*Participant, 0, len(t.Participants))
	for _, p := range t.Participants {
		if p.IsActive() {
			out = append(out, p)
		}
	}
	return out
}
