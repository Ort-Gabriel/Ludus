// Package service reúne os casos de uso do aplicativo, amarrando o motor de
// chaveamento à persistência.
//
// É a única camada que sabe que existem as duas: o motor é puro e o repositório
// só entende do agregado. Nada aqui conhece um formato específico — tudo passa
// pelo registro em bracket, então a UI construída sobre este pacote funciona
// igual para qualquer formato futuro.
package service

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"ludus/internal/bracket"
	"ludus/internal/model"
	"ludus/internal/storage"
)

type Service struct {
	db  *storage.DB
	now func() time.Time
}

func New(db *storage.DB) *Service {
	return NewWithClock(db, func() time.Time { return time.Now().UTC() })
}

// NewWithClock permite fixar o relógio nos testes. O motor de chaveamento é
// independente do tempo de propósito; é aqui que a data entra.
func NewWithClock(db *storage.DB, now func() time.Time) *Service {
	return &Service{db: db, now: now}
}

// ---------------------------------------------------------------- formatos

// Formats alimenta a tela de escolha de chaveamento.
func (s *Service) Formats() []bracket.Descriptor { return bracket.All() }

// FormatOptions devolve os specs que a tela de criação renderiza dinamicamente.
func (s *Service) FormatOptions(formatID string) ([]bracket.OptionSpec, error) {
	e, err := bracket.Get(formatID)
	if err != nil {
		return nil, err
	}
	return e.Options(), nil
}

// DefaultOptions monta o mapa de opções inicial de um formato.
func (s *Service) DefaultOptions(formatID string) (model.Options, error) {
	specs, err := s.FormatOptions(formatID)
	if err != nil {
		return nil, err
	}
	return bracket.Defaults(specs), nil
}

// ---------------------------------------------------------------- criação

type ParticipantInput struct {
	Name     string
	Nickname string
}

type CreateRequest struct {
	Name         string
	FormatID     string
	Options      model.Options
	Participants []ParticipantInput
	// ByeIndexes aponta para posições em Participants, não para IDs: na tela de
	// byes os participantes ainda não foram gravados e não têm ID.
	ByeIndexes []int
	// Rand torna o sorteio determinístico nos testes e na demonstração.
	Rand *rand.Rand
}

// SetupPreview é o que a tela de participantes mostra no rodapé e o que
// alimenta a tela de confirmação de byes.
type SetupPreview struct {
	TotalRounds         int
	FirstRoundMatches   int
	ByesRequired        int
	SuggestedByeIndexes []int
}

// PreviewSetup responde "o que vai acontecer se eu criar assim?" sem gravar
// nada. Se ByesRequired for zero, a tela de byes nem aparece.
func (s *Service) PreviewSetup(req CreateRequest) (SetupPreview, error) {
	e, err := bracket.Get(req.FormatID)
	if err != nil {
		return SetupPreview{}, err
	}
	ps, err := normalizeParticipants(req.Participants)
	if err != nil {
		return SetupPreview{}, err
	}
	assignTempIDs(ps)

	hint, err := e.Hint(bracket.Setup{Options: req.Options, Participants: ps, Rand: req.Rand})
	if err != nil {
		return SetupPreview{}, err
	}

	out := SetupPreview{
		TotalRounds:       hint.TotalRounds,
		FirstRoundMatches: hint.FirstRoundMatches,
		ByesRequired:      hint.ByesRequired,
	}
	for _, id := range hint.SuggestedByes {
		out.SuggestedByeIndexes = append(out.SuggestedByeIndexes, int(id)-1)
	}
	return out, nil
}

