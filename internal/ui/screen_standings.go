package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

// A classificação de formatos por pontos.
//
// Nada aqui conhece o formato: a tabela chega pronta do motor, já ordenada e
// numerada. A tela só desenha.

// classificacao monta a tabela.
//
// Numa tela de celular não cabe uma linha de oito colunas, então cada
// participante ocupa duas: posição, nome e pontos em destaque; os detalhes
// abaixo, em texto menor. É o mesmo padrão dos cartões de confronto.
//
// Quando o formato divide os participantes em grupos, cada bloco ganha um
// cabeçalho — o mesmo tratamento que a tela de rodadas dá às seções de
// confronto. Num formato de tabela única o grupo vem vazio e nada muda.
func classificacao(t *model.Tournament, tabela []bracket.Standing) fyne.CanvasObject {
	caixa := container.NewVBox()
	grupo := ""
	for i, l := range tabela {
		switch {
		case l.Grupo != grupo:
			grupo = l.Grupo
			caixa.Add(cabecalhoDeSecao(grupo))
		case i > 0:
			caixa.Add(widget.NewSeparator())
		}
		caixa.Add(linhaDaTabela(t, l))
	}
	return container.NewVScroll(container.NewPadded(caixa))
}

func linhaDaTabela(t *model.Tournament, l bracket.Standing) fyne.CanvasObject {
	id := l.ParticipantID

	posicao := widget.NewLabelWithStyle(fmt.Sprintf("%dº", l.Position),
		fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	nome := widget.NewLabel(t.DisplayOf(&id))
	pontos := widget.NewLabelWithStyle(plural(l.Points, "ponto", "pontos"),
		fyne.TextAlignTrailing, fyne.TextStyle{Bold: true})

	detalhe := widget.NewLabel(detalheDaTabela(l))
	detalhe.TextStyle = fyne.TextStyle{Italic: true}

	return container.NewVBox(
		container.NewBorder(nil, nil, posicao, pontos, nome),
		detalhe,
	)
}

func detalheDaTabela(l bracket.Standing) string {
	return fmt.Sprintf("%s · %dV %dE %dD · saldo %s",
		plural(l.Played, "jogo", "jogos"), l.Wins, l.Draws, l.Losses,
		comSinal(l.ScoreFor-l.ScoreAgainst))
}

func comSinal(n int) string {
	if n > 0 {
		return fmt.Sprintf("+%d", n)
	}
	return fmt.Sprintf("%d", n)
}

// resultadoPorPontos é o rodapé de um torneio por pontos já encerrado.
//
// Quando a liderança termina empatada não há campeão a declarar: o motor
// devolve ChampionID nulo e a tela diz isso, em vez de escolher alguém.
func resultadoPorPontos(t *model.Tournament, tabela []bracket.Standing) fyne.CanvasObject {
	if t.ChampionID == nil {
		aviso := widget.NewLabelWithStyle("A liderança terminou empatada",
			fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
		aviso.Wrapping = fyne.TextWrapWord

		empatados := widget.NewLabelWithStyle(nomesEmpatados(t, tabela),
			fyne.TextAlignCenter, fyne.TextStyle{})
		empatados.Wrapping = fyne.TextWrapWord

		return container.NewVBox(aviso, empatados)
	}

	return widget.NewLabelWithStyle("Campeão: "+t.DisplayOf(t.ChampionID),
		fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
}

// nomesEmpatados lista quem dividiu a primeira posição.
func nomesEmpatados(t *model.Tournament, tabela []bracket.Standing) string {
	nomes := ""
	for _, l := range tabela {
		if l.Position != 1 {
			break
		}
		id := l.ParticipantID
		if nomes != "" {
			nomes += ", "
		}
		nomes += t.DisplayOf(&id)
	}
	return nomes
}
