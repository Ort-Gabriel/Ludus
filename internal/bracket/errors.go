package bracket

import "errors"

// Erros sentinela para que a UI possa distinguir o que deu errado sem comparar
// strings. Os motores devem embrulhá-los com fmt.Errorf("%w: detalhe", Err...).
var (
	ErrUnknownFormat   = errors.New("formato de chaveamento desconhecido")
	ErrInvalidSetup    = errors.New("configuração inválida do torneio")
	ErrMatchNotFound   = errors.New("confronto não encontrado")
	ErrInvalidResult   = errors.New("resultado inválido")
	ErrDraw            = errors.New("empate não permitido neste formato")
	ErrRoundIncomplete = errors.New("a rodada ainda não terminou")
	ErrFinished        = errors.New("torneio já encerrado")
)
