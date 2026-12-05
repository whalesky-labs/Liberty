package jobdb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"liberty.local/liberty/internal/domain"
)

func (s *Store) LoadChallenge(ctx context.Context, key string) (*domain.ChallengeSave, []domain.ChallengeRecord, error) {
	if _, e := domain.NewChallengeRound(key, 0); e != nil {
		return nil, nil, e
	}
	var data string
	var revision uint64
	var save *domain.ChallengeSave
	err := s.db.QueryRowContext(ctx, `SELECT revision,snapshot FROM work_challenge_saves WHERE game_key=?`, key).Scan(&revision, &data)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrDatabase
	}
	if err == nil {
		var value domain.ChallengeSave
		if len(data) > 200000 || json.Unmarshal([]byte(data), &value) != nil || value.Key != key || value.Revision != revision {
			return nil, nil, ErrDatabase
		}
		save = &value
	}
	rows, err := s.db.QueryContext(ctx, `SELECT game_key,level,best,completions FROM work_challenge_records WHERE game_key=? ORDER BY level`, key)
	if err != nil {
		return nil, nil, ErrDatabase
	}
	defer rows.Close()
	records := []domain.ChallengeRecord{}
	for rows.Next() {
		var r domain.ChallengeRecord
		if rows.Scan(&r.Key, &r.Level, &r.Best, &r.Completions) != nil {
			return nil, nil, ErrDatabase
		}
		records = append(records, r)
	}
	return save, records, rows.Err()
}
func (s *Store) SaveChallenge(ctx context.Context, save domain.ChallengeSave, expected uint64, record *domain.ChallengeRecord) error {
	if save.Revision != expected+1 || save.ID == "" {
		return domain.ErrChallengeAction
	}
	if _, err := domain.ReplayChallenge(save); err != nil {
		return err
	}
	data, err := json.Marshal(save)
	if err != nil || len(data) > 200000 {
		return domain.ErrChallengeAction
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		var result sql.Result
		var err error
		if expected == 0 {
			result, err = tx.ExecContext(ctx, `INSERT INTO work_challenge_saves(game_key,revision,snapshot) VALUES(?,?,?) ON CONFLICT(game_key) DO NOTHING`, save.Key, save.Revision, string(data))
		} else {
			result, err = tx.ExecContext(ctx, `UPDATE work_challenge_saves SET revision=?,snapshot=? WHERE game_key=? AND revision=?`, save.Revision, string(data), save.Key, expected)
		}
		if err != nil {
			return ErrDatabase
		}
		n, err := result.RowsAffected()
		if err != nil || n != 1 {
			return domain.ErrChallengeAction
		}
		if record != nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO work_challenge_records(game_key,level,best,completions) VALUES(?,?,?,1) ON CONFLICT(game_key,level) DO UPDATE SET best=MAX(best,excluded.best),completions=completions+1`, save.Key, save.Level, record.Best)
			if err != nil {
				return ErrDatabase
			}
		}
		return nil
	})
}
