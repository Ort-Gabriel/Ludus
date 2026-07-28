// Package singleelim implementa o Mata-Mata: confronto direto, quem vence
// avança e quem perde está eliminado.
//
// É o primeiro formato do app e serve de referência para os próximos: tudo que
// é específico do Mata-Mata mora aqui dentro.
package singleelim

import (
	"fmt"
	"strings"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

const (
	FormatID = "single_elimination"

	// OptThirdPlace liga a disputa de 3º lugar entre os perdedores da semifinal.
	OptThirdPlace = "third_place"

	MinParticipants = 2
	MaxParticipants = 128
)

func init() { bracket.Register(New()) }

type Engine struct{}

func New() *Engine { return &Engine{} }

func (e *Engine) Descriptor() bracket.Descriptor {
	return bracket.Descriptor{
		ID:         FormatID,
		Name:       "Mata-Mata",
		Summary:    "Confronto direto. Quem vence avança, quem perde está eliminado.",
		MinPlayers: MinParticipants,
		MaxPlayers: MaxParticipants,
	}
}

func (e *Engine) Options() []bracket.OptionSpec {
	return []bracket.OptionSpec{{
		Key:     OptThirdPlace,
		Label:   "Disputar 3º lugar",
		Type:    bracket.OptionBool,
		Default: false,
		Help:    "Cria um confronto extra entre os dois perdedores da semifinal. Exige pelo menos 4 participantes.",
	}}
}

func (e *Engine) ValidateSetup(s bracket.Setup) error {
	n := len(s.Participants)
	if n < MinParticipants {
		return fmt.Errorf("%w: o Mata-Mata precisa de pelo menos %d participantes", bracket.ErrInvalidSetup, MinParticipants)
	}
	if n > MaxParticipants {
		return fmt.Errorf("%w: o limite é de %d participantes", bracket.ErrInvalidSetup, MaxParticipants)
	}

	known := make(map[int64]bool, n)
	for _, p := range s.Participants {
		if p == nil {
			return fmt.Errorf("%w: participante nulo na lista", bracket.ErrInvalidSetup)
		}
		if strings.TrimSpace(p.Name) == "" {
			return fmt.Errorf("%w: há participante sem nome", bracket.ErrInvalidSetup)
		}
		if known[p.ID] {
			return fmt.Errorf("%w: participante repetido na lista (id %d)", bracket.ErrInvalidSetup, p.ID)
		}
		known[p.ID] = true
	}

	if s.Options.Bool(OptThirdPlace, false) && n < 4 {
		return fmt.Errorf("%w: a disputa de 3º lugar exige pelo menos 4 participantes", bracket.ErrInvalidSetup)
	}

	if len(s.Byes) > 0 {
		need := bracket.ByesFor(n)
		if len(s.Byes) != need {
			return fmt.Errorf("%w: com %d participantes são necessários %d byes, foram informados %d",
				bracket.ErrInvalidSetup, n, need, len(s.Byes))
		}
		seen := make(map[int64]bool, need)
		for _, id := range s.Byes {
			if !known[id] {
				return fmt.Errorf("%w: bye informado para participante inexistente (id %d)", bracket.ErrInvalidSetup, id)
			}
			if seen[id] {
				return fmt.Errorf("%w: o mesmo participante recebeu bye duas vezes (id %d)", bracket.ErrInvalidSetup, id)
			}
			seen[id] = true
		}
	}
	return nil
}

func (e *Engine) Hint(s bracket.Setup) (bracket.SetupHint, error) {
	if err := e.ValidateSetup(s); err != nil {
		return bracket.SetupHint{}, err
	}
	n := len(s.Participants)
	need := bracket.ByesFor(n)

	suggested := make([]int64, 0, need)
	if need > 0 {
		order := append([]*model.Participant(nil), s.Participants...)
		bracket.Shuffle(order, s.Random())
		for i := 0; i < need; i++ {
			suggested = append(suggested, order[i].ID)
		}
	}

	return bracket.SetupHint{
		TotalRounds:       bracket.RoundsFor(n),
		FirstRoundMatches: bracket.NextPow2(n) / 2,
		ByesRequired:      need,
		SuggestedByes:     suggested,
	}, nil
}

// Build monta o chaveamento completo de uma vez: todas as rodadas, com os slots
// das rodadas futuras vazios e já ligados por WinnerTo.
//
// A rodada 1 sempre tem NextPow2(n)/2 confrontos. Quem recebe bye ocupa um
// confronto sozinho — que nasce resolvido e propaga o participante para a
// rodada 2. Tratar bye como "confronto de um jogador só" (em vez de "menos
// confrontos na rodada 1") mantém a aritmética do chaveamento uniforme.
func (e *Engine) Build(s bracket.Setup) ([]*model.Round, error) {
	if err := e.ValidateSetup(s); err != nil {
		return nil, err
	}

	n := len(s.Participants)
	size := bracket.NextPow2(n)
	totalRounds := bracket.RoundsFor(n)

	order := append([]*model.Participant(nil), s.Participants...)
	bracket.Shuffle(order, s.Random())

	byeIDs := s.Byes
	if len(byeIDs) == 0 {
		for i := 0; i < size-n; i++ {
			byeIDs = append(byeIDs, order[i].ID)
		}
	}
	hasBye := make(map[int64]bool, len(byeIDs))
	for _, id := range byeIDs {
		hasBye[id] = true
	}

	var withBye, playing []*model.Participant
	for _, p := range order {
		if hasBye[p.ID] {
			withBye = append(withBye, p)
		} else {
			playing = append(playing, p)
		}
	}

	rounds := bracket.EsqueletoEliminatorio(size, 1)
	first := rounds[0].Matches

	slot := 0
	for _, p := range withBye {
		first[slot].Kind = model.MatchBye
		first[slot].SetPlayer(1, p.ID)
		slot++
	}
	for i := 0; i+1 < len(playing); i += 2 {
		first[slot].SetPlayer(1, playing[i].ID)
		first[slot].SetPlayer(2, playing[i+1].ID)
		slot++
	}

	if s.Options.Bool(OptThirdPlace, false) && totalRounds >= 2 {
		bracket.AnexarDisputaDeTerceiro(rounds)
	}

	assignSeeds(s.Participants, first)

	rounds[0].Status = model.RoundOpen

	// Byes nascem resolvidos: não há placar a lançar, o participante já sobe.
	for _, m := range first {
		if m.Kind == model.MatchBye && m.P1ID != nil {
			m.WinnerID = m.P1ID
			m.Status = model.MatchDone
			model.Propagate(rounds, m)
		}
	}

	return rounds, nil
}

// assignSeeds numera os participantes na ordem em que aparecem no chaveamento,
// para que a tela possa exibir "1", "2", ... de cima para baixo.
func assignSeeds(all []*model.Participant, first []*model.Match) {
	index := make(map[int64]*model.Participant, len(all))
	for _, p := range all {
		index[p.ID] = p
	}
	seed := 1
	for _, m := range first {
		for _, id := range m.PlayerIDs() {
			if p := index[id]; p != nil {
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
		return fmt.Errorf("%w: o Mata-Mata precisa de um vencedor", bracket.ErrDraw)
	}

	m.Score1, m.Score2 = sc.Wins1, sc.Wins2
	if sc.Wins1 > sc.Wins2 {
		m.WinnerID, m.LoserID = m.P1ID, m.P2ID
	} else {
		m.WinnerID, m.LoserID = m.P2ID, m.P1ID
	}
	m.Status = model.MatchDone

	// Na disputa de 3º lugar os dois já foram eliminados na semifinal.
	if m.Kind != model.MatchThirdPlace {
		if loser := t.Participant(*m.LoserID); loser != nil {
			loser.Status = model.ParticipantEliminated
			loser.EliminatedInRound = round.Number
		}
	}

	model.Propagate(t.Rounds, m)
	return nil
}

func (e *Engine) AdvanceRound(t *model.Tournament) error {
	if t.Status == model.StatusFinished {
		return fmt.Errorf("%w: nada a avançar", bracket.ErrFinished)
	}

	cur := t.CurrentRoundObj()
	if cur == nil {
		return fmt.Errorf("%w: rodada %d não existe", bracket.ErrRoundIncomplete, t.CurrentRound)
	}
	if pending := cur.PendingMatches(); pending > 0 {
		return fmt.Errorf("%w: ainda há %d confronto(s) sem resultado na %s", bracket.ErrRoundIncomplete, pending, cur.Label)
	}

	cur.Status = model.RoundClosed

	if cur.Number >= len(t.Rounds) {
		if final := cur.MatchAtSlot(0); final != nil {
			t.ChampionID = final.WinnerID
		}
		t.Status = model.StatusFinished
		return nil
	}

	next := t.RoundByNumber(cur.Number + 1)
	next.Status = model.RoundOpen
	t.CurrentRound = next.Number
	for _, m := range next.Matches {
		m.SyncStatus()
	}
	return nil
}

// Standings devolve nil: no Mata-Mata a classificação é o próprio chaveamento, e
// a tela de tabela não aparece.
func (e *Engine) Standings(*model.Tournament) []bracket.Standing { return nil }

func (e *Engine) Progress(t *model.Tournament) bracket.Progress {
	p := bracket.Progress{
		CurrentRound:   t.CurrentRound,
		TotalRounds:    len(t.Rounds),
		Finished:       t.Status == model.StatusFinished,
		ChampionID:     t.ChampionID,
		TerminaEmFinal: true,
	}
	if cur := t.CurrentRoundObj(); cur != nil {
		p.RoundLabel = cur.Label
		p.MatchesTotal = len(cur.Matches)
		p.MatchesDone = p.MatchesTotal - cur.PendingMatches()
		p.RoundComplete = cur.IsComplete()
	}
	return p
}
