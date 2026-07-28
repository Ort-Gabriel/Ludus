package doubleelim

import (
	"fmt"

	"ludus/internal/model"
)

// Seções exibidas na tela. Aqui elas são atribuídas em todas as rodadas: saber
// se um confronto elimina ou não é o centro do formato.
const (
	SecaoVencedores  = "Chave dos vencedores"
	SecaoPerdedores  = "Chave dos perdedores"
	SecaoGrandeFinal = "Grande final"
	SecaoDesempate   = "Desempate da grande final"
)

// A montagem do chaveamento.
//
// Com size = 2^k participantes, a chave dos vencedores tem k rodadas e a dos
// perdedores tem 2(k-1), alternando:
//
//	ímpar  (menor) — sobreviventes da chave dos perdedores entre si
//	par    (maior) — sobreviventes contra quem acabou de cair da chave de cima
//
// As duas correm em paralelo, então uma rodada do aplicativo contém confrontos
// das duas. A conta que amarra tudo é simples: **a rodada L dos perdedores é
// jogada na rodada L+1 do aplicativo**, e a rodada r dos vencedores na rodada r.
// Ao todo são 2k rodadas, sendo a última a grande final.

// expoente é o k: quantas rodadas tem a chave dos vencedores.
func expoente(size int) int {
	k := 0
	for s := size; s > 1; s >>= 1 {
		k++
	}
	return k
}

func rodadasDoApp(size int) int { return 2 * expoente(size) }

// confrontosPerdedores conta os confrontos da rodada L da chave dos perdedores.
// Cada par de rodadas (menor e maior) tem o mesmo tamanho, e o par seguinte tem
// metade.
func confrontosPerdedores(size, L int) int {
	i := (L + 1) / 2
	return size >> (i + 1)
}

func totalRodadasPerdedores(size int) int { return 2 * (expoente(size) - 1) }

// deslocamentoPerdedores é onde os confrontos da chave dos perdedores começam
// dentro da rodada do aplicativo: depois dos da chave dos vencedores, quando as
// duas coincidem.
func deslocamentoPerdedores(size, L int) int {
	j := L + 1
	if j <= expoente(size) {
		return size >> j
	}
	return 0
}

func ligarPerdedores(size, L, slot, pos int) *model.Link {
	return &model.Link{Round: L + 1, Slot: deslocamentoPerdedores(size, L) + slot, Pos: pos}
}

// montarEsqueleto cria todas as rodadas com os confrontos vazios já ligados.
func montarEsqueleto(size int) []*model.Round {
	k := expoente(size)
	total := rodadasDoApp(size)

	rounds := make([]*model.Round, 0, total)
	for j := 1; j <= total; j++ {
		rounds = append(rounds, &model.Round{
			Number: j,
			// As rodadas não ganham nome de fase: quem diz o que é cada
			// confronto é a seção, porque a mesma rodada mistura as duas chaves.
			Label:  fmt.Sprintf("Rodada %d", j),
			Status: model.RoundPending,
		})
	}

	montarVencedores(rounds, size, k, total)
	montarPerdedores(rounds, size, k, total)

	// A grande final ocupa sozinha a última rodada.
	ultima := rounds[total-1]
	ultima.Matches = append(ultima.Matches, &model.Match{
		SlotIndex: 0,
		Kind:      model.MatchNormal,
		Status:    model.MatchWaiting,
		Section:   SecaoGrandeFinal,
	})

	return rounds
}

