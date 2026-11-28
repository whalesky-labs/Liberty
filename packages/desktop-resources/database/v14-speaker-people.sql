CREATE TABLE segment_people (
    segment_id TEXT PRIMARY KEY REFERENCES transcript_segments(id) ON DELETE CASCADE,
    job_id TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    speaker_key TEXT NOT NULL,
    member_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    department TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL
);
CREATE INDEX segment_people_job ON segment_people(job_id);
-- Older writers can still edit the string projection. Drop its explicit
-- identity when it no longer agrees; never silently bind the replacement name.
CREATE TRIGGER segment_people_renamed AFTER UPDATE OF speaker ON transcript_segments
WHEN NEW.speaker IS NOT OLD.speaker
BEGIN
    DELETE FROM segment_people WHERE segment_id=NEW.id;
END;
ALTER TABLE meeting_drafts ADD COLUMN people_sha256 TEXT NOT NULL DEFAULT '';
