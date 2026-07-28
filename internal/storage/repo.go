package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ludus/internal/model"
)

// Summary é a linha do histórico na tela inicial. Traz só o que a lista precisa,
// sem carregar o chaveamento inteiro de cada torneio.
type Summary struct {
	ID           int64
	Name         string
	FormatID     string
	Status       model.Status
	Participants int
	CurrentRound int
	TotalRounds  int
	ChampionName string
	CreatedAt    time.Time
	FinishedAt   *time.Time
}

// Save grava o agregado inteiro — torneio, participantes, rodadas e confrontos —
// numa única transação. O que tem ID zero é inserido (e recebe o ID gerado); o
// resto é atualizado.
//
// Reescrever tudo a cada chamada é uma escolha deliberada: o agregado tem no
// máximo algumas centenas de linhas, e isso elimina de vez a classe de bugs em
// que uma mutação do motor de chaveamento não chega ao banco porque alguém
// esqueceu de listar o campo no UPDATE.
//
// Formatos dinâmicos que criam rodadas novas em AdvanceRound funcionam sem nada
// especial: as rodadas novas simplesmente chegam aqui com ID zero.
func (db *DB) Save(ctx context.Context, t *model.Tournament) error {
	if t == nil {
		return errors.New("torneio nulo")
	}
	return db.tx(ctx, func(tx *sql.Tx) error {
		if err := saveTournamentRow(ctx, tx, t); err != nil {
			return err
		}
		if err := saveParticipants(ctx, tx, t); err != nil {
			return err
		}
		return saveRounds(ctx, tx, t)
	})
}

func saveTournamentRow(ctx context.Context, tx *sql.Tx, t *model.Tournament) error {
	opts, err := json.Marshal(t.Options.Clone())
	if err != nil {
		return fmt.Errorf("serializando as opções do torneio: %w", err)
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now().UTC()
	}

	if t.ID == 0 {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO tournaments (name, format_id, options_json, status, current_round,
			                         planned_rounds, champion_id, created_at, finished_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			t.Name, t.FormatID, string(opts), string(t.Status), t.CurrentRound,
			t.PlannedRounds, nullID(t.ChampionID), formatTime(t.CreatedAt), nullTime(t.FinishedAt))
		if err != nil {
			return fmt.Errorf("inserindo o torneio: %w", err)
		}
		if t.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		return nil
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE tournaments
		   SET name = ?, format_id = ?, options_json = ?, status = ?,
		       current_round = ?, planned_rounds = ?, champion_id = ?, finished_at = ?
		 WHERE id = ?`,
		t.Name, t.FormatID, string(opts), string(t.Status), t.CurrentRound,
		t.PlannedRounds, nullID(t.ChampionID), nullTime(t.FinishedAt), t.ID)
	if err != nil {
		return fmt.Errorf("atualizando o torneio: %w", err)
	}
	return nil
}

func saveParticipants(ctx context.Context, tx *sql.Tx, t *model.Tournament) error {
	for _, p := range t.Participants {
		p.TournamentID = t.ID
		if p.Status == "" {
			p.Status = model.ParticipantActive
		}

		if p.ID == 0 {
			res, err := tx.ExecContext(ctx, `
				INSERT INTO participants (tournament_id, name, nickname, seed, status, eliminated_in_round)
				VALUES (?, ?, ?, ?, ?, ?)`,
				p.TournamentID, p.Name, p.Nickname, p.Seed, string(p.Status), p.EliminatedInRound)
			if err != nil {
				return fmt.Errorf("inserindo o participante %q: %w", p.Name, err)
			}
			if p.ID, err = res.LastInsertId(); err != nil {
				return err
			}
			continue
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE participants
			   SET name = ?, nickname = ?, seed = ?, status = ?, eliminated_in_round = ?
			 WHERE id = ?`,
			p.Name, p.Nickname, p.Seed, string(p.Status), p.EliminatedInRound, p.ID); err != nil {
			return fmt.Errorf("atualizando o participante %q: %w", p.Name, err)
		}
	}
	return nil
}

func saveRounds(ctx context.Context, tx *sql.Tx, t *model.Tournament) error {
	for _, r := range t.Rounds {
		r.TournamentID = t.ID

		if r.ID == 0 {
			res, err := tx.ExecContext(ctx, `
				INSERT INTO rounds (tournament_id, number, label, status)
				VALUES (?, ?, ?, ?)`,
				r.TournamentID, r.Number, r.Label, string(r.Status))
			if err != nil {
				return fmt.Errorf("inserindo a rodada %d: %w", r.Number, err)
			}
			if r.ID, err = res.LastInsertId(); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx,
			"UPDATE rounds SET number = ?, label = ?, status = ? WHERE id = ?",
			r.Number, r.Label, string(r.Status), r.ID); err != nil {
			return fmt.Errorf("atualizando a rodada %d: %w", r.Number, err)
		}

		for _, m := range r.Matches {
			if err := saveMatch(ctx, tx, r, m); err != nil {
				return err
			}
		}
	}
	return nil
}

