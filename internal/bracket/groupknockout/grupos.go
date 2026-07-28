package groupknockout

import (
	"fmt"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

// A primeira fase: dividir a gente em grupos e montar as rodadas deles.

// grupo é uma chave da primeira fase, com o nome que aparece na tela.
type grupo struct {
	nome    string
	membros []*model.Participant
}

// nomeDoGrupo é "Grupo A", "Grupo B", ... O limite de participantes não deixa
// passar de 21 grupos, então nunca se chega ao fim do alfabeto.
func nomeDoGrupo(i int) string { return fmt.Sprintf("Grupo %c", rune('A'+i)) }

// totalDeGrupos decide em quantas chaves n participantes são repartidos.
//
// O tamanho pedido é um alvo, não uma promessa: 11 pessoas em grupos de 4 viram
// três grupos de 4/4/3, porque não existe divisão exata. Arredondar para cima
// mantém os grupos perto do tamanho escolhido.
//
// O teto de n/minTamanhoGrupo é o que impede o arredondamento de produzir uma
// chave pequena demais para valer de fase classificatória: 7 pessoas em grupos
// de 3 dariam 3/2/2, e viram 4/3.
func totalDeGrupos(n, tamanho int) int {
	if tamanho < minTamanhoGrupo || n < 2*minTamanhoGrupo {
		return 0
	}
	g := (n + tamanho - 1) / tamanho
	if teto := n / minTamanhoGrupo; g > teto {
		g = teto
	}
	return g
}

// tamanhosDosGrupos é quanta gente cai em cada grupo, sem montá-los.
func tamanhosDosGrupos(n, g int) []int {
	if g < 1 {
		return nil
	}
	out := make([]int, g)
	for i := 0; i < n; i++ {
		out[i%g]++
	}
	return out
}

// dividir reparte a lista já embaralhada, um participante por vez.
//
// Distribuir alternadamente em vez de fatiar é o que mantém os grupos
// equilibrados: fatiar 11 em blocos de 4 deixaria um grupo com 3 no fim, e
// alternar deixa 4/4/3 — mesma conta, mas sem depender de onde o corte cai.
func dividir(ordem []*model.Participant, g int) []grupo {
	grupos := make([]grupo, g)
	for i := range grupos {
		grupos[i].nome = nomeDoGrupo(i)
	}
	for i, p := range ordem {
		grupos[i%g].membros = append(grupos[i%g].membros, p)
	}
	return grupos
}

// rodadasDaFaseDeGrupos é o número de rodadas que os grupos ocupam: o do maior
// deles. Grupos menores acabam a tabela antes e ficam de fora das últimas.
func rodadasDaFaseDeGrupos(tamanhos []int) int {
	maior := 0
	for _, k := range tamanhos {
		if r := bracket.RodadasNoCirculo(k); r > maior {
			maior = r
		}
	}
	return maior
}

// montarGrupos cria as rodadas da primeira fase.
//
// Cada grupo roda o seu próprio todos contra todos pelo método do círculo, e os
// grupos jogam em paralelo: a rodada 1 do torneio reúne a rodada 1 do grupo A,
// a do B e a do C. É a seção do confronto que diz de qual grupo ele é, e é ela
// que a tela usa para separar os blocos.
func montarGrupos(grupos []grupo) []*model.Round {
	distribuicao := make([][][]bracket.Par, len(grupos))
	tamanhos := make([]int, len(grupos))
	for i, g := range grupos {
		distribuicao[i] = bracket.RodadasDoCirculo(len(g.membros))
		tamanhos[i] = len(g.membros)
	}

	total := rodadasDaFaseDeGrupos(tamanhos)
	rounds := make([]*model.Round, 0, total)

	for r := 0; r < total; r++ {
		round := &model.Round{
			Number: r + 1,
			// Sem nome de fase: aqui as rodadas são só sequência, e chamá-las
			// de semifinal seria mentira. Quem tem nome é a segunda fase.
			Label:  fmt.Sprintf("Grupos %d", r+1),
			Status: model.RoundPending,
		}
		for i, g := range grupos {
			if r >= len(distribuicao[i]) {
				continue // grupo menor, já cumpriu a tabela dele
			}
			for _, p := range distribuicao[i][r] {
				m := confrontoDeGrupo(g.membros, p)
				m.SlotIndex = len(round.Matches)
				m.Section = g.nome
				round.Matches = append(round.Matches, m)
			}
		}
		rounds = append(rounds, round)
	}
	return rounds
}

// confrontoDeGrupo monta um confronto dentro do grupo.
//
// Quem cai com o participante fantasma folga a rodada: o confronto nasce
// encerrado e SEM vencedor, que é justamente como bracket.Tally reconhece uma
// folga e não a conta como jogo. Um bye com vencedor valeria ponto cheio, e
// aqui isso premiaria quem só ficou num grupo ímpar.
func confrontoDeGrupo(membros []*model.Participant, p bracket.Par) *model.Match {
	m := &model.Match{Kind: model.MatchNormal, Status: model.MatchWaiting}

	switch {
	case p.A == bracket.Folga:
		m.Kind = model.MatchBye
		m.SetPlayer(1, membros[p.B].ID)
		m.Status = model.MatchDone
	case p.B == bracket.Folga:
		m.Kind = model.MatchBye
		m.SetPlayer(1, membros[p.A].ID)
		m.Status = model.MatchDone
	default:
		m.SetPlayer(1, membros[p.A].ID)
		m.SetPlayer(2, membros[p.B].ID)
	}
	return m
}

// gruposDe reconstrói a composição das chaves a partir dos confrontos gravados.
//
// Não existe tabela de grupos no banco e não precisa existir: a seção de cada
// confronto já diz a que grupo ele pertence, e todo mundo aparece na rodada 1 do
// seu grupo. Derivar em vez de guardar é a mesma escolha da classificação, que
// também sai sempre dos resultados.
func gruposDe(t *model.Tournament, ateRodada int) []grupo {
	if ateRodada > len(t.Rounds) {
		ateRodada = len(t.Rounds)
	}

	var out []grupo
	indice := map[string]int{}
	vistos := map[int64]bool{}

	for _, r := range t.Rounds[:ateRodada] {
		for _, m := range r.Matches {
			i, ok := indice[m.Section]
			if !ok {
				i = len(out)
				indice[m.Section] = i
				out = append(out, grupo{nome: m.Section})
			}
			for _, id := range m.PlayerIDs() {
				if vistos[id] {
					continue
				}
				vistos[id] = true
				if p := t.Participant(id); p != nil {
					out[i].membros = append(out[i].membros, p)
				}
			}
		}
	}
	return out
}
