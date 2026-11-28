package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/domain"
)

func (v *Meetings) openMeetingRow(job domain.JobSummary) {
	if job.OverallStatus == "completed" && v.CanReadResult(job) {
		v.OpenResult(job.ID, v.Locale)
	} else if v.CanReadJob(job) {
		v.OpenDetail(job.ID)
	}
}

func (v *Meetings) compactTable(c *ui.Context) {
	// Size to the rows, shrinking only when the window needs a scroll viewport.
	contentScroll(c).FillWidth().MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Role(ui.RoleList).Label(v.msg("queueTitle")).Children(func() {
			for index, job := range v.Client.Jobs {
				if index > 0 {
					separator(c)
				}
				row := ui.Row(c.Key(job.Source+":"+job.ID)).FillWidth().Padding(0, 14).Gap(12).AlignItems(ui.Center).
					Role(ui.RoleListItem).PositionInSet(max(1, v.Client.Page.From)+index, v.Client.Page.Total)
				row.Children(func() {
					metadata := fmt.Sprintf("%s · %d %s", createdText(v.Locale, job.CreatedAt), job.DurationMinutes, v.text("分钟", "min"))
					open := ui.ButtonBase(c).Grow(1).Shrink(1).MinWidth(0).Column().AlignItems(ui.Stretch).Justify(ui.Start).
						Padding(12, 0).Gap(5).TextColor(c.Theme().Text).Label(v.text("打开会议：", "Open meeting: ") + job.Title).Description(metadata).Disabled(!v.CanReadJob(job))
					if open.Hovered() && v.CanReadJob(job) {
						row.Background(palette(c).NavHover)
					}
					open.Children(func() {
						ui.Text(c, job.Title).FontSize(15).SingleLine().Tooltip(job.Title)
						ui.Text(c, metadata).FontSize(12).SingleLine().TextColor(c.Theme().TextMuted)
					})
					if open.Clicked() {
						v.openMeetingRow(job)
					}
					ui.Row(c).Shrink(0).Children(func() { statusBadge(c, v.Locale, job.OverallStatus) })
					more := ui.ButtonBase(c).Label(v.text("更多操作：", "More actions: ")+job.Title).Size(32, 32).Radius(6).TextColor(c.Theme().TextMuted)
					if more.Hovered() {
						more.Background(palette(c).NavHover)
					}
					more.Children(func() { ui.Text(c, "···").FontSize(18) }).PopoverMenuButton(func(menu *ui.Menu) {
						if menu.Item(v.text("打开会议", "Open meeting")).Disabled(!v.CanReadJob(job)).Chosen() {
							v.openMeetingRow(job)
						}
						if job.OverallStatus == "failed" && menu.Item(v.text("重试", "Retry")).Disabled(!v.CanRetry(job)).Chosen() {
							v.retry(job)
						}
						if menu.Item(v.text("删除", "Delete")).Disabled(!v.CanDelete(job)).Chosen() {
							v.Actions.Delete(job.ID, job.Title)
						}
					})
				})
			}
		})
	})
}