func saveMatch(ctx context.Context, tx *sql.Tx, r *model.Round, m *model.Match) error {
	m.RoundID = r.ID
	wr, ws, wp := linkCols(m.WinnerTo)
	lr, ls, lp := linkCols(m.LoserTo)

	if m.ID == 0 {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO matches (round_id, slot_index, kind, status, section, p1_id, p2_id, score1, score2,
			                     winner_id, loser_id,
			                     winner_to_round, winner_to_slot, winner_to_pos,
			                     loser_to_round, loser_to_slot, loser_to_pos)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.RoundID, m.SlotIndex, string(m.Kind), string(m.Status), m.Section,
			nullID(m.P1ID), nullID(m.P2ID), m.Score1, m.Score2,
			nullID(m.WinnerID), nullID(m.LoserID), wr, ws, wp, lr, ls, lp)
		if err != nil {
			return fmt.Errorf("inserindo o confronto (rodada %d, slot %d): %w", r.Number, m.SlotIndex, err)
		}
		if m.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		return nil
	}

	// kind, section e as ligações são estrutura definida no Build e nunca mudam
	// depois, mas vão no UPDATE mesmo assim para que um formato futuro que
	// remonte a chave não precise de um caminho de gravação diferente.
	if _, err := tx.ExecContext(ctx, `
		UPDATE matches
		   SET slot_index = ?, kind = ?, status = ?, section = ?, p1_id = ?, p2_id = ?,
		       score1 = ?, score2 = ?, winner_id = ?, loser_id = ?,
		       winner_to_round = ?, winner_to_slot = ?, winner_to_pos = ?,
		       loser_to_round = ?, loser_to_slot = ?, loser_to_pos = ?
		 WHERE id = ?`,
		m.SlotIndex, string(m.Kind), string(m.Status), m.Section,
		nullID(m.P1ID), nullID(m.P2ID), m.Score1, m.Score2,
		nullID(m.WinnerID), nullID(m.LoserID), wr, ws, wp, lr, ls, lp, m.ID); err != nil {
		return fmt.Errorf("atualizando o confronto (rodada %d, slot %d): %w", r.Number, m.SlotIndex, err)
	}
	return nil
}

// ---------------------------------------------------------------- leitura

// Load traz o torneio completo: participantes, rodadas e confrontos.
// É o que sustenta o "retomar um torneio em andamento" a partir do histórico.
func (db *DB) Load(ctx context.Context, id int64) (*model.Tournament, error) {
	t := &model.Tournament{}
	var (
		optsJSON   string
		champion   sql.NullInt64
		createdAt  string
		finishedAt sql.NullString
	)

	err := db.sql.QueryRowContext(ctx, `
		SELECT id, name, format_id, options_json, status, current_round, planned_rounds,
		       champion_id, created_at, finished_at
		  FROM tournaments WHERE id = ?`, id).
		Scan(&t.ID, &t.Name, &t.FormatID, &optsJSON, &t.Status, &t.CurrentRound, &t.PlannedRounds,
			&champion, &createdAt, &finishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w (id %d)", ErrNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("carregando o torneio: %w", err)
	}

	if err := json.Unmarshal([]byte(optsJSON), &t.Options); err != nil {
		return nil, fmt.Errorf("lendo as opções do torneio: %w", err)
	}
	if t.Options == nil {
		t.Options = model.Options{}
	}
	t.ChampionID = idFrom(champion)
	if t.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, fmt.Errorf("lendo a data de criação: %w", err)
	}
	if finishedAt.Valid {
		f, err := parseTime(finishedAt.String)
		if err != nil {
			return nil, fmt.Errorf("lendo a data de encerramento: %w", err)
		}
		t.FinishedAt = &f
	}

	if t.Participants, err = db.loadParticipants(ctx, id); err != nil {
		return nil, err
	}
	if t.Rounds, err = db.loadRounds(ctx, id); err != nil {
		return nil, err
	}
	return t, nil
}

