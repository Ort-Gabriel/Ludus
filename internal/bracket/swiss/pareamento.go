package swiss

import "ludus/internal/model"

// historico é o que já aconteceu no torneio e restringe os pares da próxima
// rodada.
type historico struct {
	jogaram map[[2]int64]bool
	byes    map[int64]bool
}

func lerHistorico(t *model.Tournament) historico {
	h := historico{
		jogaram: make(map[[2]int64]bool),
		byes:    make(map[int64]bool),
	}
	for _, r := range t.Rounds {
		for _, m := range r.Matches {
			if m.Kind == model.MatchBye {
				if m.P1ID != nil {
					h.byes[*m.P1ID] = true
				}
				continue
			}
			if m.HasBothPlayers() {
				h.jogaram[dupla(*m.P1ID, *m.P2ID)] = true
			}
		}
	}
	return h
}

func (h historico) seEnfrentaram(a, b int64) bool { return h.jogaram[dupla(a, b)] }

func dupla(a, b int64) [2]int64 {
	if a > b {
		a, b = b, a
	}
	return [2]int64{a, b}
}

// orcamentoDeBusca limita o retrocesso. O primeiro candidato quase sempre serve,
// então na prática o custo é linear; o teto só existe para que um histórico
// patológico não trave o aplicativo.
const orcamentoDeBusca = 200_000

// parear monta os confrontos da rodada a partir de uma lista já ordenada por
// pontuação, do melhor para o pior.
//
// O primeiro da lista tenta jogar com o seguinte; se já se enfrentaram, tenta o
// próximo, e assim por diante — voltando atrás quando um ramo não fecha. Se
// existir um emparelhamento sem repetição, esta busca o encontra.
func parear(ordem []int64, h historico) ([][2]int64, bool) {
	orcamento := orcamentoDeBusca
	return buscar(ordem, h, &orcamento)
}

func buscar(lista []int64, h historico, orcamento *int) ([][2]int64, bool) {
	if len(lista) == 0 {
		return nil, true
	}
	if *orcamento <= 0 {
		return nil, false
	}
	*orcamento--

	a := lista[0]
	for i := 1; i < len(lista); i++ {
		b := lista[i]
		if h.seEnfrentaram(a, b) {
			continue
		}

		resto := make([]int64, 0, len(lista)-2)
		resto = append(resto, lista[1:i]...)
		resto = append(resto, lista[i+1:]...)

		if pares, ok := buscar(resto, h, orcamento); ok {
			return append([][2]int64{{a, b}}, pares...), true
		}
	}
	return nil, false
}

// parearEmSequencia ignora o histórico e junta vizinhos.
//
// É a rede de segurança para o caso em que nenhum emparelhamento sem repetição
// existe — com muitas rodadas para poucos participantes, isso acontece. Repetir
// um adversário é ruim; travar o torneio no meio seria pior.
func parearEmSequencia(ordem []int64) [][2]int64 {
	pares := make([][2]int64, 0, len(ordem)/2)
	for i := 0; i+1 < len(ordem); i += 2 {
		pares = append(pares, [2]int64{ordem[i], ordem[i+1]})
	}
	return pares
}

// escolherBye separa quem folga a rodada: o pior colocado que ainda não recebeu
// bye, para que ninguém ganhe o ponto de graça duas vezes.
func escolherBye(ordem []int64, jaTeveBye map[int64]bool) (int64, []int64) {
	escolhido := len(ordem) - 1
	for i := len(ordem) - 1; i >= 0; i-- {
		if !jaTeveBye[ordem[i]] {
			escolhido = i
			break
		}
	}

	restante := make([]int64, 0, len(ordem)-1)
	restante = append(restante, ordem[:escolhido]...)
	restante = append(restante, ordem[escolhido+1:]...)
	return ordem[escolhido], restante
}
