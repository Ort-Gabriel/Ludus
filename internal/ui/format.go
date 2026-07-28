package ui

import (
	"fmt"
	"time"

	"ludus/internal/model"
)

// Formatação de texto para as telas. Fica separado das telas porque as etapas 5
// e 6 vão reaproveitar tudo isto.

func dataHora(t time.Time) string {
	return t.Local().Format("02/01/2006 às 15:04")
}

func plural(n int, singular, plural string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, singular)
	}
	return fmt.Sprintf("%d %s", n, plural)
}

// situacao resume em uma linha o estado do torneio para o histórico.
//
// Fala em "rodada X de Y" em vez de usar o nome da fase porque o resumo do
// histórico é genérico: um formato de pontos corridos não tem "semifinal".
func situacao(status model.Status, rodadaAtual, totalRodadas int, campeao string) string {
	switch status {
	case model.StatusFinished:
		if campeao != "" {
			return "Encerrado — campeão: " + campeao
		}
		return "Encerrado"

	case model.StatusInProgress:
		if totalRodadas > 0 {
			return fmt.Sprintf("Em andamento — rodada %d de %d", rodadaAtual, totalRodadas)
		}
		return "Em andamento"

	default:
		return "Criação não concluída"
	}
}
