package jobdb

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"liberty.local/liberty/internal/domain"
)

func primarySpeakerSegments(ctx context.Context, tx *sql.Tx, id string) ([]domain.Segment, error) {
	var status, diarization string
	if tx.QueryRowContext(ctx, `SELECT overall_status,diarization_status FROM jobs WHERE id=?`, id).Scan(&status, &diarization) != nil {
		return nil, ErrDatabase
	}
	if status != "completed" || diarization == "legacy_unverified" {
		return nil, domain.ErrTranscriptEdit
	}
	kind := "transcript"
	if diarization == "completed" {
		var has bool
		if tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM transcript_segments WHERE job_id=? AND segment_type='speaker')`, id).Scan(&has) != nil {
			return nil, ErrDatabase
		}
		if has {
			kind = "speaker"
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT t.id,t.start_ms,t.end_ms,t.speaker,t.text,COALESCE(p.speaker_key,''),COALESCE(p.member_id,''),COALESCE(p.name,''),COALESCE(p.department,''),COALESCE(p.label,'') FROM transcript_segments t LEFT JOIN segment_people p ON p.segment_id=t.id AND p.label=t.speaker WHERE t.job_id=? AND t.segment_type=? ORDER BY t.segment_order`, id, kind)
	if err != nil {
		return nil, ErrDatabase
	}
	defer rows.Close()
	segments := []domain.Segment{}
	for rows.Next() {
		var segment domain.Segment
		var person domain.SpeakerPerson
		if rows.Scan(&segment.ID, &segment.StartMS, &segment.EndMS, &segment.Speaker, &segment.Text, &person.Key, &person.MemberID, &person.Name, &person.Department, &person.Label) != nil {
			return nil, ErrDatabase
		}
		if person.Key != "" {
			segment.Person = &person
		}
		segments = append(segments, segment)
	}
	if rows.Err() != nil {
		return nil, ErrDatabase
	}
	return segments, nil
}

// Selection, optional directory creation and all affected transcript rows commit
// together. The revision fences same-name identity changes as well as text edits.
func (s *Store) AssignSpeaker(ctx context.Context, id string, assignment domain.SpeakerAssignment) error {
	if domain.ValidateJobID(id) != nil {
		return domain.ErrJobID
	}
	if err := assignment.Validate(); err != nil {
		return err
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		if err := visible(ctx, tx, id); err != nil {
			return err
		}
		segments, err := primarySpeakerSegments(ctx, tx, id)
		if err != nil {
			return err
		}
		if domain.SpeakerRevision(segments) != assignment.Revision {
			return domain.ErrTranscriptConflict
		}
		var original *domain.Segment
		for i := range segments {
			if segments[i].ID == assignment.Original.ID {
				original = &segments[i]
				break
			}
		}
		if original == nil {
			return domain.ErrTranscriptConflict
		}
		selection := assignment.Selection
		// Text-only correction must not split a voice group or turn a legacy
		// label into a newly assigned person.
		samePerson := original.Speaker == nil && original.Person == nil && selection.MemberID == "" && strings.TrimSpace(selection.Name) == ""
		if p := original.Person; p != nil {
			samePerson = selection.MemberID == p.MemberID && (p.MemberID != "" || strings.TrimSpace(selection.Name) == p.Name)
		} else if original.Speaker != nil {
			samePerson = selection.MemberID == "" && strings.TrimSpace(selection.Name) == *original.Speaker
		}
		if !assignment.All && !selection.SaveMember && samePerson && assignment.Text != nil {
			if err := execute(ctx, tx, `UPDATE transcript_segments SET text=? WHERE job_id=? AND id=?`, strings.TrimSpace(*assignment.Text), id, original.ID); err != nil {
				return err
			}
			return event(ctx, tx, id, "transcript_edited", "Transcript corrected", time.Now().UnixMilli())
		}

		person := domain.SpeakerPerson{Name: strings.TrimSpace(selection.Name), MemberID: selection.MemberID}
		if selection.MemberID != "" {
			if err := tx.QueryRowContext(ctx, `SELECT name,department FROM meeting_members WHERE id=?`, selection.MemberID).Scan(&person.Name, &person.Department); err != nil {
				return domain.ErrResourceMissing
			}
		}
		if selection.SaveMember {
			rows, e := tx.QueryContext(ctx, `SELECT name FROM meeting_members`)
			if e != nil {
				return ErrDatabase
			}
			duplicate := false
			for rows.Next() {
				var name string
				if rows.Scan(&name) != nil {
					rows.Close()
					return ErrDatabase
				}
				duplicate = duplicate || domain.NormalizeMemberName(name) == domain.NormalizeMemberName(person.Name)
			}
			readErr := rows.Err()
			rows.Close()
			if readErr != nil {
				return ErrDatabase
			}
			if duplicate {
				return domain.ErrMemberNameExists
			}
			if selection.NewMemberID == "" {
				return domain.ErrSpeakerPerson
			}
			person.MemberID = selection.NewMemberID
			now := domain.PersistedUTC(time.Now())
			if _, err := tx.ExecContext(ctx, `INSERT INTO meeting_members(id,name,department,sort_order,is_recorder,created_at,updated_at) VALUES(?,?,?,0,0,?,?)`, person.MemberID, person.Name, person.Department, now, now); err != nil {
				return ErrDatabase
			}
		}
		originalKey := domain.SpeakerGroup(*original)
		person.Key = originalKey
		if !assignment.All {
			person.Key = "segment:" + original.ID
		}
		label := person.Name
		if person.Department != "" {
			label += "（" + person.Department + "）"
		}
		base := label
		// Preserve distinct selected identities even if both name and department
		// coincide. Legacy consumers get a readable, unambiguous string projection.
		for suffix := 2; ; suffix++ {
			collision := false
			for _, segment := range segments {
				affected := segment.ID == original.ID || assignment.All && domain.SpeakerGroup(segment) == originalKey
				if affected || segment.Speaker == nil || *segment.Speaker != label {
					continue
				}
				if segment.Person != nil && segment.Person.MemberID == person.MemberID && segment.Person.Name == person.Name && segment.Person.Department == person.Department {
					continue
				}
				collision = true
				break
			}
			if !collision {
				break
			}
			label = fmt.Sprintf("%s · %d", base, suffix)
		}
		person.Label = label
		for _, segment := range segments {
			if segment.ID != original.ID && (!assignment.All || domain.SpeakerGroup(segment) != originalKey) {
				continue
			}
			text := segment.Text
			if assignment.Text != nil {
				text = strings.TrimSpace(*assignment.Text)
			}
			if err := execute(ctx, tx, `UPDATE transcript_segments SET speaker=?,text=? WHERE id=? AND job_id=?`, label, text, segment.ID, id); err != nil {
				return err
			}
			if err := execute(ctx, tx, `INSERT INTO segment_people(segment_id,job_id,speaker_key,member_id,name,department,label) VALUES(?,?,?,?,?,?,?) ON CONFLICT(segment_id) DO UPDATE SET speaker_key=excluded.speaker_key,member_id=excluded.member_id,name=excluded.name,department=excluded.department,label=excluded.label`, segment.ID, id, person.Key, person.MemberID, person.Name, person.Department, person.Label); err != nil {
				return err
			}
		}
		return event(ctx, tx, id, "transcript_edited", "Speaker assignment updated", time.Now().UnixMilli())
	})
}
