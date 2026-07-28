package groupknockout

import (
	"fmt"
	"sort"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

// A virada de fase: transformar as tabelas dos grupos numa chave eliminatória.

// classificado é quem passou da primeira fase, com o que define o seu lugar na
// chave.
type classificado struct {
	id      int64
	grupo   string
	posicao int // colocação dentro do grupo: 1 é o líder
	linha   bracket.Standing
}

// preencherChave é a única coisa que o motor faz além de abrir e fechar
// rodadas: apura as tabelas, elimina quem não passou e semeia os classificados
// nos slots que o Build já deixou prontos.
func preencherChave(t *model.Tournament, ultimaDeGrupo int, primeira *model.Round) error {
	q := classificadosPorGrupo(t.Options)

	var passam []classificado
	for _, g := range gruposDe(t, ultimaDeGrupo) {
		tabela := tabelaDoGrupo(t, g, ultimaDeGrupo)
		// O corte usa a ordem da tabela, não a posição exibida: quando nenhum
		// critério separa dois participantes eles dividem a mesma posição na
		// tela, mas alguém precisa passar. Nesse caso vale a ordem estável da
		// tabela — sortear tornaria a chave irreproduzível, e desempate por
		// sorteio é decisão de organizador, não de programa.
		for i, l := range tabela {
			if i < q {
				passam = append(passam, classificado{
					id: l.ParticipantID, grupo: g.nome, posicao: i + 1, linha: l,
				})
				continue
			}
			// É aqui, e só aqui, que a primeira fase elimina alguém.
			if p := t.Participant(l.ParticipantID); p != nil {
				p.Status = model.ParticipantEliminated
				p.EliminatedInRound = ultimaDeGrupo
			}
		}
	}

	if len(passam) < 2 {
		return fmt.Errorf("%w: a fase de grupos não classificou gente suficiente para o mata-mata",
			bracket.ErrInvalidSetup)
	}

	ordenarClassificados(passam)
	pares := montarPares(passam)
	separarCompanheiros(pares)
	semear(t, primeira, pares)
	return nil
}

// ordenarClassificados coloca todos os líderes de grupo na frente, depois todos
// os segundos colocados, cada faixa ordenada pelo desempenho na primeira fase.
//
// É essa ordem que faz o cruzamento sair de graça: semeado nas posições
// clássicas da chave, o primeiro seed cai contra o último — e o último é sempre
// um segundo colocado. Ela também decide quem passa direto quando o número de
// classificados não é potência de 2, e aí quem recebe o bye é o melhor da fase
// de grupos, como manda a convenção.
//
// O empate que nenhum critério separou cai na ordem do id. Sortear aqui tornaria
// a chave irreproduzível, e o desempate por sorteio é decisão de organizador,
// não de programa.
func ordenarClassificados(cs []classificado) {
	sort.SliceStable(cs, func(i, j int) bool {
		a, b := cs[i], cs[j]
		if a.posicao != b.posicao {
			return a.posicao < b.posicao
		}
		if melhorNaFaseDeGrupos(a.linha, b.linha) {
			return true
		}
		if melhorNaFaseDeGrupos(b.linha, a.linha) {
			return false
		}
		return a.id < b.id
	})
}

// montarPares distribui os classificados pelos confrontos da primeira rodada do
// mata-mata, na ordem clássica de chave.
//
// Um lado nulo é o lugar que sobrou numa chave maior que o número de
// classificados — quem estiver do outro lado passa sem jogar. Os dois lados
// nunca ficam nulos ao mesmo tempo: a chave tem menos de o dobro de lugares que
// classificados, e a ordem clássica espalha as sobras uma por confronto.
func montarPares(cs []classificado) [][2]*classificado {
	size := bracket.NextPow2(len(cs))
	ordem := bracket.OrdemDeChave(size)

	em := func(seed int) *classificado {
		if seed > len(cs) {
			return nil
		}
		return &cs[seed-1]
	}

	pares := make([][2]*classificado, 0, size/2)
	for i := 0; i+1 < size; i += 2 {
		pares = append(pares, [2]*classificado{em(ordem[i]), em(ordem[i+1])})
	}
	return pares
}

// separarCompanheiros troca adversários quando a semeadura juntou dois do mesmo
// grupo logo na estreia.
//
// Reencontrar na primeira rodada quem se acabou de enfrentar é exatamente o que
// o cruzamento existe para evitar. A troca só acontece quando resolve os dois
// confrontos envolvidos e quando nenhum dos dois lados trocados é um bye —
// senão a chave tiraria o passe livre de quem foi melhor na primeira fase para
// arrumar um detalhe de sorteio. Sem troca possível, o confronto fica como está:
// com dois grupos só, todo mundo já se conhece e não há o que separar.
func separarCompanheiros(pares [][2]*classificado) {
	mesmoGrupo := func(p [2]*classificado) bool {
		return p[0] != nil && p[1] != nil && p[0].grupo == p[1].grupo
	}

	for i := range pares {
		if !mesmoGrupo(pares[i]) {
			continue
		}
		for j := range pares {
			if i == j || pares[j][1] == nil {
				continue
			}
			trocado := [2]*classificado{pares[i][0], pares[j][1]}
			restante := [2]*classificado{pares[j][0], pares[i][1]}
			if mesmoGrupo(trocado) || mesmoGrupo(restante) {
				continue
			}
			pares[i][1], pares[j][1] = pares[j][1], pares[i][1]
			break
		}
	}
}

// semear escreve os pares nos confrontos da primeira rodada do mata-mata e
// resolve os byes.
//
// Os slots existem desde o Build, com as ligações prontas: aqui só se define
// quem joga onde. O confronto que fica com um lado só nasce encerrado e empurra
// o classificado para a rodada seguinte, igual ao bye do Mata-Mata.
func semear(t *model.Tournament, primeira *model.Round, pares [][2]*classificado) {
	for slot, par := range pares {
		m := primeira.MatchAtSlot(slot)
		if m == nil {
			continue
		}
		if par[0] != nil {
			m.SetPlayer(1, par[0].id)
		}
		if par[1] != nil {
			m.SetPlayer(2, par[1].id)
		}
	}

	for _, m := range primeira.Matches {
		if m.HasBothPlayers() {
			continue
		}
		m.Kind = model.MatchBye
		if ids := m.PlayerIDs(); len(ids) == 1 {
			m.WinnerID = model.Ptr(ids[0])
		}
		m.Status = model.MatchDone
		// A propagação recebe as rodadas do torneio inteiro: as ligações são
		// coordenadas absolutas e apontam para a rodada seguinte do mata-mata.
		model.Propagate(t.Rounds, m)
	}
}
