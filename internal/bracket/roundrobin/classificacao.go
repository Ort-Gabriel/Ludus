package roundrobin

import (
	"ludus/internal/bracket"
	"ludus/internal/model"
)

// Critérios de desempate disponíveis.
const (
	DesempateSaldo     = "saldo"
	DesempateConfronto = "confronto"
	DesempateVitorias  = "vitorias"
)

// classificar monta a tabela a partir dos confrontos já encerrados.
//
// Nada aqui é armazenado: a tabela é sempre recalculada dos resultados, o que
// torna impossível ela divergir do que está gravado. A soma, a ordenação e o
// confronto direto são os compartilhados em bracket; o que este formato traz de
// próprio é a escolha entre eles.
func classificar(t *model.Tournament, opts model.Options) []bracket.Standing {
	pontosVitoria := opts.Int(OptPointsWin, padraoPontosVitoria)
	pontosEmpate := opts.Int(OptPointsDraw, padraoPontosEmpate)

	linhas := bracket.Tally(t, pontosVitoria, pontosEmpate)
	aplicarDesempate(t, linhas, opts, pontosVitoria, pontosEmpate)
	return bracket.Ordenar(linhas, bracket.CompararPadrao)
}

func aplicarDesempate(t *model.Tournament, linhas []*bracket.Standing, opts model.Options, pontosVitoria, pontosEmpate int) {
	switch opts.String(OptTiebreak, DesempateSaldo) {
	case DesempateVitorias:
		for _, l := range linhas {
			l.Tiebreak = float64(l.Wins)
		}

	case DesempateConfronto:
		bracket.DesempatePorConfrontoDireto(t, linhas, pontosVitoria, pontosEmpate)

	default: // saldo
		for _, l := range linhas {
			l.Tiebreak = float64(bracket.Saldo(*l))
		}
	}
}