func montarVencedores(rounds []*model.Round, size, k, total int) {
	for r := 1; r <= k; r++ {
		round := rounds[r-1]
		for s := 0; s < size>>r; s++ {
			m := &model.Match{
				SlotIndex: len(round.Matches),
				Kind:      model.MatchNormal,
				Status:    model.MatchWaiting,
				Section:   SecaoVencedores,
			}

			if r < k {
				m.WinnerTo = &model.Link{Round: r + 1, Slot: s / 2, Pos: s%2 + 1}
			} else {
				// campeão da chave de cima entra na grande final pelo lado 1
				m.WinnerTo = &model.Link{Round: total, Slot: 0, Pos: 1}
			}

			if r == 1 {
				// a primeira rodada despeja dois perdedores por confronto lá embaixo
				m.LoserTo = ligarPerdedores(size, 1, s/2, s%2+1)
			} else {
				// as demais caem numa rodada "maior", sempre pelo lado 2
				m.LoserTo = ligarPerdedores(size, 2*(r-1), s, 2)
			}

			round.Matches = append(round.Matches, m)
		}
	}
}

func montarPerdedores(rounds []*model.Round, size, k, total int) {
	ultimaLB := totalRodadasPerdedores(size)

	for L := 1; L <= ultimaLB; L++ {
		round := rounds[L] // rodada L+1 do aplicativo, índice L
		for s := 0; s < confrontosPerdedores(size, L); s++ {
			m := &model.Match{
				SlotIndex: len(round.Matches),
				Kind:      model.MatchNormal,
				Status:    model.MatchWaiting,
				Section:   SecaoPerdedores,
			}

			switch {
			case L%2 == 1:
				// menor → maior seguinte, mesma posição, esperando quem cai de cima
				m.WinnerTo = ligarPerdedores(size, L+1, s, 1)
			case L < ultimaLB:
				// maior → menor seguinte, juntando dois a dois
				m.WinnerTo = ligarPerdedores(size, L+1, s/2, s%2+1)
			default:
				// campeão da chave de baixo entra na grande final pelo lado 2
				m.WinnerTo = &model.Link{Round: total, Slot: 0, Pos: 2}
			}

			round.Matches = append(round.Matches, m)
		}
	}
}

// ---------------------------------------------------------------- resolução

type coordenada struct{ rodada, slot int }

// alimentadores mapeia cada confronto para os que despejam participantes nele.
// Sai das próprias ligações, sem estrutura extra.
func alimentadores(rounds []*model.Round) map[coordenada][]*model.Match {
	out := map[coordenada][]*model.Match{}
	registrar := func(l *model.Link, m *model.Match) {
		if l != nil {
			c := coordenada{l.Round, l.Slot}
			out[c] = append(out[c], m)
		}
	}
	for _, r := range rounds {
		for _, m := range r.Matches {
			registrar(m.WinnerTo, m)
			registrar(m.LoserTo, m)
		}
	}
	return out
}

// resolverAutomaticos encerra os confrontos que nunca terão dois participantes.
//
// Com número de participantes fora da potência de 2, a chave dos vencedores tem
// byes — e um bye não produz perdedor. A chave dos perdedores herda os buracos:
// um confronto que recebe um participante só vira bye, e o que não recebe
// nenhum simplesmente não acontece.
//
// A regra é a mesma nos dois casos: se todos os confrontos que alimentam este já
// terminaram e mesmo assim ele não tem dois participantes, ele está resolvido.
// Como as ligações sempre apontam para rodadas seguintes, uma passada em ordem
// resolve a cascata inteira.
func resolverAutomaticos(rounds []*model.Round) {
	origens := alimentadores(rounds)

	for _, r := range rounds {
		for _, m := range r.Matches {
			if m.Status == model.MatchDone || m.HasBothPlayers() {
				continue
			}
			if !todosEncerrados(origens[coordenada{r.Number, m.SlotIndex}]) {
				continue
			}

			m.Kind = model.MatchBye
			if jogadores := m.PlayerIDs(); len(jogadores) == 1 {
				m.WinnerID = model.Ptr(jogadores[0])
			}
			m.Status = model.MatchDone
			model.Propagate(rounds, m)
		}
	}
}

func todosEncerrados(ms []*model.Match) bool {
	for _, m := range ms {
		if m.Status != model.MatchDone {
			return false
		}
	}
	return true
}
