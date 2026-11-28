package jobdb

import (
	"context"
	"errors"
	"fmt"
	"liberty.local/liberty/internal/domain"
	"liberty.local/liberty/internal/infrastructure/repositories/legacydb"
	"os"
	"path/filepath"
	"testing"
)

func TestSpeakerAssignmentsPersistIdentityScopeAndAtomicDirectory(t *testing.T) {
	ctx := context.Background()
	store, seed := summaryStore(t)
	id := seed.Execution.Run.JobID
	if _, err := store.db.Exec(`UPDATE jobs SET overall_status='completed',diarization_status='disabled' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	for _, segment := range []struct{ id, speaker string }{{"s1", "A"}, {"s2", "A"}, {"s3", "B"}} {
		if _, err := store.db.Exec(`INSERT INTO transcript_segments(id,job_id,segment_type,start_ms,end_ms,speaker,text,segment_order) VALUES(?,?,'transcript',0,1000,?,'Synthetic',0)`, segment.id, id, segment.speaker); err != nil {
			t.Fatal(err)
		}
	}
	for _, member := range []domain.MeetingMember{{ID: "m1", Name: "Namesake", Department: "Research"}, {ID: "m2", Name: "Namesake", Department: "Operations"}} {
		if err := store.SaveMember(ctx, member); err != nil {
			t.Fatal(err)
		}
	}
	read := func() domain.Result {
		t.Helper()
		reader, err := legacydb.Open(ctx, store.path)
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		r, err := reader.ReadResult(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := read()
	a := domain.SpeakerAssignment{Original: r.Transcript[0], All: true, Revision: domain.SpeakerRevision(r.Transcript), Selection: domain.PersonSelection{MemberID: "m1"}}
	if err := store.AssignSpeaker(ctx, id, a); err != nil {
		t.Fatal(err)
	}
	r = read()
	if r.Transcript[0].Person.MemberID != "m1" || r.Transcript[1].Person.MemberID != "m1" || r.Transcript[2].Person != nil {
		t.Fatal("group assignment escaped scope")
	}
	a = domain.SpeakerAssignment{Original: r.Transcript[0], Revision: domain.SpeakerRevision(r.Transcript), Selection: domain.PersonSelection{MemberID: "m2"}}
	if err := store.AssignSpeaker(ctx, id, a); err != nil {
		t.Fatal(err)
	}
	r = read()
	if r.Transcript[0].Person.MemberID != "m2" || r.Transcript[1].Person.MemberID != "m1" || *r.Transcript[0].Speaker == *r.Transcript[1].Speaker {
		t.Fatal("namesakes or single-segment identities merged")
	}
	if err := store.RemoveMember(ctx, "m2"); err != nil {
		t.Fatal(err)
	}
	r = read()
	if r.Transcript[0].Person.Name != "Namesake" || r.Transcript[0].Person.Department != "Operations" {
		t.Fatal("directory deletion removed snapshot")
	}
	a = domain.SpeakerAssignment{Original: r.Transcript[2], Revision: domain.SpeakerRevision(r.Transcript), Selection: domain.PersonSelection{Name: "Synthetic new person", SaveMember: true, NewMemberID: "created"}}
	stale := a
	a.Revision = domain.SummaryHash([]byte("stale"))
	if err := store.AssignSpeaker(ctx, id, a); !errors.Is(err, domain.ErrTranscriptConflict) {
		t.Fatal("stale mutation accepted", err)
	}
	members, _ := store.Members(ctx)
	if len(members) != 1 {
		t.Fatal("failed assignment left directory record")
	}
	if err := store.AssignSpeaker(ctx, id, stale); err != nil {
		t.Fatal(err)
	}
	r = read()
	if r.Transcript[2].Person.MemberID != "created" {
		t.Fatal("new directory identity missing")
	}
	if err := store.AssignSpeaker(ctx, id, stale); !errors.Is(err, domain.ErrTranscriptConflict) {
		t.Fatal("stale retry accepted", err)
	}
	members, _ = store.Members(ctx)
	if len(members) != 2 {
		t.Fatal("retry duplicated person")
	}
	a = domain.SpeakerAssignment{Original: r.Transcript[1], Revision: domain.SpeakerRevision(r.Transcript), Selection: domain.PersonSelection{Name: "Namesake", SaveMember: true, NewMemberID: "duplicate"}}
	if err := store.AssignSpeaker(ctx, id, a); !errors.Is(err, domain.ErrMemberNameExists) {
		t.Fatal("duplicate directory name accepted", err)
	}
	text := "Corrected text"
	a.Selection = domain.PersonSelection{Name: "Guest"}
	a.Text = &text
	if err := store.AssignSpeaker(ctx, id, a); err != nil {
		t.Fatal(err)
	}
	r = read()
	if r.Transcript[1].Person.MemberID != "" || r.Transcript[1].Person.Name != "Guest" || r.Transcript[1].Text != text {
		t.Fatal("custom single correction not retained")
	}
	if _, err := store.db.Exec(`UPDATE transcript_segments SET speaker='Legacy rename' WHERE id='s1'`); err != nil {
		t.Fatal(err)
	}
	r = read()
	if r.Transcript[0].Person != nil {
		t.Fatal("legacy rename retained stale identity")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := legacydb.Open(ctx, store.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	r, err = reader.ReadResult(ctx, id)
	if err != nil || r.Transcript[2].Person.MemberID != "created" {
		t.Fatal("reopen lost assignment", err)
	}
}

func TestSameTextIdentityChangeInvalidatesManualNotes(t *testing.T) {
	ctx := context.Background()
	store, seed := summaryStore(t)
	id := seed.Execution.Run.JobID
	if _, err := store.db.Exec(`UPDATE jobs SET overall_status='completed',diarization_status='disabled' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO transcript_segments(id,job_id,segment_type,start_ms,end_ms,speaker,text,segment_order) VALUES('s1',?,'transcript',0,1000,'Original','Synthetic',0)`, id); err != nil {
		t.Fatal(err)
	}
	for _, member := range []domain.MeetingMember{{ID: "one", Name: "Same"}, {ID: "two", Name: "Same"}} {
		if err := store.SaveMember(ctx, member); err != nil {
			t.Fatal(err)
		}
	}
	reader, err := legacydb.Open(ctx, store.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func() domain.Result {
		t.Helper()
		r, err := reader.ReadResult(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := read()
	assignment := domain.SpeakerAssignment{Original: r.Transcript[0], All: true, Revision: domain.SpeakerRevision(r.Transcript), Selection: domain.PersonSelection{MemberID: "one"}}
	if err := store.AssignSpeaker(ctx, id, assignment); err != nil {
		t.Fatal(err)
	}
	r = read()
	data, _ := domain.SummaryJSON(r.PrimarySegments())
	draft := domain.MeetingDraft{TranscriptSHA256: domain.SummaryHash(data), PeopleSHA256: domain.PersonEvidence(r.PrimarySegments()), Summary: domain.Summary{Overview: "Manual"}}
	if err := store.SaveMeetingDraft(ctx, id, draft); err != nil {
		t.Fatal(err)
	}
	draft.Revision = 1
	assignment.Original = r.Transcript[0]
	assignment.Revision = domain.SpeakerRevision(r.PrimarySegments())
	assignment.Selection.MemberID = "two"
	if err := store.AssignSpeaker(ctx, id, assignment); err != nil {
		t.Fatal(err)
	}
	changed := read()
	if *changed.Transcript[0].Speaker != *r.Transcript[0].Speaker || !changed.SummarySourceChanged || changed.Summary.Overview != "Manual" {
		t.Fatal("same-text identity change missed review or changed notes")
	}
	if err := store.SaveMeetingDraft(ctx, id, draft); !errors.Is(err, domain.ErrMeetingDraftConflict) {
		t.Fatal("stale identity accepted", err)
	}
}

func TestTextCorrectionDoesNotAssignUnknownSpeaker(t *testing.T) {
	ctx := context.Background()
	store, seed := summaryStore(t)
	id := seed.Execution.Run.JobID
	if _, err := store.db.Exec(`UPDATE jobs SET overall_status='completed',diarization_status='disabled' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO transcript_segments(id,job_id,segment_type,start_ms,end_ms,speaker,text,segment_order) VALUES('s1',?,'transcript',0,1000,NULL,'Synthetic',0)`, id); err != nil {
		t.Fatal(err)
	}
	reader, err := legacydb.Open(ctx, store.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	r, err := reader.ReadResult(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	text := "Corrected"
	a := domain.SpeakerAssignment{Original: r.Transcript[0], Revision: domain.SpeakerRevision(r.Transcript), Text: &text}
	if err := store.AssignSpeaker(ctx, id, a); err != nil {
		t.Fatal(err)
	}
	r, err = reader.ReadResult(ctx, id)
	if err != nil || r.Transcript[0].Speaker != nil || r.Transcript[0].Person != nil || r.Transcript[0].Text != text {
		t.Fatal("text correction invented speaker", err)
	}
}

func TestMeetingWorkspaceAcceptanceFixture(t *testing.T) {
	directory := os.Getenv("LIBERTY_MEETING_ACCEPTANCE_PROFILE")
	if !filepath.IsAbs(directory) {
		t.Skip("explicit isolated GUI fixture directory required")
	}
	if entries, err := os.ReadDir(directory); err != nil || len(entries) != 0 {
		t.Fatal("GUI fixture requires an empty directory")
	}
	ctx := context.Background()
	store, _, err := OpenPrepared(ctx, filepath.Join(directory, "liberty.sqlite3"), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	input := domain.JobInput{Job: domain.JobSummary{ID: "job-1700000000000-991", Title: "会议工作区验收", CreatedAt: "2026-11-28T02:00:00Z", Lang: "zh-CN", EnableSpeaker: true, SourceFiles: []domain.SourceFile{{ID: "synthetic-file", Name: "合成会议.wav", Kind: "audio", SizeLabel: "合成样本"}}}, SourcePath: filepath.Join(directory, "synthetic.wav")}
	if err := store.Create(ctx, input); err != nil {
		t.Fatal(err)
	}
	lease, err := store.Begin(ctx, input.Job.ID, 1000)
	if err != nil {
		t.Fatal(err)
	}
	texts := []string{"这是一段用于验证会议工作区的合成原文。", "打开会议后先阅读逐字稿，再按需要整理纪要。", "讲话人可以选择人员管理中的记录，也可以填写自定义姓名。", "保存本句时，其他片段不会随之修改。", "人工纪要独立保存，AI 整理是可选步骤。", "最后可以从统一的导出入口保存结果。"}
	segments := []domain.Segment{}
	for i, text := range texts {
		name := fmt.Sprint(i % 2)
		segments = append(segments, domain.Segment{ID: fmt.Sprintf("s%d", i), StartMS: uint64(i * 3000), EndMS: uint64((i + 1) * 3000), Speaker: &name, Text: text})
	}
	if err := store.Complete(ctx, domain.Completion{Lease: lease, FinishedAtMS: 5000, Result: domain.RunnerResult{ProtocolVersion: 2, ASRBackend: "funasr", DiarizationStatus: "completed", Transcript: segments, Speakers: segments, Warnings: []domain.RunnerWarning{}}}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []domain.MeetingMember{{ID: "person-design", Name: "合成人员", Department: "设计部"}, {ID: "person-product", Name: "合成人员", Department: "产品部"}} {
		if err := store.SaveMember(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	// No runtime preparation, network service or credentials are configured.
}
