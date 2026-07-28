// Package swiss implementa o sistema suíço: um número fixo de rodadas em que
// cada participante enfrenta quem tem pontuação parecida com a sua.
//
// Ninguém é eliminado e ninguém repete adversário. É o primeiro formato do app
// em que as rodadas **nascem durante o torneio**: só dá para saber os pares da
// rodada seguinte depois que a atual termina.
package swiss

import (
	"fmt"
	"strings"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

const (
	FormatID = "swiss"

	OptRounds     = "rounds"
	OptPointsWin  = "points_win"
	OptPointsDraw = "points_draw"
	OptTiebreak   = "tiebreak"

	// A pontuação padrão é 2/1/0 e não 1/0,5/0 do xadrez porque a tabela
	// trabalha com inteiros. A ordem que ela produz é exatamente a mesma.
	padraoPontosVitoria = 2
	padraoPontosEmpate  = 1

	MinParticipants = 4
	MaxParticipants = 64
)

func init() { bracket.Register(New()) }

type Engine struct{}

func New() *Engine { return &Engine{} }

func (e *Engine) Descriptor() bracket.Descriptor {
	return bracket.Descriptor{
		ID:         FormatID,
		Name:       "Suíço",
		Summary:    "Rodadas fixas pareando quem tem pontuação parecida. Ninguém é eliminado e ninguém repete adversário.",
		MinPlayers: MinParticipants,
		MaxPlayers: MaxParticipants,
	}
}

func (e *Engine) Options() []bracket.OptionSpec {
	return []bracket.OptionSpec{
		{
			Key:     OptRounds,
			Label:   "Rodadas (0 = automático)",
			Type:    bracket.OptionInt,
			Default: 0,
			Min:     0,
			Max:     12,
			Help:    "Com 0, o app usa o mínimo para sobrar um único invicto: 3 rodadas até 8 participantes, 4 até 16, 5 até 32.",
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
			Default: DesempateBuchholz,
			Choices: []bracket.Choice{
				{Value: DesempateBuchholz, Label: "Buchholz"},
				{Value: DesempateMediano, Label: "Buchholz mediano"},
				{Value: DesempateSonneborn, Label: "Sonneborn-Berger"},
			},
			Help: "Todos medem a força dos adversários enfrentados: vencer quem foi bem vale mais.",
		},
	}
}

// rodadasEfetivas resolve o "0 = automático" das opções.
func rodadasEfetivas(n int, opts model.Options) int {
	if r := opts.Int(OptRounds, 0); r > 0 {
		return r
	}
	return bracket.RoundsFor(n)
}

// maxRodadas é quantas rodadas cabem sem ninguém repetir adversário: cada um
// pode enfrentar os outros n-1, e com total ímpar ainda folga uma vez.
func maxRodadas(n int) int {
	if n%2 == 1 {
		return n
	}
	return n - 1
}

func (e *Engine) ValidateSetup(s bracket.Setup) error {
	n := len(s.Participants)
	if n < MinParticipants {
		return fmt.Errorf("%w: o sistema suíço precisa de pelo menos %d participantes",
			bracket.ErrInvalidSetup, MinParticipants)
	}
	if n > MaxParticipants {
		return fmt.Errorf("%w: o limite é de %d participantes", bracket.ErrInvalidSetup, MaxParticipants)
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
		return fmt.Errorf("%w: neste formato o bye é atribuído a cada rodada e não se escolhe na criação",
			bracket.ErrInvalidSetup)
	}
	if rodadas := rodadasEfetivas(n, s.Options); rodadas > maxRodadas(n) {
		return fmt.Errorf("%w: com %d participantes cabem no máximo %d rodadas sem repetir adversário",
			bracket.ErrInvalidSetup, n, maxRodadas(n))
	}
	if c := s.Options.String(OptTiebreak, DesempateBuchholz); !criterioValido(c) {
		return fmt.Errorf("%w: critério de desempate desconhecido (%q)", bracket.ErrInvalidSetup, c)
	}
	return nil
}

// Hint não pede nada: o bye é decidido a cada rodada pela classificação.
func (e *Engine) Hint(s bracket.Setup) (bracket.SetupHint, error) {
	if err := e.ValidateSetup(s); err != nil {
		return bracket.SetupHint{}, err
	}
	n := len(s.Participants)
	return bracket.SetupHint{
		TotalRounds:       rodadasEfetivas(n, s.Options),
		FirstRoundMatches: n / 2,
		ByesRequired:      0,
	}, nil
}

// Build devolve apenas a primeira rodada.
//
// As demais não existem ainda — só dá para saber com quem alguém joga na rodada
// 2 depois de ver como foi na rodada 1. Elas são criadas em AdvanceRound.
func (e *Engine) Build(s bracket.Setup) ([]*model.Round, error) {
	if err := e.ValidateSetup(s); err != nil {
		return nil, err
	}

	ordem := append([]*model.Participant(nil), s.Participants...)
	bracket.Shuffle(ordem, s.Random())

	ids := make([]int64, 0, len(ordem))
	for i, p := range ordem {
		p.Seed = i + 1
		ids = append(ids, p.ID)
	}

	primeira := montarRodada(1, ids, historico{
		jogaram: map[[2]int64]bool{},
		byes:    map[int64]bool{},
	})
	primeira.Status = model.RoundOpen
	return []*model.Round{primeira}, nil
}

// montarRodada distribui os participantes em confrontos, na ordem recebida.
func montarRodada(numero int, ordem []int64, h historico) *model.Round {
	r := &model.Round{
		Number: numero,
		Label:  fmt.Sprintf("Rodada %d", numero),
		Status: model.RoundPending,
	}

	restante := ordem
	if len(restante)%2 == 1 {
		premiado, sobra := escolherBye(restante, h.byes)
		restante = sobra

		// No suíço o bye vale ponto cheio: quem ficou sem adversário não pode
		// ser prejudicado. Por isso ele nasce com vencedor definido — é o que
		// distingue este bye da folga do todos contra todos.
		m := &model.Match{SlotIndex: 0, Kind: model.MatchBye}
		m.SetPlayer(1, premiado)
		m.WinnerID = model.Ptr(premiado)
		m.Status = model.MatchDone
		r.Matches = append(r.Matches, m)
	}

	pares, ok := parear(restante, h)
	if !ok {
		pares = parearEmSequencia(restante)
	}
	for _, p := range pares {
		m := &model.Match{SlotIndex: len(r.Matches), Kind: model.MatchNormal, Status: model.MatchWaiting}
		m.SetPlayer(1, p[0])
		m.SetPlayer(2, p[1])
		r.Matches = append(r.Matches, m)
	}
	return r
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
		return fmt.Errorf("%w: quem recebeu bye não tem placar a lançar", bracket.ErrInvalidResult)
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
		m.WinnerID, m.LoserID = nil, nil
	}
	m.Status = model.MatchDone

	// Ninguém é eliminado: todos jogam todas as rodadas.
	return nil
}

