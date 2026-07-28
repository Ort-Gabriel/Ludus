package groupknockout

import (
	"ludus/internal/bracket"
	"ludus/internal/model"
)

// Critérios de desempate dentro do grupo. São os mesmos do todos contra todos,
// porque o miolo de um grupo é exatamente isso.
const (
	DesempateSaldo     = "saldo"
	DesempateConfronto = "confronto"
	DesempateVitorias  = "vitorias"
)

func criterioValido(c string) bool {
	switch c {
	case DesempateSaldo, DesempateConfronto, DesempateVitorias:
		return true
	}
	return false
}

// tabelaDoGrupo classifica um grupo isolando-o num torneio de mentira: só os
// seus membros e só as rodadas da primeira fase.
//
// Os confrontos dos outros grupos ficam de fora sem filtro nenhum, porque
// bracket.Tally pula o confronto cujos participantes não estão no índice. Já o
// corte nas rodadas é indispensável: dois classificados do mesmo grupo podem se
// reencontrar no mata-mata, e esse jogo não pode voltar para a tabela da fase
// que já acabou.
func tabelaDoGrupo(t *model.Tournament, g grupo, ateRodada int) []bracket.Standing {
	if ateRodada > len(t.Rounds) {
		ateRodada = len(t.Rounds)
	}
	vista := &model.Tournament{Participants: g.membros, Rounds: t.Rounds[:ateRodada]}

	pontosVitoria := t.Options.Int(OptPointsWin, padraoPontosVitoria)
	pontosEmpate := t.Options.Int(OptPointsDraw, padraoPontosEmpate)

	linhas := bracket.Tally(vista, pontosVitoria, pontosEmpate)
	aplicarDesempate(vista, linhas, t.Options.String(OptTiebreak, DesempateSaldo), pontosVitoria, pontosEmpate)

	tabela := bracket.Ordenar(linhas, bracket.CompararPadrao)
	for i := range tabela {
		tabela[i].Grupo = g.nome
	}
	return tabela
}

func aplicarDesempate(vista *model.Tournament, linhas []*bracket.Standing, criterio string, pontosVitoria, pontosEmpate int) {
	switch criterio {
	case DesempateVitorias:
		for _, l := range linhas {
			l.Tiebreak = float64(l.Wins)
		}

	case DesempateConfronto:
		bracket.DesempatePorConfrontoDireto(vista, linhas, pontosVitoria, pontosEmpate)

	default: // saldo
		for _, l := range linhas {
			l.Tiebreak = float64(bracket.Saldo(*l))
		}
	}
}

// melhorNaFaseDeGrupos compara dois classificados de grupos diferentes.
//
// Não usa o critério de desempate do formato de propósito: confronto direto só
// existe entre quem se enfrentou, e ninguém enfrentou quem estava em outro
// grupo. Sobram os números absolutos — pontos, saldo, vitórias —, que é o que
// qualquer torneio real usa para ranquear os melhores segundos colocados.
func melhorNaFaseDeGrupos(a, b bracket.Standing) bool {
	if a.Points != b.Points {
		return a.Points > b.Points
	}
	if sa, sb := bracket.Saldo(a), bracket.Saldo(b); sa != sb {
		return sa > sb
	}
	return a.Wins > b.Wins
}
