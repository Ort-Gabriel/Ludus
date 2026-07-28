package ui

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"ludus/internal/bracket/groupknockout"
	"ludus/internal/model"
	"ludus/internal/service"
)

// A fase de grupos é o primeiro formato que tem tabela E termina numa final.
// Estes testes cobrem as duas consequências disso na tela: a classificação
// dividida em blocos e o rodapé que continua sendo o pódio.

func criarTorneioComGrupos(t *testing.T, a *App, nome string, jogadores int, opts model.Options) *model.Tournament {
	t.Helper()
	if opts == nil {
		opts = model.Options{}
	}

	entradas := make([]service.ParticipantInput, jogadores)
	for i := range entradas {
		entradas[i] = service.ParticipantInput{Name: fmt.Sprintf("Jogador %d", i+1)}
	}

	tour, err := a.svc.Create(a.ctx, service.CreateRequest{
		Name:         nome,
		FormatID:     groupknockout.FormatID,
		Options:      opts,
		Participants: entradas,
		Rand:         rand.New(rand.NewPCG(42, 7)),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return tour
}

func TestAbasMostramAsDuasFases(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioComGrupos(t, a, "Copa de Grupos", 16, nil)

	ab := abas(novaTelaRodadas(a, tour.ID).View())

	quero := []string{"Classificação", "G1", "G2", "G3", "Quartas", "Semi", "Final"}
	if len(ab.Items) != len(quero) {
		t.Fatalf("%d abas, esperado %d", len(ab.Items), len(quero))
	}
	for i, texto := range quero {
		if ab.Items[i].Text != texto {
			t.Errorf("aba %d = %q, esperado %q", i, ab.Items[i].Text, texto)
		}
	}
}

func TestClassificacaoSaiSeparadaPorGrupo(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioComGrupos(t, a, "Copa de Grupos", 12, nil)

	// Três grupos de quatro: três rodadas até a fase fechar com posições
	// distintas dentro de cada grupo.
	tela := novaTelaRodadas(a, tour.ID)
	for i := 0; i < 3; i++ {
		resolverRodadaCom(t, a, tour.ID, venceMenorID)
		tela.aoEncerrarRodada()
	}

	tabela := conteudoDaAba(t, tela.View(), 0)
	for _, nome := range []string{"Grupo A", "Grupo B", "Grupo C"} {
		contem(t, tabela, nome)
	}

	// Cada grupo numera a sua própria tabela: três primeiros colocados, e não um.
	linhas := textos(tabela)
	for _, posicao := range []string{"1º", "2º", "3º", "4º"} {
		if n := contarTrecho(linhas, posicao); n != 3 {
			t.Errorf("%d participantes em %s, esperado 3 (um por grupo)", n, posicao)
		}
	}
}

// Ter tabela não quer dizer terminar na tabela: aqui o título sai de uma final,
// e o rodapé precisa mostrar o pódio como num Mata-Mata.
func TestFaseDeGruposTerminaNoPodio(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioComGrupos(t, a, "Copa de Grupos", 16,
		model.Options{groupknockout.OptThirdPlace: true})

	tela := novaTelaRodadas(a, tour.ID)
	jogarAteOFim(t, a, tela, tour.ID, venceMenorID)

	v := tela.View()
	contem(t, v, "1º")
	contem(t, v, "2º")
	contem(t, v, "3º")
	naoContem(t, v, "Campeão:")
	naoContem(t, v, "A liderança terminou empatada")

	// E a classificação dos grupos continua consultável depois do fim.
	contem(t, conteudoDaAba(t, v, 0), "Grupo D")
}