// AdvanceRound fecha a rodada corrente e **cria** a seguinte, pareando pela
// classificação do momento.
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

	if atual.Number >= rodadasEfetivas(len(t.Participants), t.Options) {
		t.ChampionID = bracket.LiderIsolado(e.Standings(t), bracket.CompararPadrao)
		t.Status = model.StatusFinished
		return nil
	}

	// A ordem do pareamento é a da tabela: os líderes se enfrentam.
	tabela := e.Standings(t)
	ordem := make([]int64, 0, len(tabela))
	for _, l := range tabela {
		ordem = append(ordem, l.ParticipantID)
	}

	nova := montarRodada(atual.Number+1, ordem, lerHistorico(t))
	nova.Status = model.RoundOpen
	nova.TournamentID = t.ID

	t.Rounds = append(t.Rounds, nova)
	t.CurrentRound = nova.Number
	return nil
}

func (e *Engine) Standings(t *model.Tournament) []bracket.Standing {
	linhas := bracket.Tally(t,
		t.Options.Int(OptPointsWin, padraoPontosVitoria),
		t.Options.Int(OptPointsDraw, padraoPontosEmpate))

	aplicarDesempate(t, linhas, t.Options.String(OptTiebreak, DesempateBuchholz))
	return bracket.Ordenar(linhas, bracket.CompararPadrao)
}

func (e *Engine) Progress(t *model.Tournament) bracket.Progress {
	p := bracket.Progress{
		CurrentRound: t.CurrentRound,
		// O total é o combinado na criação, não quantas rodadas já existem:
		// as futuras ainda não foram montadas.
		TotalRounds: rodadasEfetivas(len(t.Participants), t.Options),
		Finished:    t.Status == model.StatusFinished,
		ChampionID:  t.ChampionID,
	}
	if atual := t.CurrentRoundObj(); atual != nil {
		p.RoundLabel = atual.Label
		p.MatchesTotal = len(atual.Matches)
		p.MatchesDone = p.MatchesTotal - atual.PendingMatches()
		p.RoundComplete = atual.IsComplete()
	}
	return p
}
