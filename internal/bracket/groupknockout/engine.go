// Package groupknockout implementa a fase de grupos seguida de mata-mata: o
// formato de Copa do Mundo.
//
// É composição, não invenção. Dentro de cada grupo roda um todos contra todos
// pelo método do círculo; os melhores de cada grupo caem num chaveamento por
// eliminação. As duas peças já moram em bracket, e o que este pacote traz de
// próprio é a virada de uma fase para a outra.
//
// O chaveamento da segunda fase é montado VAZIO já na criação, porque o número
// de classificados — grupos × classificados por grupo — é conhecido desde o
// começo, mesmo sem saber quem serão. Com isso o torneio nasce com todas as
// rodadas: a tela mostra "Semifinal" e "Final" desde o primeiro dia, o total de
// rodadas nunca muda, e a virada de fase só preenche slots que já estavam lá.
package groupknockout

import (
	"fmt"
	"strings"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

const (
	FormatID = "group_knockout"

	OptGroupSize  = "group_size"
	OptQualifiers = "qualifiers"
	OptPointsWin  = "points_win"
	OptPointsDraw = "points_draw"
	OptTiebreak   = "tiebreak"
	OptThirdPlace = "third_place"

	padraoTamanhoGrupo  = 4
	padraoClassificados = 2
	padraoPontosVitoria = 3
	padraoPontosEmpate  = 1

	minTamanhoGrupo = 3
	maxTamanhoGrupo = 6

	// Dois grupos de três é o menor torneio em que a primeira fase elimina
	// alguém e ainda sobra mata-mata para jogar.
	MinParticipants = 6
	MaxParticipants = 64
)

func init() { bracket.Register(New()) }

type Engine struct{}

func New() *Engine { return &Engine{} }

func (e *Engine) Descriptor() bracket.Descriptor {
	return bracket.Descriptor{
		ID:         FormatID,
		Name:       "Fase de grupos + mata-mata",
		Summary:    "Grupos de 3 ou 4 jogando todos contra todos. Os melhores de cada grupo avançam para o mata-mata.",
		MinPlayers: MinParticipants,
		MaxPlayers: MaxParticipants,
	}
}

func (e *Engine) Options() []bracket.OptionSpec {
	return []bracket.OptionSpec{
		{
			Key:     OptGroupSize,
			Label:   "Participantes por grupo",
			Type:    bracket.OptionInt,
			Default: padraoTamanhoGrupo,
			Min:     minTamanhoGrupo,
			Max:     maxTamanhoGrupo,
			Help: "É um alvo, não uma divisão exata: quando não fecha certo, os grupos ficam " +
				"com um a mais ou um a menos.",
		},
		{
			Key:     OptQualifiers,
			Label:   "Classificados por grupo",
			Type:    bracket.OptionInt,
			Default: padraoClassificados,
			Min:     1,
			Max:     3,
			Help:    "Precisa ser menor que o menor grupo, senão a primeira fase não elimina ninguém.",
		},
		{
			Key:     OptPointsWin,
			Label:   "Pontos por vitória (grupos)",
			Type:    bracket.OptionInt,
			Default: padraoPontosVitoria,
			Min:     1,
			Max:     5,
		},
		{
			Key:     OptPointsDraw,
			Label:   "Pontos por empate (grupos)",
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
			Help: "Usado dentro do grupo. Entre grupos diferentes valem sempre pontos, saldo e vitórias.",
		},
		{
			Key:     OptThirdPlace,
			Label:   "Disputar 3º lugar",
			Type:    bracket.OptionBool,
			Default: false,
			Help:    "Confronto extra entre os dois perdedores da semifinal. Exige pelo menos 4 classificados.",
		},
	}
}

// ---------------------------------------------------------------- as contas

func tamanhoDoGrupo(o model.Options) int        { return o.Int(OptGroupSize, padraoTamanhoGrupo) }
func classificadosPorGrupo(o model.Options) int { return o.Int(OptQualifiers, padraoClassificados) }

// totalClassificados é quanta gente entra no mata-mata.
func totalClassificados(n int, o model.Options) int {
	return totalDeGrupos(n, tamanhoDoGrupo(o)) * classificadosPorGrupo(o)
}

// rodadasDeGrupo é o número da rodada em que a primeira fase termina.
//
// Sai de conta, não de rótulo nem de seção: o mata-mata sempre ocupa as últimas
// RoundsFor(classificados) rodadas do torneio, e o que vem antes é fase de
// grupos. Assim o motor reencontra a divisão depois de recarregar do banco sem
// depender de nada além das opções e do número de participantes.
func rodadasDeGrupo(t *model.Tournament) int {
	return len(t.Rounds) - bracket.RoundsFor(totalClassificados(len(t.Participants), t.Options))
}

// ---------------------------------------------------------------- contrato

func (e *Engine) ValidateSetup(s bracket.Setup) error {
	n := len(s.Participants)
	if n < MinParticipants {
		return fmt.Errorf("%w: a fase de grupos precisa de pelo menos %d participantes",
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
		return fmt.Errorf("%w: neste formato quem passa sem jogar é decidido pela fase de grupos, e não na criação",
			bracket.ErrInvalidSetup)
	}

	tamanho := tamanhoDoGrupo(s.Options)
	if tamanho < minTamanhoGrupo || tamanho > maxTamanhoGrupo {
		return fmt.Errorf("%w: os grupos precisam ter de %d a %d participantes",
			bracket.ErrInvalidSetup, minTamanhoGrupo, maxTamanhoGrupo)
	}

	g := totalDeGrupos(n, tamanho)
	if g < 2 {
		return fmt.Errorf("%w: com %d participantes em grupos de %d não dá para formar duas chaves",
			bracket.ErrInvalidSetup, n, tamanho)
	}

	q := classificadosPorGrupo(s.Options)
	if q < 1 {
		return fmt.Errorf("%w: pelo menos um participante precisa se classificar em cada grupo",
			bracket.ErrInvalidSetup)
	}
	// O último grupo é sempre o menor, porque a divisão preenche os primeiros.
	if menor := tamanhosDosGrupos(n, g)[g-1]; q >= menor {
		return fmt.Errorf("%w: com %d classificados por grupo o grupo de %d passaria inteiro — a primeira fase não eliminaria ninguém",
			bracket.ErrInvalidSetup, q, menor)
	}

	if s.Options.Bool(OptThirdPlace, false) && g*q < 4 {
		return fmt.Errorf("%w: a disputa de 3º lugar exige pelo menos 4 classificados, e esta configuração dá %d",
			bracket.ErrInvalidSetup, g*q)
	}
	if c := s.Options.String(OptTiebreak, DesempateSaldo); !criterioValido(c) {
		return fmt.Errorf("%w: critério de desempate desconhecido (%q)", bracket.ErrInvalidSetup, c)
	}
	return nil
}

// Hint não pede nada ao organizador: os byes do mata-mata são consequência da
// fase de grupos, e quem os recebe só se sabe quando ela acaba.
func (e *Engine) Hint(s bracket.Setup) (bracket.SetupHint, error) {
	if err := e.ValidateSetup(s); err != nil {
		return bracket.SetupHint{}, err
	}

	n := len(s.Participants)
	g := totalDeGrupos(n, tamanhoDoGrupo(s.Options))
	tamanhos := tamanhosDosGrupos(n, g)

	// Na primeira rodada cada grupo produz um confronto por par formado; quem
	// está num grupo ímpar folga, e folga não é confronto.
	primeiros := 0
	for _, k := range tamanhos {
		primeiros += k / 2
	}

	return bracket.SetupHint{
		TotalRounds:       rodadasDaFaseDeGrupos(tamanhos) + bracket.RoundsFor(g*classificadosPorGrupo(s.Options)),
		FirstRoundMatches: primeiros,
		ByesRequired:      0,
	}, nil
}

// Build monta as duas fases de uma vez: as rodadas de grupo já com os
// confrontos definidos, e o chaveamento eliminatório com os slots vazios.
func (e *Engine) Build(s bracket.Setup) ([]*model.Round, error) {
	if err := e.ValidateSetup(s); err != nil {
		return nil, err
	}

	ordem := append([]*model.Participant(nil), s.Participants...)
	bracket.Shuffle(ordem, s.Random())

	grupos := dividir(ordem, totalDeGrupos(len(ordem), tamanhoDoGrupo(s.Options)))

	// O seed numera grupo a grupo: A1, A2, A3, B1... É o que faz a lista de
	// participantes sair na mesma ordem em que os grupos aparecem na tela.
	seed := 1
	for _, g := range grupos {
		for _, p := range g.membros {
			p.Seed = seed
			seed++
		}
	}

	rounds := montarGrupos(grupos)

	classificados := len(grupos) * classificadosPorGrupo(s.Options)
	chave := bracket.EsqueletoEliminatorio(bracket.NextPow2(classificados), len(rounds)+1)
	if s.Options.Bool(OptThirdPlace, false) {
		bracket.AnexarDisputaDeTerceiro(chave)
	}
	rounds = append(rounds, chave...)

	rounds[0].Status = model.RoundOpen
	return rounds, nil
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
		return fmt.Errorf("%w: quem está sem adversário na rodada não tem placar a lançar",
			bracket.ErrInvalidResult)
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

	// O empate vale nos grupos, onde rende um ponto a cada lado, e não vale no
	// mata-mata, onde alguém precisa avançar. Cada fase mantém a regra do
	// formato que ela reproduz.
	naFaseDeGrupos := round.Number <= rodadasDeGrupo(t)
	if !naFaseDeGrupos && sc.Wins1 == sc.Wins2 {
		return fmt.Errorf("%w: o mata-mata precisa de um vencedor", bracket.ErrDraw)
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

	if naFaseDeGrupos {
		// Perder um jogo de grupo não elimina: quem sai é decidido pela tabela,
		// no fim da fase.
		return nil
	}

	// Na disputa de 3º lugar os dois já tinham sido eliminados na semifinal.
	if m.Kind != model.MatchThirdPlace {
		if perdedor := t.Participant(*m.LoserID); perdedor != nil {
			perdedor.Status = model.ParticipantEliminated
			perdedor.EliminatedInRound = round.Number
		}
	}
	model.Propagate(t.Rounds, m)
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
		// O título se decide na final, não na tabela: o campeão é quem venceu o
		// confronto do slot 0 da última rodada.
		if final := atual.MatchAtSlot(0); final != nil {
			t.ChampionID = final.WinnerID
		}
		t.Status = model.StatusFinished
		return nil
	}

	proxima := t.RoundByNumber(atual.Number + 1)

	// A última rodada de grupos é a única que faz mais do que abrir a seguinte.
	if atual.Number == rodadasDeGrupo(t) {
		if err := preencherChave(t, atual.Number, proxima); err != nil {
			return err
		}
	}

	proxima.Status = model.RoundOpen
	t.CurrentRound = proxima.Number
	for _, m := range proxima.Matches {
		m.SyncStatus()
	}
	return nil
}

// Standings devolve uma tabela por grupo, concatenadas na ordem das chaves.
//
// Continuam sendo devolvidas depois que o mata-mata começa: a primeira fase é
// parte do histórico do torneio, e apagá-la da tela quando ela acaba só
// esconderia informação.
func (e *Engine) Standings(t *model.Tournament) []bracket.Standing {
	ate := rodadasDeGrupo(t)
	if ate <= 0 {
		return nil
	}

	var out []bracket.Standing
	for _, g := range gruposDe(t, ate) {
		out = append(out, tabelaDoGrupo(t, g, ate)...)
	}
	return out
}

func (e *Engine) Progress(t *model.Tournament) bracket.Progress {
	p := bracket.Progress{
		CurrentRound: t.CurrentRound,
		TotalRounds:  len(t.Rounds),
		Finished:     t.Status == model.StatusFinished,
		ChampionID:   t.ChampionID,
		// Tem tabela E termina em final. É o caso que obrigou a existir um campo
		// para isso: nenhum dos dois fatos, sozinho, diz como o torneio acaba.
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
