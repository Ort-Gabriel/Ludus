// Package bracket define o contrato que todo formato de chaveamento precisa
// cumprir, e o registro onde os formatos se anunciam.
//
// Nada aqui — nem em quem consome este pacote (UI, service, storage) — conhece
// as regras de um formato específico. Adicionar um formato novo é criar um
// subpacote, implementar Engine e chamar Register num init(). Nenhuma tela,
// nenhum SQL e nenhum caso de uso precisa mudar.
//
// Os motores são PUROS: recebem o torneio já carregado em memória, mutam a
// estrutura e devolvem erro. Quem grava é a camada de service. Isso deixa 100%
// das regras de chaveamento testáveis sem banco de dados e sem interface.
package bracket

import (
	"math/rand/v2"

	"ludus/internal/model"
)

type OptionType string

const (
	OptionBool OptionType = "bool"
	OptionInt  OptionType = "int"
	OptionEnum OptionType = "enum"
)

type Choice struct {
	Value string
	Label string
}

// OptionSpec descreve uma opção configurável do formato.
//
// A tela de criação de torneio RENDERIZA esses specs dinamicamente — é isso que
// permite um formato novo trazer opções novas sem tocar na UI.
type OptionSpec struct {
	Key     string
	Label   string
	Type    OptionType
	Default any
	Min     int      // OptionInt
	Max     int      // OptionInt
	Choices []Choice // OptionEnum
	Help    string
}

// Defaults monta o mapa de opções inicial de um formato.
func Defaults(specs []OptionSpec) model.Options {
	out := model.Options{}
	for _, s := range specs {
		if s.Default != nil {
			out[s.Key] = s.Default
		}
	}
	return out
}

// Descriptor é como o formato se apresenta na tela de escolha.
type Descriptor struct {
	ID         string
	Name       string
	Summary    string
	MinPlayers int
	MaxPlayers int
}

// Setup é a entrada para montar um chaveamento.
type Setup struct {
	Options      model.Options
	Participants []*model.Participant
	// Byes lista quem avança sem jogar a primeira rodada. Quando vazio e o
	// formato exigir byes, o motor sorteia — assim testes e automações não
	// precisam passar pela tela de confirmação.
	Byes []int64
	// Rand permite tornar o sorteio determinístico nos testes.
	Rand *rand.Rand
}

func (s Setup) Random() *rand.Rand {
	if s.Rand != nil {
		return s.Rand
	}
	return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
}

// SetupHint informa à UI o que precisa ser resolvido com o organizador ANTES de
// montar o chaveamento. Formatos que não usam byes devolvem ByesRequired = 0 e
// a tela correspondente simplesmente não aparece.
type SetupHint struct {
	TotalRounds       int
	FirstRoundMatches int
	ByesRequired      int
	SuggestedByes     []int64
}

// Standing é uma linha da tabela de classificação.
//
// Formatos por eliminação não usam classificação: o resultado deles é o próprio
// chaveamento. Já formatos por pontos — todos contra todos, suíço, fase de
// grupos — só fazem sentido com uma tabela, e é ela que define o campeão.
type Standing struct {
	// Grupo identifica a chave a que a linha pertence numa fase de grupos, e é
	// o que permite a tela desenhar uma tabela por grupo em vez de uma só.
	// Vazio nos formatos de tabela única, que são todos os outros.
	Grupo         string
	Position      int
	ParticipantID int64
	Points        int
	Played        int
	Wins          int
	Draws         int
	Losses        int
	ScoreFor      int // vitórias marcadas nos confrontos
	ScoreAgainst  int // vitórias sofridas
	// Tiebreak é o valor do critério de desempate escolhido, para exibição.
	// Cada formato decide o que ele significa: saldo, pontos no confronto
	// direto, Buchholz.
	Tiebreak float64
}

// Progress é o que a UI consulta para habilitar abas e botões.
type Progress struct {
	CurrentRound  int
	RoundLabel    string
	TotalRounds   int
	MatchesTotal  int
	MatchesDone   int
	RoundComplete bool
	Finished      bool
	ChampionID    *int64
	// TerminaEmFinal diz que o título se decide num confronto, e não na tabela.
	//
	// Não dá para deduzir isso da classificação: a fase de grupos tem tabela E
	// termina numa final, e o último confronto de um todos contra todos tem um
	// perdedor que não é vice-campeão nenhum. Só o motor sabe, então é ele que
	// responde — e a tela escolhe entre pódio e tabela no rodapé.
	TerminaEmFinal bool
}

type Engine interface {
	Descriptor() Descriptor
	Options() []OptionSpec

	// ValidateSetup recusa configurações impossíveis com mensagem em português
	// pronta para ser exibida.
	ValidateSetup(s Setup) error

	// Hint antecipa o que a UI precisa perguntar antes do Build.
	Hint(s Setup) (SetupHint, error)

	// Build monta a estrutura inicial. Formatos de chave fixa (Mata-Mata)
	// devolvem o esqueleto COMPLETO com slots vazios; formatos dinâmicos
	// (Suíço) devolvem só a primeira rodada e criam as demais em AdvanceRound.
	Build(s Setup) ([]*model.Round, error)

	// ApplyResult valida o placar, define vencedor/perdedor e propaga quem
	// avança. Muta t.
	ApplyResult(t *model.Tournament, matchID int64, sc model.Score) error

	// AdvanceRound encerra a rodada corrente e abre a próxima (criando-a, se o
	// formato for dinâmico). Ao encerrar a última, define t.ChampionID e
	// t.Status. Muta t.
	AdvanceRound(t *model.Tournament) error

	Progress(t *model.Tournament) Progress

	// Standings devolve a classificação corrente, ou nil se o formato não usa
	// uma. A tela de classificação só existe quando isto devolve algo — a mesma
	// regra da tela de byes, que só aparece quando ByesRequired > 0.
	//
	// A tabela é sempre derivada dos confrontos já gravados, nunca armazenada:
	// assim ela não tem como divergir dos resultados.
	Standings(t *model.Tournament) []Standing
}
