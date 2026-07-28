// Package doubleelim implementa a dupla eliminação: quem perde uma vez cai para
// a chave dos perdedores, quem perde duas está fora.
//
// É o formato preferido em torneios de jogos de luta, porque um dia ruim não
// elimina alguém logo na estreia. Aproveita duas coisas desenhadas antes dele:
// o encaminhamento de perdedor por coordenada (Match.LoserTo, da etapa 1) e a
// seção que separa as duas chaves dentro da mesma rodada (da etapa 11).
package doubleelim

import (
	"fmt"
	"strings"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

const (
	FormatID = "double_elimination"

	// OptBracketReset liga o segundo jogo da grande final.
	OptBracketReset = "bracket_reset"

	MinParticipants = 3
	MaxParticipants = 64
)

func init() { bracket.Register(New()) }

type Engine struct{}

func New() *Engine { return &Engine{} }

func (e *Engine) Descriptor() bracket.Descriptor {
	return bracket.Descriptor{
		ID:         FormatID,
		Name:       "Dupla eliminação",
		Summary:    "Quem perde uma vez cai para a chave dos perdedores. Quem perde duas está fora.",
		MinPlayers: MinParticipants,
		MaxPlayers: MaxParticipants,
	}
}

func (e *Engine) Options() []bracket.OptionSpec {
	return []bracket.OptionSpec{{
		Key:     OptBracketReset,
		Label:   "Desempate na grande final",
		Type:    bracket.OptionBool,
		Default: true,
		Help: "Quem chega pela chave de cima ainda não perdeu. Se perder a grande final, " +
			"os dois ficam com uma derrota e um segundo jogo decide o título.",
	}}
}

func (e *Engine) ValidateSetup(s bracket.Setup) error {
	n := len(s.Participants)
	if n < MinParticipants {
		return fmt.Errorf("%w: a dupla eliminação precisa de pelo menos %d participantes",
			bracket.ErrInvalidSetup, MinParticipants)
	}
	if n > MaxParticipants {
		return fmt.Errorf("%w: o limite é de %d participantes", bracket.ErrInvalidSetup, MaxParticipants)
	}

	conhecidos := make(map[int64]bool, n)
	for _, p := range s.Participants {
		if p == nil {
			return fmt.Errorf("%w: participante nulo na lista", bracket.ErrInvalidSetup)
		}
		if strings.TrimSpace(p.Name) == "" {
			return fmt.Errorf("%w: há participante sem nome", bracket.ErrInvalidSetup)
		}
		if conhecidos[p.ID] {
			return fmt.Errorf("%w: participante repetido na lista (id %d)", bracket.ErrInvalidSetup, p.ID)
		}
		conhecidos[p.ID] = true
	}

	if len(s.Byes) > 0 {
		necessarios := bracket.ByesFor(n)
		if len(s.Byes) != necessarios {
			return fmt.Errorf("%w: com %d participantes são necessários %d byes, foram informados %d",
				bracket.ErrInvalidSetup, n, necessarios, len(s.Byes))
		}
		vistos := make(map[int64]bool, necessarios)
		for _, id := range s.Byes {
			if !conhecidos[id] {
				return fmt.Errorf("%w: bye informado para participante inexistente (id %d)", bracket.ErrInvalidSetup, id)
			}
			if vistos[id] {
				return fmt.Errorf("%w: o mesmo participante recebeu bye duas vezes (id %d)", bracket.ErrInvalidSetup, id)
			}
			vistos[id] = true
		}
	}
	return nil
}

// Hint pede os byes da chave dos vencedores, como no Mata-Mata. A chave dos
// perdedores se monta a partir de quem realmente perdeu, e não precisa de nada.
func (e *Engine) Hint(s bracket.Setup) (bracket.SetupHint, error) {
	if err := e.ValidateSetup(s); err != nil {
		return bracket.SetupHint{}, err
	}
	n := len(s.Participants)
	necessarios := bracket.ByesFor(n)

	sugeridos := make([]int64, 0, necessarios)
	if necessarios > 0 {
		ordem := append([]*model.Participant(nil), s.Participants...)
		bracket.Shuffle(ordem, s.Random())
		for i := 0; i < necessarios; i++ {
			sugeridos = append(sugeridos, ordem[i].ID)
		}
	}

	return bracket.SetupHint{
		TotalRounds:       rodadasDoApp(bracket.NextPow2(n)),
		FirstRoundMatches: bracket.NextPow2(n) / 2,
		ByesRequired:      necessarios,
		SuggestedByes:     sugeridos,
	}, nil
}

func (e *Engine) Build(s bracket.Setup) ([]*model.Round, error) {
	if err := e.ValidateSetup(s); err != nil {
		return nil, err
	}

	n := len(s.Participants)
	size := bracket.NextPow2(n)

	ordem := append([]*model.Participant(nil), s.Participants...)
	bracket.Shuffle(ordem, s.Random())

	comBye := s.Byes
	if len(comBye) == 0 {
		for i := 0; i < size-n; i++ {
			comBye = append(comBye, ordem[i].ID)
		}
	}
	isento := make(map[int64]bool, len(comBye))
	for _, id := range comBye {
		isento[id] = true
	}

	var isentos, jogando []*model.Participant
	for _, p := range ordem {
		if isento[p.ID] {
			isentos = append(isentos, p)
		} else {
			jogando = append(jogando, p)
		}
	}

	rounds := montarEsqueleto(size)
	primeira := rounds[0].Matches

	slot := 0
	for _, p := range isentos {
		primeira[slot].SetPlayer(1, p.ID)
		slot++
	}
	for i := 0; i+1 < len(jogando); i += 2 {
		primeira[slot].SetPlayer(1, jogando[i].ID)
		primeira[slot].SetPlayer(2, jogando[i+1].ID)
		slot++
	}

	numerarSeeds(s.Participants, primeira)

	rounds[0].Status = model.RoundOpen
	resolverAutomaticos(rounds)
	return rounds, nil
}

func numerarSeeds(todos []*model.Participant, primeira []*model.Match) {
	indice := make(map[int64]*model.Participant, len(todos))
	for _, p := range todos {
		indice[p.ID] = p
	}
	seed := 1
	for _, m := range primeira {
		for _, id := range m.PlayerIDs() {
			if p := indice[id]; p != nil {
				p.Seed = seed
				seed++
			}
		}
	}
}

func (e *Engine) ApplyResult(t *model.Tournament, matchID int64, sc model.Score) error {
	if t.Status == model.StatusFinished {
		return fmt.Errorf("%w: não é possível lançar placar", bracket.ErrFinished)
	}

	m, round := t.FindMatch(matchID)
	if m == nil {
		return fmt.Errorf("%w (id %d)", bracket.ErrMatchNotFound, matchID)
	}
	if round.Number != t.CurrentRound {
		return fmt.Errorf("%w: a %s não está aberta", bracket.ErrInvalidResult, round.Label)
	}
	if m.Kind == model.MatchBye {
		return fmt.Errorf("%w: confronto por bye não recebe placar", bracket.ErrInvalidResult)
	}
	if m.Status == model.MatchDone {
		return fmt.Errorf("%w: este confronto já foi encerrado", bracket.ErrInvalidResult)
	}
	if !m.HasBothPlayers() {
		return fmt.Errorf("%w: o confronto ainda aguarda a definição dos participantes", bracket.ErrInvalidResult)
	}
	if sc.Wins1 < 0 || sc.Wins2 < 0 {
		return fmt.Errorf("%w: o número de vitórias não pode ser negativo", bracket.ErrInvalidResult)
	}
	if sc.Wins1 == sc.Wins2 {
		return fmt.Errorf("%w: a dupla eliminação precisa de um vencedor", bracket.ErrDraw)
	}

	m.Score1, m.Score2 = sc.Wins1, sc.Wins2
	if sc.Wins1 > sc.Wins2 {
		m.WinnerID, m.LoserID = m.P1ID, m.P2ID
	} else {
		m.WinnerID, m.LoserID = m.P2ID, m.P1ID
	}
	m.Status = model.MatchDone

	// A regra do formato: sai quem perde a segunda vez.
	if derrotas(t, *m.LoserID) >= 2 {
		if perdedor := t.Participant(*m.LoserID); perdedor != nil {
			perdedor.Status = model.ParticipantEliminated
			perdedor.EliminatedInRound = round.Number
		}
	}

	model.Propagate(t.Rounds, m)
	// Um resultado pode revelar um bye lá embaixo: quando o confronto vizinho
	// da chave dos perdedores nunca vai receber ninguém.
	resolverAutomaticos(t.Rounds)
	return nil
}

func derrotas(t *model.Tournament, id int64) int {
	n := 0
	for _, r := range t.Rounds {
		for _, m := range r.Matches {
			if m.LoserID != nil && *m.LoserID == id {
				n++
			}
		}
	}
	return n
}

func (e *Engine) AdvanceRound(t *model.Tournament) error {
	if t.Status == model.StatusFinished {
		return fmt.Errorf("%w: nada a avançar", bracket.ErrFinished)
	}

	atual := t.CurrentRoundObj()
	if atual == nil {
		return fmt.Errorf("%w: rodada %d não existe", bracket.ErrRoundIncomplete, t.CurrentRound)
	}
	if pendentes := atual.PendingMatches(); pendentes > 0 {
		return fmt.Errorf("%w: ainda há %d confronto(s) sem resultado na %s",
			bracket.ErrRoundIncomplete, pendentes, atual.Label)
	}

	atual.Status = model.RoundClosed
	base := rodadasDoApp(bracket.NextPow2(len(t.Participants)))

	if atual.Number >= base {
		decisiva := atual.MatchAtSlot(0)

		// Só a grande final pode gerar desempate; o desempate em si decide.
		if atual.Number == base && precisaDesempate(t, decisiva) {
			nova := rodadaDeDesempate(atual.Number+1, decisiva)
			t.Rounds = append(t.Rounds, nova)
			t.CurrentRound = nova.Number
			t.PlannedRounds = nova.Number
			return nil
		}

		if decisiva != nil {
			t.ChampionID = decisiva.WinnerID
		}
		encerrar(t, atual.Number)
		return nil
	}

	proxima := t.RoundByNumber(atual.Number + 1)
	proxima.Status = model.RoundOpen
	t.CurrentRound = proxima.Number
	for _, m := range proxima.Matches {
		m.SyncStatus()
	}
	return nil
}

// precisaDesempate: quem veio da chave dos perdedores (lado 2) chegou com uma
// derrota; se vencer a grande final, os dois ficam empatados em derrotas e um
// segundo jogo decide.
func precisaDesempate(t *model.Tournament, grandeFinal *model.Match) bool {
	if !t.Options.Bool(OptBracketReset, true) {
		return false
	}
	if grandeFinal == nil || grandeFinal.WinnerID == nil || grandeFinal.P2ID == nil {
		return false
	}
	return *grandeFinal.WinnerID == *grandeFinal.P2ID
}

func rodadaDeDesempate(numero int, grandeFinal *model.Match) *model.Round {
	m := &model.Match{
		SlotIndex: 0,
		Kind:      model.MatchNormal,
		Status:    model.MatchWaiting,
		Section:   SecaoDesempate,
	}
	m.SetPlayer(1, *grandeFinal.P1ID)
	m.SetPlayer(2, *grandeFinal.P2ID)

	return &model.Round{
		Number:  numero,
		Label:   fmt.Sprintf("Rodada %d", numero),
		Status:  model.RoundOpen,
		Matches: []*model.Match{m},
	}
}

// encerrar fecha o torneio. Quem não é campeão está fora, inclusive quem chegou
// ao fim com uma derrota só.
func encerrar(t *model.Tournament, rodada int) {
	for _, p := range t.Participants {
		if t.ChampionID != nil && p.ID == *t.ChampionID {
			continue
		}
		if p.Status != model.ParticipantEliminated {
			p.Status = model.ParticipantEliminated
			p.EliminatedInRound = rodada
		}
	}
	t.Status = model.StatusFinished
}

// Standings devolve nil: aqui a classificação é o próprio chaveamento.
func (e *Engine) Standings(*model.Tournament) []bracket.Standing { return nil }

func (e *Engine) Progress(t *model.Tournament) bracket.Progress {
	total := rodadasDoApp(bracket.NextPow2(len(t.Participants)))
	if len(t.Rounds) > total {
		total = len(t.Rounds) // houve desempate na grande final
	}

	p := bracket.Progress{
		CurrentRound:   t.CurrentRound,
		TotalRounds:    total,
		Finished:       t.Status == model.StatusFinished,
		ChampionID:     t.ChampionID,
		TerminaEmFinal: true,
	}
	if atual := t.CurrentRoundObj(); atual != nil {
		p.RoundLabel = atual.Label
		p.MatchesTotal = len(atual.Matches)
		p.MatchesDone = p.MatchesTotal - atual.PendingMatches()
		p.RoundComplete = atual.IsComplete()
	}
	return p
}
