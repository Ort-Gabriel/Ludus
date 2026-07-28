package bracket

import "ludus/internal/model"

// A montagem de um chaveamento por eliminação, compartilhada entre os formatos
// que terminam em final.
//
// O Mata-Mata usa isto para o torneio inteiro; a fase de grupos, para a segunda
// fase. A diferença é só onde o chaveamento começa dentro do torneio — daí o
// parâmetro primeira.

// EsqueletoEliminatorio cria as rodadas vazias de um chaveamento por eliminação
// e liga cada confronto ao seu sucessor: o vencedor do slot s da rodada r vai
// para o slot s/2 da rodada seguinte, no lado esquerdo se s for par e no direito
// se for ímpar.
//
// size precisa ser potência de 2 — é o tamanho da chave, não o número de
// participantes. Quem tem menos gente que isso preenche a diferença com byes.
//
// primeira é o número da rodada inicial dentro do torneio: 1 num Mata-Mata puro,
// e R+1 quando o chaveamento vem depois de R rodadas de fase de grupos. As
// ligações são coordenadas absolutas, então o deslocamento precisa entrar aqui.
func EsqueletoEliminatorio(size, primeira int) []*model.Round {
	total := RoundsFor(size)

	rounds := make([]*model.Round, 0, total)
	for r := 1; r <= total; r++ {
		round := &model.Round{
			Number: primeira + r - 1,
			Label:  RoundLabel(r, total),
			Status: model.RoundPending,
		}
		for slot := 0; slot < size>>r; slot++ {
			m := &model.Match{
				SlotIndex: slot,
				Kind:      model.MatchNormal,
				Status:    model.MatchWaiting,
			}
			if r < total {
				m.WinnerTo = &model.Link{Round: primeira + r, Slot: slot / 2, Pos: slot%2 + 1}
			}
			round.Matches = append(round.Matches, m)
		}
		rounds = append(rounds, round)
	}
	return rounds
}

// AnexarDisputaDeTerceiro acrescenta a disputa de 3º lugar como slot 1 da última
// rodada do chaveamento e faz os dois confrontos da semifinal apontarem seus
// perdedores para lá — o mesmo mecanismo de LoserTo que a dupla eliminação usa
// para a chave de baixo.
//
// Recebe apenas as rodadas do chaveamento eliminatório, não as da fase de grupos:
// a semifinal é a penúltima delas.
func AnexarDisputaDeTerceiro(rounds []*model.Round) {
	if len(rounds) < 2 {
		return
	}
	ultima := rounds[len(rounds)-1]
	semi := rounds[len(rounds)-2]

	ultima.Matches = append(ultima.Matches, &model.Match{
		SlotIndex: 1,
		Kind:      model.MatchThirdPlace,
		Status:    model.MatchWaiting,
		Section:   "Disputa de 3º lugar",
	})
	// A última rodada passa a ter dois confrontos de naturezas diferentes, e é
	// exatamente para isso que a seção existe. Sem a disputa de 3º lugar a
	// rodada é homogênea e nenhuma seção é atribuída.
	ultima.Matches[0].Section = "Decisão do título"

	for i, m := range semi.Matches {
		m.LoserTo = &model.Link{Round: ultima.Number, Slot: 1, Pos: i + 1}
	}
}

// OrdemDeChave devolve os seeds na ordem dos slots da primeira rodada, de modo
// que os melhores só possam se encontrar o mais tarde possível: com 8 lugares,
// 1-8, 4-5, 2-7, 3-6.
//
// Cada rodada dobra a chave anterior espelhando os seeds, que é a construção
// clássica: o seed s ganha por vizinho o seu complemento em relação ao tamanho
// da chave. Quando há menos participantes que lugares, os seeds que sobram são
// os últimos — e é por isso que os byes caem sempre nos melhores colocados.
func OrdemDeChave(size int) []int {
	if size < 1 {
		return nil
	}
	ordem := []int{1}
	for len(ordem) < size {
		n := len(ordem) * 2
		nova := make([]int, 0, n)
		for _, s := range ordem {
			nova = append(nova, s, n+1-s)
		}
		ordem = nova
	}
	return ordem
}
