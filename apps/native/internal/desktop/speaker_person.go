package desktop

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/domain"
)

func (v *ResultView) personSelector(c *ui.Context, all bool) {
	p := v.People
	if p == nil || p.Original == nil {
		return
	}
	ui.Column(c).FillWidth().Gap(10).Padding(12).Radius(8).Background(palette(c).Subpanel).Children(func() {
		if all {
			count := 0
			for _, s := range v.Client.Result.PrimarySegments() {
				if domain.SpeakerGroup(s) == domain.SpeakerGroup(*p.Original) {
					count++
				}
			}
			ui.Text(c, fmt.Sprintf(v.text("设置讲话人 · 本场会议 %d 个片段", "Set speaker · %d segments in this meeting"), count)).FillWidth().Role(ui.RoleHeading).Level(3)
		}
		ui.TextInput(c, &p.Query).FillWidth().Label(v.text("搜索人员姓名或部门", "Search name or department")).Placeholder(v.text("搜索姓名或部门", "Search name or department")).Disabled(p.Busy)
		labels := []string{v.text("自定义姓名", "Custom name")}
		ids := []string{""}
		for _, member := range p.Members {
			if p.Query != "" && !strings.Contains(strings.ToLower(member.Name+" "+member.Department), strings.ToLower(strings.TrimSpace(p.Query))) && member.ID != p.MemberID {
				continue
			}
			label := member.Name
			if member.Department != "" {
				label += " · " + member.Department
			}
			label = fmt.Sprintf("%s (%d)", label, len(labels))
			labels = append(labels, label)
			ids = append(ids, member.ID)
		}
		found := p.MemberID == ""
		for _, id := range ids {
			found = found || id == p.MemberID
		}
		if !found {
			labels = append(labels, v.text("人员已不可用：", "Person unavailable: ")+p.Name)
			ids = append(ids, p.MemberID)
		}
		selected := labels[0]
		for i, id := range ids {
			if id == p.MemberID {
				selected = labels[i]
			}
		}
		ui.Text(c, v.text("选择人员或填写姓名", "Choose a person or enter a name")).FontSize(12)
		if selectControl(c, &selected, labels).FillWidth().Label(v.text("讲话人", "Speaker")).Disabled(p.Busy).Changed() {
			for i, label := range labels {
				if label == selected {
					p.MemberID = ids[i]
					p.SaveMember = false
					for _, member := range p.Members {
						if member.ID == p.MemberID {
							p.Name = member.Name
						}
					}
				}
			}
		}
		if p.MemberID == "" {
			ui.TextInput(c, &p.Name).FillWidth().Label(v.text("自定义姓名", "Custom name")).Placeholder(v.text("填写姓名，仅用于本场会议", "Enter a name for this meeting")).Disabled(p.Busy)
			ui.Checkbox(c, &p.SaveMember, v.text("同时保存到人员管理", "Also save to People")).Disabled(p.Busy)
		}
		if p.Loading {
			ui.Text(c, v.text("正在读取人员…", "Loading people…")).Role(ui.RoleStatus)
		}
		if p.LoadError != nil {
			ui.Text(c, v.text("人员读取失败，仍可填写自定义姓名。", "Could not load people. You can still enter a custom name.")).FillWidth().TextColor(c.Theme().Warning)
			if textButton(c, v.text("重试读取", "Retry loading")).Clicked() {
				p.Refresh()
			}
		}
		if p.Error != nil {
			message := v.text("保存失败，选择已保留，请重试。", "Save failed. Your selection is retained; please retry.")
			switch {
			case errors.Is(p.Error, domain.ErrMemberNameExists):
				message = v.text("已有同名人员，请从列表选择；另一位同名人员请先在人员管理补充部门。", "This name already exists. Choose a person from the list; add a department in People for a namesake.")
			case errors.Is(p.Error, domain.ErrSpeakerPerson):
				message = v.text("请填写姓名或选择已有人员。", "Enter a name or select a person.")
			case errors.Is(p.Error, domain.ErrTranscriptConflict):
				message = v.text("原文已更新，请保留修改并重新核对。", "The transcript changed. Keep your edits and review it again.")
			}
			ui.Text(c, message).FillWidth().TextColor(c.Theme().Danger).Role(ui.RoleAlert)
		}
		if all {
			ui.Row(c).Gap(8).Wrap().Children(func() {
				if ui.PrimaryButton(c, v.text("应用到该讲话人的全部片段", "Apply to all segments of this speaker")).Disabled(p.Busy || v.Actions != nil && v.Actions.Busy).Clicked() {
					p.Save(nil)
				}
				if ui.Button(c, v.text("取消", "Cancel")).Disabled(p.Busy).Clicked() {
					p.Cancel()
				}
			})
		}
	})
}

func (v *ResultView) segmentTools(c *ui.Context, r *domain.Result, s domain.Segment) {
	clock := fmt.Sprintf("%02d:%02d", s.StartMS/60000, s.StartMS/1000%60)
	if v.Playback != nil && r.Job.Source == "local" && s.EndMS > s.StartMS {
		if textButton(c, "▷ "+clock).Label(v.text("回听此句：", "Listen to segment: ") + clock).Clicked() {
			v.Playback.Play(s.ID)
		}
	} else {
		ui.Text(c, clock).FontSize(12).TextColor(c.Theme().TextMuted)
	}
	if v.People != nil {
		if textButton(c, v.speakerLabel(s)).Label(v.text("设置讲话人：", "Set speaker: ") + v.speakerLabel(s)).Disabled(!v.EditingEnabled || !r.CanEditTranscript() || v.People.Busy || v.Actions != nil && (v.Actions.Busy || v.Actions.Correction != nil)).Clicked() {
			if v.People.Original == nil {
				v.People.Begin(*r, s, true)
			}
			if v.OpenPeople != nil {
				v.OpenPeople()
			}
		}
	} else {
		ui.Text(c, v.speakerLabel(s)).FontSize(12)
	}
	ui.Row(c).Grow(1)
	if v.EditingEnabled && r.CanEditTranscript() && v.Actions != nil && v.Actions.Correction == nil && textButton(c, v.text("校对此句", "Correct segment")).Disabled(v.Actions.Busy || v.People != nil && (v.People.Busy || v.People.Original != nil)).Clicked() {
		v.Actions.BeginCorrection(s)
		if v.People != nil {
			v.People.Begin(*r, s, false)
		}
	}
}
