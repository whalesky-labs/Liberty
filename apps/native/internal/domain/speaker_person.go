package domain

import (
	"errors"
	"sort"
	"strings"
	"unicode/utf8"
)

var ErrSpeakerPerson = errors.New("speaker_person_invalid")
var ErrMemberNameExists = errors.New("member_name_exists")

// SpeakerPerson is a Native-only, explicit identity snapshot. The legacy and
// remote segment wire format stays unchanged; Speaker is its readable label.
// Key identifies the voice group in this meeting, independently of its name.
type SpeakerPerson struct {
	Key        string
	MemberID   string
	Name       string
	Department string
	Label      string
}

type PersonSelection struct {
	MemberID    string
	Name        string
	SaveMember  bool
	NewMemberID string
}

type SpeakerAssignment struct {
	Original  Segment
	All       bool
	Selection PersonSelection
	Text      *string
	Revision  string
}

func SpeakerGroup(segment Segment) string {
	if segment.Person != nil {
		return segment.Person.Key
	}
	if segment.Speaker == nil {
		return "label:"
	}
	return "label:" + *segment.Speaker
}

func (a SpeakerAssignment) Validate() error {
	p := a.Selection
	if a.Original.ID == "" || len(a.Original.ID) > 256 || len(a.Revision) != 64 || a.All && a.Text != nil || len(p.MemberID) > 256 {
		return ErrSpeakerPerson
	}
	allowUnassigned := a.Text != nil && !a.All && !p.SaveMember && a.Original.Speaker == nil && a.Original.Person == nil
	if p.MemberID == "" && ((!allowUnassigned && strings.TrimSpace(p.Name) == "") || len(p.Name) > 256 || !utf8.ValidString(p.Name) || strings.ContainsAny(p.Name, "\x00\r\n")) {
		return ErrSpeakerPerson
	}
	if p.MemberID != "" && p.SaveMember {
		return ErrSpeakerPerson
	}
	if a.Text != nil {
		e := SegmentEdit{Original: a.Original, Text: *a.Text}
		if e.Validate() != nil {
			return ErrTranscriptEdit
		}
	}
	return nil
}

// Includes identity snapshots in the mutation fence without changing the
// historical/remote JSON segment contract or existing summary hashes.
func SpeakerRevision(segments []Segment) string {
	type evidence struct {
		Segment Segment
		Person  *SpeakerPerson
	}
	values := make([]evidence, len(segments))
	for i, s := range segments {
		values[i] = evidence{s, s.Person}
	}
	data, _ := SummaryJSON(values)
	return SummaryHash(data)
}

// Explicit selections take precedence over directory name matching. Snapshots
// remain usable when a directory entry is renamed or removed.
func (r Result) SpeakerMembers(directory []MeetingMember) []MeetingMember {
	result := append([]MeetingMember(nil), directory...)
	seen := map[string]bool{}
	for _, segment := range r.PrimarySegments() {
		p := segment.Person
		if p == nil || seen[p.Label] {
			continue
		}
		seen[p.Label] = true
		// Prevent a custom name from accidentally binding to a namesake.
		filtered := result[:0]
		for _, member := range result {
			if NormalizeMemberName(member.Name) != NormalizeMemberName(p.Label) && (p.MemberID == "" || member.ID != p.MemberID) {
				filtered = append(filtered, member)
			}
		}
		result = filtered
		if p.MemberID != "" {
			result = append(result, MeetingMember{ID: p.MemberID, Name: p.Label, Department: p.Department})
		}
	}
	return result
}

// PersonEvidence is separate from the legacy transcript JSON hash. Existing
// drafts/runs without explicit assignments keep their original evidence.
func PersonEvidence(segments []Segment) string {
	type entry struct {
		ID     string
		Person *SpeakerPerson
	}
	values := []entry{}
	for _, s := range segments {
		if s.Person != nil {
			values = append(values, entry{s.ID, s.Person})
		}
	}
	if len(values) == 0 {
		return ""
	}
	sort.Slice(values, func(i, j int) bool { return values[i].ID < values[j].ID })
	data, _ := SummaryJSON(values)
	return SummaryHash(data)
}

// Verified diarization and explicitly assigned people both support attribution.
// Unverified legacy labels are never promoted by their presence alone.
func (r Result) HasSummarySpeakers() bool {
	if r.Job.DiarizationStatus == "legacy_unverified" {
		return false
	}
	if r.Job.DiarizationStatus == "completed" && len(r.Speakers) > 0 {
		return true
	}
	for _, segment := range r.PrimarySegments() {
		if segment.Person != nil {
			return true
		}
	}
	return false
}
