package domain

import "testing"

func TestSpeakerSnapshotsOverrideDirectoryWithoutGuessingNamesakes(t *testing.T) {
	name := "Same"
	r := Result{Transcript: []Segment{{ID: "one", Speaker: &name, Person: &SpeakerPerson{Key: "label:A", MemberID: "first", Name: "Same", Department: "Original", Label: "Same"}}}}
	members := r.SpeakerMembers([]MeetingMember{{ID: "first", Name: "Renamed", Department: "Changed"}, {ID: "second", Name: "Same", Department: "Other"}})
	matched := memberForName(members, "Same")
	if matched == nil || matched.ID != "first" || matched.Department != "Original" {
		t.Fatal("explicit snapshot lost to current namesake", members)
	}
	if memberForName([]MeetingMember{{ID: "one", Name: "Same"}, {ID: "two", Name: "Same"}}, "Same") != nil {
		t.Fatal("ambiguous name guessed")
	}
	r.Transcript[0].Person.MemberID = ""
	if memberForName(r.SpeakerMembers(members), "Same") != nil {
		t.Fatal("custom name inferred a directory identity")
	}
	before := SpeakerRevision(r.Transcript)
	r.Transcript[0].Person.MemberID = "other"
	if SpeakerRevision(r.Transcript) == before {
		t.Fatal("identity change escaped conflict fence")
	}
}

func TestHistoricalMinutesKeepRecordedNameAndDepartment(t *testing.T) {
	run := "history"
	payload := MinutesPayload{SchemaVersion: 2, SourceSummaryRunID: &run, Participants: []MinutesParticipant{{MemberID: "p1", SpeakerLabel: "Then", ResolvedName: "Then", Department: "Original"}}, SpeakerReports: []MinutesReport{{MinutesParticipant: MinutesParticipant{MemberID: "p1", SpeakerLabel: "Then", ResolvedName: "Then", Department: "Original"}, Summary: []string{"Recorded statement"}}}}
	r := Result{Job: JobSummary{Title: "Synthetic"}}
	source := SummaryExportSource{RunID: &run, MinutesPayload: payload}
	doc := BuildMinutesDocument(r, source, MinutesSnapshotMembers(payload))
	if len(doc.SpeechBlocks) != 1 || doc.SpeechBlocks[0].Name != "Then" || doc.SpeechBlocks[0].Department != "Original" {
		t.Fatal("historical participant changed")
	}
}

func TestManualAssignmentCanAttributeSummaryWithoutDiarization(t *testing.T) {
	name := "Unverified label"
	r := Result{Job: JobSummary{DiarizationStatus: "disabled"}, Transcript: []Segment{{ID: "one", Speaker: &name}}}
	if r.HasSummarySpeakers() {
		t.Fatal("unverified string promoted to attribution")
	}
	r.Transcript[0].Person = &SpeakerPerson{Key: "one", Name: "Confirmed", Label: "Confirmed"}
	if !r.HasSummarySpeakers() {
		t.Fatal("manual attribution unavailable")
	}
	r.Job.DiarizationStatus = "legacy_unverified"
	if r.HasSummarySpeakers() {
		t.Fatal("legacy uncertainty bypassed")
	}
}