// Create valida, grava o torneio e monta o chaveamento.
//
// A validação roda ANTES de tocar o banco, com IDs temporários, para que um
// pedido inválido não deixe rascunho nenhum para trás. Só então os
// participantes são gravados (ganhando IDs reais) e o chaveamento é montado
// sobre esses IDs.
func (s *Service) Create(ctx context.Context, req CreateRequest) (*model.Tournament, error) {
	e, err := bracket.Get(req.FormatID)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: informe um nome para o torneio", bracket.ErrInvalidSetup)
	}
	ps, err := normalizeParticipants(req.Participants)
	if err != nil {
		return nil, err
	}
	byeIdx, err := normalizeByeIndexes(req.ByeIndexes, len(ps))
	if err != nil {
		return nil, err
	}
	opts := req.Options.Clone()

	assignTempIDs(ps)
	if err := e.ValidateSetup(bracket.Setup{
		Options:      opts,
		Participants: ps,
		Byes:         idsAt(ps, byeIdx),
	}); err != nil {
		return nil, err
	}
	clearIDs(ps)

	t := &model.Tournament{
		Name:         name,
		FormatID:     req.FormatID,
		Options:      opts,
		Status:       model.StatusDraft,
		CreatedAt:    s.now(),
		Participants: ps,
	}
	if err := s.db.Save(ctx, t); err != nil {
		return nil, err
	}

	rounds, err := e.Build(bracket.Setup{
		Options:      opts,
		Participants: t.Participants,
		Byes:         idsAt(t.Participants, byeIdx),
		Rand:         req.Rand,
	})
	if err != nil {
		// A validação acima já passou, então chegar aqui significa defeito no
		// motor. Ainda assim, não deixamos um rascunho órfão no histórico.
		_ = s.db.Delete(ctx, t.ID)
		return nil, err
	}

	t.Rounds = rounds
	t.Status = model.StatusInProgress
	t.CurrentRound = 1
	// Guarda o total combinado de rodadas. Formatos que criam rodadas ao longo
	// do torneio (o suíço) têm menos rodadas gravadas do que o total, e sem isto
	// o histórico diria "rodada 2 de 2" num torneio de três.
	t.PlannedRounds = e.Progress(t).TotalRounds

	if err := s.db.Save(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

// ---------------------------------------------------------------- andamento

// Open carrega um torneio inteiro — é o "retomar" e o "ver chaveamento" do
// histórico.
func (s *Service) Open(ctx context.Context, id int64) (*model.Tournament, error) {
	return s.db.Load(ctx, id)
}

// SubmitScore lança o placar de um confronto.
//
// Recarrega o torneio do banco antes de aplicar em vez de confiar no objeto que
// a tela está segurando: o estado exibido pode estar velho, e o custo de reler
// algumas centenas de linhas é irrelevante perto do risco de gravar em cima de
// uma versão desatualizada.
func (s *Service) SubmitScore(ctx context.Context, tournamentID, matchID int64, sc model.Score) (*model.Tournament, error) {
	t, e, err := s.loadWithEngine(ctx, tournamentID)
	if err != nil {
		return nil, err
	}
	if err := e.ApplyResult(t, matchID, sc); err != nil {
		return nil, err
	}
	if err := s.db.Save(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

// CloseRound encerra a rodada corrente e abre a próxima. Ao encerrar a última,
// carimba a data de conclusão — o motor define campeão e status, mas não toca
// no relógio.
func (s *Service) CloseRound(ctx context.Context, tournamentID int64) (*model.Tournament, error) {
	t, e, err := s.loadWithEngine(ctx, tournamentID)
	if err != nil {
		return nil, err
	}
	if err := e.AdvanceRound(t); err != nil {
		return nil, err
	}
	if t.Status == model.StatusFinished && t.FinishedAt == nil {
		t.FinishedAt = model.Ptr(s.now())
	}
	if err := s.db.Save(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

// Progress diz à UI se a rodada pode ser encerrada e se o torneio acabou.
func (s *Service) Progress(t *model.Tournament) (bracket.Progress, error) {
	e, err := bracket.Get(t.FormatID)
	if err != nil {
		return bracket.Progress{}, err
	}
	return e.Progress(t), nil
}

// Standings devolve a classificação do torneio, ou nil quando o formato não usa
// uma. A tela de tabela só existe quando isto traz algo.
func (s *Service) Standings(t *model.Tournament) ([]bracket.Standing, error) {
	e, err := bracket.Get(t.FormatID)
	if err != nil {
		return nil, err
	}
	return e.Standings(t), nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.db.Delete(ctx, id)
}

// ---------------------------------------------------------------- histórico

// HistoryItem é a linha do histórico já com o nome do formato resolvido.
type HistoryItem struct {
	storage.Summary
	FormatName string
}

func (s *Service) History(ctx context.Context) ([]HistoryItem, error) {
	rows, err := s.db.List(ctx)
	if err != nil {
		return nil, err
	}

	names := make(map[string]string)
	for _, d := range bracket.All() {
		names[d.ID] = d.Name
	}

	out := make([]HistoryItem, 0, len(rows))
	for _, r := range rows {
		name, ok := names[r.FormatID]
		if !ok {
			// Torneio criado por uma versão que tinha um formato hoje removido:
			// ainda deve aparecer no histórico, nem que seja pelo id.
			name = r.FormatID
		}
		out = append(out, HistoryItem{Summary: r, FormatName: name})
	}
	return out, nil
}

// ---------------------------------------------------------------- auxiliares

func (s *Service) loadWithEngine(ctx context.Context, id int64) (*model.Tournament, bracket.Engine, error) {
	t, err := s.db.Load(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	e, err := bracket.Get(t.FormatID)
	if err != nil {
		return nil, nil, err
	}
	return t, e, nil
}

// normalizeParticipants limpa os nomes e recusa repetições.
//
// Dois participantes com o mesmo nome tornam o chaveamento ilegível, então a
// repetição é barrada — mas só quando o apelido também coincide, para que dois
// "João" possam conviver se o organizador distinguir um deles.
func normalizeParticipants(inputs []ParticipantInput) ([]*model.Participant, error) {
	out := make([]*model.Participant, 0, len(inputs))
	seen := make(map[string]bool, len(inputs))

	for i, in := range inputs {
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: o participante %d está sem nome", bracket.ErrInvalidSetup, i+1)
		}
		nick := strings.TrimSpace(in.Nickname)

		key := strings.ToLower(name) + "\x00" + strings.ToLower(nick)
		if seen[key] {
			return nil, fmt.Errorf("%w: %q aparece mais de uma vez — use um apelido para diferenciar",
				bracket.ErrInvalidSetup, name)
		}
		seen[key] = true

		out = append(out, &model.Participant{
			Name:     name,
			Nickname: nick,
			Status:   model.ParticipantActive,
		})
	}
	return out, nil
}

func normalizeByeIndexes(idx []int, total int) ([]int, error) {
	if len(idx) == 0 {
		return nil, nil
	}
	seen := make(map[int]bool, len(idx))
	out := make([]int, 0, len(idx))
	for _, i := range idx {
		if i < 0 || i >= total {
			return nil, fmt.Errorf("%w: bye apontando para o participante %d, fora da lista", bracket.ErrInvalidSetup, i+1)
		}
		if seen[i] {
			return nil, fmt.Errorf("%w: o participante %d recebeu bye duas vezes", bracket.ErrInvalidSetup, i+1)
		}
		seen[i] = true
		out = append(out, i)
	}
	return out, nil
}

// assignTempIDs dá IDs provisórios para que a validação e o Hint rodem antes de
// qualquer gravação. Os IDs reais vêm do banco depois.
func assignTempIDs(ps []*model.Participant) {
	for i, p := range ps {
		p.ID = int64(i + 1)
	}
}

func clearIDs(ps []*model.Participant) {
	for _, p := range ps {
		p.ID = 0
	}
}

func idsAt(ps []*model.Participant, idx []int) []int64 {
	if len(idx) == 0 {
		return nil
	}
	out := make([]int64, 0, len(idx))
	for _, i := range idx {
		out = append(out, ps[i].ID)
	}
	return out
}
