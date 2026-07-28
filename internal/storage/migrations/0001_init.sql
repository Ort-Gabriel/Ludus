-- Esquema inicial do Ludus.
--
-- Nenhuma coluna aqui é específica do Mata-Mata: options_json absorve as opções
-- de qualquer formato, e as ligações do chaveamento são coordenadas
-- (rodada/slot/lado), o que descreve qualquer topologia — inclusive a chave de
-- perdedores de uma Dupla Eliminação futura.

CREATE TABLE tournaments (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    name          TEXT    NOT NULL,
    format_id     TEXT    NOT NULL,
    options_json  TEXT    NOT NULL DEFAULT '{}',
    status        TEXT    NOT NULL,
    current_round INTEGER NOT NULL DEFAULT 0,
    -- champion_id é intencionalmente sem FOREIGN KEY: um ON DELETE SET NULL
    -- apontando para participants entraria em conflito com o CASCADE que apaga
    -- os próprios participantes ao excluir o torneio.
    champion_id   INTEGER,
    created_at    TEXT    NOT NULL,
    finished_at   TEXT
);

CREATE TABLE participants (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    tournament_id       INTEGER NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    name                TEXT    NOT NULL,
    nickname            TEXT    NOT NULL DEFAULT '',
    seed                INTEGER NOT NULL DEFAULT 0,
    status              TEXT    NOT NULL DEFAULT 'active',
    eliminated_in_round INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE rounds (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    tournament_id INTEGER NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    number        INTEGER NOT NULL,
    label         TEXT    NOT NULL,
    status        TEXT    NOT NULL DEFAULT 'pending',
    UNIQUE (tournament_id, number)
);

-- p1_id, p2_id, winner_id e loser_id também ficam sem FOREIGN KEY de propósito:
-- ao excluir um torneio o SQLite apaga participants e matches em cascatas
-- independentes, e uma restrição entre eles quebraria dependendo da ordem.
-- Os quatro pertencem ao mesmo agregado e são sempre apagados juntos.
CREATE TABLE matches (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    round_id        INTEGER NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    slot_index      INTEGER NOT NULL,
    kind            TEXT    NOT NULL DEFAULT 'normal',
    status          TEXT    NOT NULL DEFAULT 'waiting',
    p1_id           INTEGER,
    p2_id           INTEGER,
    score1          INTEGER NOT NULL DEFAULT 0,
    score2          INTEGER NOT NULL DEFAULT 0,
    winner_id       INTEGER,
    loser_id        INTEGER,
    winner_to_round INTEGER,
    winner_to_slot  INTEGER,
    winner_to_pos   INTEGER,
    loser_to_round  INTEGER,
    loser_to_slot   INTEGER,
    loser_to_pos    INTEGER,
    UNIQUE (round_id, slot_index)
);

CREATE INDEX idx_participants_tournament ON participants (tournament_id);
CREATE INDEX idx_rounds_tournament       ON rounds (tournament_id);
CREATE INDEX idx_matches_round           ON matches (round_id);
CREATE INDEX idx_tournaments_created     ON tournaments (created_at DESC);