func (db *DB) loadParticipants(ctx context.Context, tournamentID int64) ([]*model.Participant, error) {
	rows, err := db.sql.QueryContext(ctx, `
		SELECT id, tournament_id, name, nickname, seed, status, eliminated_in_round
		  FROM participants WHERE tournament_id = ? ORDER BY seed, id`, tournamentID)
	if err != nil {
		return nil, fmt.Errorf("carregando participantes: %w", err)
	}
	defer rows.Close()

	var out []*model.Participant
	for rows.Next() {
		p := &model.Participant{}
		if err := rows.Scan(&p.ID, &p.TournamentID, &p.Name, &p.Nickname,
			&p.Seed, &p.Status, &p.EliminatedInRound); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (db *DB) loadRounds(ctx context.Context, tournamentID int64) ([]*model.Round, error) {
	rows, err := db.sql.QueryContext(ctx, `
		SELECT id, tournament_id, number, label, status
		  FROM rounds WHERE tournament_id = ? ORDER BY number`, tournamentID)
	if err != nil {
		return nil, fmt.Errorf("carregando rodadas: %w", err)
	}
	defer rows.Close()

	var rounds []*model.Round
	byID := map[int64]*model.Round{}
	for rows.Next() {
		r := &model.Round{}
		if err := rows.Scan(&r.ID, &r.TournamentID, &r.Number, &r.Label, &r.Status); err != nil {
			return nil, err
		}
		rounds = append(rounds, r)
		byID[r.ID] = r
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(rounds) == 0 {
		return nil, nil
	}

	// Uma consulta só para todos os confrontos, distribuídos nas rodadas pelo
	// round_id — evita N+1 no carregamento do histórico.
	mrows, err := db.sql.QueryContext(ctx, `
		SELECT m.id, m.round_id, m.slot_index, m.kind, m.status, m.section, m.p1_id, m.p2_id,
		       m.score1, m.score2, m.winner_id, m.loser_id,
		       m.winner_to_round, m.winner_to_slot, m.winner_to_pos,
		       m.loser_to_round, m.loser_to_slot, m.loser_to_pos
		  FROM matches m
		  JOIN rounds r ON r.id = m.round_id
		 WHERE r.tournament_id = ?
		 ORDER BY r.number, m.slot_index`, tournamentID)
	if err != nil {
		return nil, fmt.Errorf("carregando confrontos: %w", err)
	}
	defer mrows.Close()

	for mrows.Next() {
		m := &model.Match{}
		var p1, p2, winner, loser, wr, ws, wp, lr, ls, lp sql.NullInt64
		if err := mrows.Scan(&m.ID, &m.RoundID, &m.SlotIndex, &m.Kind, &m.Status, &m.Section,
			&p1, &p2, &m.Score1, &m.Score2, &winner, &loser,
			&wr, &ws, &wp, &lr, &ls, &lp); err != nil {
			return nil, err
		}
		m.P1ID, m.P2ID = idFrom(p1), idFrom(p2)
		m.WinnerID, m.LoserID = idFrom(winner), idFrom(loser)
		m.WinnerTo = linkFrom(wr, ws, wp)
		m.LoserTo = linkFrom(lr, ls, lp)

		if r := byID[m.RoundID]; r != nil {
			r.Matches = append(r.Matches, m)
		}
	}
	return rounds, mrows.Err()
}

// List devolve o histórico, do mais recente para o mais antigo.
func (db *DB) List(ctx context.Context) ([]Summary, error) {
	// O total de rodadas sai de planned_rounds quando ele foi informado; senão
	// conta as que existem. O suíço cria rodadas ao longo do torneio, então
	// contar linhas daria um total menor que o combinado — e torneios criados
	// antes da coluna existir continuam sendo contados como antes.
	rows, err := db.sql.QueryContext(ctx, `
		SELECT t.id, t.name, t.format_id, t.status, t.current_round, t.created_at, t.finished_at,
		       (SELECT COUNT(*) FROM participants p WHERE p.tournament_id = t.id),
		       CASE WHEN t.planned_rounds > 0 THEN t.planned_rounds
		            ELSE (SELECT COUNT(*) FROM rounds r WHERE r.tournament_id = t.id) END,
		       COALESCE((SELECT CASE WHEN TRIM(c.nickname) <> '' THEN c.nickname ELSE c.name END
		                   FROM participants c WHERE c.id = t.champion_id), '')
		  FROM tournaments t
		 ORDER BY t.created_at DESC, t.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("listando torneios: %w", err)
	}
	defer rows.Close()

	var out []Summary
	for rows.Next() {
		var (
			s          Summary
			createdAt  string
			finishedAt sql.NullString
		)
		if err := rows.Scan(&s.ID, &s.Name, &s.FormatID, &s.Status, &s.CurrentRound,
			&createdAt, &finishedAt, &s.Participants, &s.TotalRounds, &s.ChampionName); err != nil {
			return nil, err
		}
		if s.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		if finishedAt.Valid {
			f, err := parseTime(finishedAt.String)
			if err != nil {
				return nil, err
			}
			s.FinishedAt = &f
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Delete remove o torneio e, por cascata, participantes, rodadas e confrontos.
func (db *DB) Delete(ctx context.Context, id int64) error {
	res, err := db.sql.ExecContext(ctx, "DELETE FROM tournaments WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("excluindo o torneio: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w (id %d)", ErrNotFound, id)
	}
	return nil
}

// ---------------------------------------------------------------- ligações

func linkCols(l *model.Link) (round, slot, pos any) {
	if l == nil {
		return nil, nil, nil
	}
	return l.Round, l.Slot, l.Pos
}

func linkFrom(round, slot, pos sql.NullInt64) *model.Link {
	if !round.Valid || !slot.Valid || !pos.Valid {
		return nil
	}
	return &model.Link{Round: intFrom(round), Slot: intFrom(slot), Pos: intFrom(pos)}
}
