package legacydb

import (
	"context"
	"database/sql"
	"liberty.local/liberty/internal/domain"
)

func ReadSpeakerPeople(ctx context.Context, tx *sql.Tx, result *domain.Result) error {
	rows, err := tx.QueryContext(ctx, `SELECT segment_id,speaker_key,member_id,name,department,label FROM segment_people WHERE job_id=?`, result.Job.ID)
	if err != nil {
		return ErrDatabase
	}
	defer rows.Close()
	people := map[string]*domain.SpeakerPerson{}
	for rows.Next() {
		var id string
		var person domain.SpeakerPerson
		if rows.Scan(&id, &person.Key, &person.MemberID, &person.Name, &person.Department, &person.Label) != nil {
			return ErrDatabase
		}
		people[id] = &person
	}
	if rows.Err() != nil {
		return ErrDatabase
	}
	for _, segments := range [][]domain.Segment{result.Transcript, result.Speakers} {
		for i := range segments {
			p := people[segments[i].ID]
			if p != nil && segments[i].Speaker != nil && p.Label == *segments[i].Speaker {
				segments[i].Person = p
			}
		}
	}
	return nil
}
