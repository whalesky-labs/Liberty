package domain

// An exported historical AI run keeps its recorded participant identities even
// if the directory or the current meeting has subsequently been edited.
func MinutesSnapshotMembers(payload MinutesPayload) []MeetingMember {
	members := []MeetingMember{}
	seen := map[string]bool{}
	for _, participant := range payload.Participants {
		key := participant.MemberID + "\x00" + participant.ResolvedName
		if seen[key] {
			continue
		}
		seen[key] = true
		members = append(members, MeetingMember{ID: participant.MemberID, Name: participant.ResolvedName, Department: participant.Department, SortOrder: participant.SortOrder})
	}
	for _, report := range payload.SpeakerReports {
		key := report.MemberID + "\x00" + report.ResolvedName
		if seen[key] {
			continue
		}
		seen[key] = true
		members = append(members, MeetingMember{ID: report.MemberID, Name: report.ResolvedName, Department: report.Department, SortOrder: report.SortOrder})
	}
	return members
}
