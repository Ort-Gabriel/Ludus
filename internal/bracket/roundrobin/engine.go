// Package roundrobin implementa o "todos contra todos": cada participante
// enfrenta todos os outros, ninguém é eliminado e vence quem somar mais pontos.
//
// É o oposto do Mata-Mata em quase tudo — aceita empate, não elimina, e termina
// numa tabela em vez de uma final — e usa a mesma estrutura de rodadas e
// confrontos.
package roundrobin

import (
	"fmt"
	"strings"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

const (
	FormatID = "round_robin"

	OptDoubleRound = "double_round"
	OptPointsWin   = "points_win"
	OptPointsDraw  = "points_draw"
	OptTiebreak    = "tiebreak"

	padraoPontosVitoria = 3
	padraoPontosEmpate  = 1

	MinParticipants = 3
	// O total de confrontos cresce com N²: 20 participantes já são 190
	// confrontos. Acima disso o formato deixa de caber num torneio real.
	MaxParticipants = 20
)

func init() { bracket.Register(New()) }

type Engine struct{}

func New() *Engine { return &Engine{} }

func (e *Engine) Descriptor() bracket.Descriptor {
	return bracket.Descriptor{
		ID:         FormatID,
		Name:       "Todos contra todos",
		Summary:    "Cada um enfrenta todos os outros. Ninguém é eliminado; vence quem somar mais pontos.",
		MinPlayers: MinParticipants,
		MaxPlayers: MaxParticipants,
	}
}

func (e *Engine) Options() []bracket.OptionSpec {
	return []bracket.OptionSpec{
		{
			Key:     OptDoubleRound,
			Label:   "Turno e returno",
			Type:    bracket.OptionBool,
			Default: false,
			Help:    "Cada dupla se enfrenta duas vezes, com os lados invertidos. Dobra o número de rodadas.",
		},
		{
			Key:     OptPointsWin,
			Label:   "Pontos por vitória",
			Type:    bracket.OptionInt,
			Default: padraoPontosVitoria,
			Min:     1,
			Max:     5,
		},
		{
			Key:     OptPointsDraw,
			Label:   "Pontos por empate",
			Type:    bracket.OptionInt,
			Default: padraoPontosEmpate,
			Min:     0,
			Max:     3,
		},
		{
			Key:     OptTiebreak,
			Label:   "Critério de desempate",
			Type:    bracket.OptionEnum,
			Default: DesempateSaldo,
			Choices: []bracket.Choice{
				{Value: DesempateSaldo, Label: "Saldo de vitórias"},
				{Value: DesempateConfronto, Label: "Confronto direto"},
				{Value: DesempateVitorias, Label: "Mais vitórias"},
			},
			Help: "Usado quando dois participantes terminam com a mesma pontuação.",
		},
	}
}

func (e *Engine) ValidateSetup(s bracket.Setup) error {
	n := len(s.Participants)
	if n < MinParticipants {
		return fmt.Errorf("%w: o todos contra todos precisa de pelo menos %d participantes",
			bracket.ErrInvalidSetup, MinParticipants)
	}
	if n > MaxParticipants {
		return fmt.Errorf("%w: o limite é de %d participantes — acima disso são confrontos demais para um torneio",
			bracket.ErrInvalidSetup, MaxParticipants)
	}

	vistos := make(map[int64]bool, n)
	for _, p := range s.Participants {
		if p == nil {
			return fmt.Errorf("%w: participante nulo na lista", bracket.ErrInvalidSetup)
		}
		if strings.TrimSpace(p.Name) == "" {
			return fmt.Errorf("%w: há participante sem nome", bracket.ErrInvalidSetup)
		}
		if vistos[p.ID] {
			return fmt.Errorf("%w: participante repetido na lista (id %d)", bracket.ErrInvalidSetup, p.ID)
		}
		vistos[p.ID] = true
	}

	if len(s.Byes) > 0 {
		return fmt.Errorf("%w: neste formato a folga é rotativa e não se escolhe quem passa sem jogar",
			bracket.ErrInvalidSetup)
	}
	if opt := s.Options.String(OptTiebreak, DesempateSaldo); !criterioValido(opt) {
		return fmt.Errorf("%w: critério de desempate desconhecido (%q)", bracket.ErrInvalidSetup, opt)
	}
	return nil
}

func criterioValido(c string) bool {
	switch c {
	case DesempateSaldo, DesempateConfronto, DesempateVitorias:
		return true
	}
	return false
}

// Hint não pede nada ao organizador: a folga do número ímpar é rotativa e
// resolvida pelo próprio método do círculo, então a tela de byes não aparece.
func (e *Engine) Hint(s bracket.Setup) (bracket.SetupHint, error) {
	if err := e.ValidateSetup(s); err != nil {
		return bracket.SetupHint{}, err
	}
	distribuicao := bracket.RodadasDoCirculo(len(s.Participants))
	if s.Options.Bool(OptDoubleRound, false) {
		distribuicao = append(distribuicao, distribuicao...)
	}
	return bracket.SetupHint{
		TotalRounds:       len(distribuicao),
		FirstRoundMatches: confrontosReais(distribuicao[0]),
		ByesRequired:      0,
	}, nil
}

func confrontosReais(rodada []bracket.Par) int {
	n := 0
	for _, p := range rodada {
		if p.A != bracket.Folga && p.B != bracket.Folga {
			n++
		}
	}
	return n
}

// Build monta todas as rodadas de uma vez. Ao contrário do Mata-Mata, não há
// slots vazios: todos os confrontos já nascem com os dois participantes.
func (e *Engine) Build(s bracket.Setup) ([]*model.Round, error) {
	if err := e.ValidateSetup(s); err != nil {
		return nil, err
	}

	ordem := append([]*model.Participant(nil), s.Participants...)
	bracket.Shuffle(ordem, s.Random())
	for i, p := range ordem {
		p.Seed = i + 1
	}

	distribuicao := bracket.RodadasDoCirculo(len(ordem))
	if s.Options.Bool(OptDoubleRound, false) {
		distribuicao = append(distribuicao, bracket.Inverter(distribuicao)...)
	}

	rounds := make([]*model.Round, 0, len(distribuicao))
	for i, pares := range distribuicao {
		r := &model.Round{
			Number: i + 1,
			// Sem "Semifinal" nem "Final": aqui as rodadas são só sequência,
			// e nomeá-las como fases eliminatórias seria mentira.
			Label:  fmt.Sprintf("Rodada %d", i+1),
			Status: model.RoundPending,
		}
		for slot, p := range pares {
			r.Matches = append(r.Matches, novoConfronto(ordem, slot, p))
		}
		rounds = append(rounds, r)
	}

	rounds[0].Status = model.RoundOpen
	return rounds, nil
}

func novoConfronto(ordem []*model.Participant, slot int, p bracket.Par) *model.Match {
	m := &model.Match{SlotIndex: slot, Kind: model.MatchNormal, Status: model.MatchWaiting}

	// Quem cai com o participante fantasma folga a rodada. Vira um confronto
	// já encerrado e sem vencedor: aparece na tela, mas não conta na tabela.
	switch {
	case p.A == bracket.Folga:
		m.Kind = model.MatchBye
		m.SetPlayer(1, ordem[p.B].ID)
		m.Status = model.MatchDone
	case p.B == bracket.Folga:
		m.Kind = model.MatchBye
		m.SetPlayer(1, ordem[p.A].ID)
		m.Status = model.MatchDone
	default:
		m.SetPlayer(1, ordem[p.A].ID)
		m.SetPlayer(2, ordem[p.B].ID)
	}
	return m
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
		return fmt.Errorf("%w: quem folga na rodada não tem placar a lançar", bracket.ErrInvalidResult)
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

	m.Score1, m.Score2 = sc.Wins1, sc.Wins2
	switch {
	case sc.Wins1 > sc.Wins2:
		m.WinnerID, m.LoserID = m.P1ID, m.P2ID
	case sc.Wins2 > sc.Wins1:
		m.WinnerID, m.LoserID = m.P2ID, m.P1ID
	default:
		// Empate é resultado válido aqui: ninguém vence e ninguém perde.
		m.WinnerID, m.LoserID = nil, nil
	}
	m.Status = model.MatchDone

	// Ninguém é eliminado: todos seguem ativos até o fim do torneio.
	return nil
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

	if atual.Number >= len(t.Rounds) {
		// O campeão é o líder da tabela, não o vencedor de um confronto.
		t.ChampionID = bracket.LiderIsolado(e.Standings(t), bracket.CompararPadrao)
		t.Status = model.StatusFinished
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

func (e *Engine) Standings(t *model.Tournament) []bracket.Standing {
	return classificar(t, t.Options)
}

func (e *Engine) Progress(t *model.Tournament) bracket.Progress {
	p := bracket.Progress{
		CurrentRound: t.CurrentRound,
		TotalRounds:  len(t.Rounds),
		Finished:     t.Status == model.StatusFinished,
		ChampionID:   t.ChampionID,
	}
	if atual := t.CurrentRoundObj(); atual != nil {
		p.RoundLabel = atual.Label
		p.MatchesTotal = len(atual.Matches)
		p.MatchesDone = p.MatchesTotal - atual.PendingMatches()
		p.RoundComplete = atual.IsComplete()
	}
	return p
}
