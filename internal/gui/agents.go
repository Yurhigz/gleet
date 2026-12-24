package gui

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"gleet/internal/fleet"
)

var agentTableHeaders = []string{"STATUS", "HOSTNAME", "POLICY", "OUTPUT", "CHECKIN"}

// AgentsView displays the Fleet agents table alongside the selected agent detail panel.
type AgentsView struct {
	snapshot fleet.Snapshot
	filtered []fleet.AgentView
	filter   fleet.FilterOptions
	selected int

	table       *widget.Table
	emptyLabel  *widget.Label
	detailCard  *widget.Card
	detailValue map[string]*widget.Label
	detailHint  *widget.Label
	detailBody  *fyne.Container

	root fyne.CanvasObject
}

// NewAgentsView creates an empty AgentsView ready to receive Fleet snapshots.
func NewAgentsView() *AgentsView {
	v := &AgentsView{
		filter:      fleet.FilterOptions{Status: fleet.StatusAll},
		selected:    -1,
		detailValue: make(map[string]*widget.Label),
	}

	v.table = widget.NewTable(
		func() (int, int) {
			return len(v.filtered), len(agentTableHeaders)
		},
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("placeholder")
			lbl.Truncation = fyne.TextTruncateEllipsis
			return lbl
		},
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			v.updateCell(id, obj.(*widget.Label))
		},
	)
	v.table.ShowHeaderRow = true
	v.table.ShowHeaderColumn = false
	v.table.StickyRowCount = 0
	v.table.CreateHeader = func() fyne.CanvasObject {
		return widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	v.table.UpdateHeader = func(id widget.TableCellID, obj fyne.CanvasObject) {
		lbl := obj.(*widget.Label)
		if id.Row == -1 && id.Col >= 0 && id.Col < len(agentTableHeaders) {
			lbl.SetText(agentTableHeaders[id.Col])
		} else {
			lbl.SetText("")
		}
	}
	v.table.SetColumnWidth(0, 92)
	v.table.SetColumnWidth(1, 185)
	v.table.SetColumnWidth(2, 165)
	v.table.SetColumnWidth(3, 115)
	v.table.SetColumnWidth(4, 96)
	v.table.OnSelected = func(id widget.TableCellID) {
		if id.Row < 0 || id.Row >= len(v.filtered) {
			return
		}
		v.selected = id.Row
		v.renderDetail()
	}

	v.emptyLabel = widget.NewLabel("No agents match the current filter.")
	v.emptyLabel.Alignment = fyne.TextAlignCenter

	tableStack := container.NewStack(v.table, container.NewCenter(v.emptyLabel))

	v.detailHint = widget.NewLabel("Select an agent to inspect details.")
	v.detailBody = container.NewVBox(
		v.detailSection("Agent"),
		v.detailRow("Status"),
		v.detailRow("Agent ID"),
		v.detailRow("Hostname"),
		v.detailRow("IPs"),
		v.detailRow("OS / Arch"),
		v.detailRow("Version"),
		widget.NewSeparator(),
		v.detailSection("Policy"),
		v.detailRow("Policy Name"),
		v.detailRow("Policy ID"),
		v.detailRow("Namespace"),
		widget.NewSeparator(),
		v.detailSection("Output"),
		v.detailRow("Output Type"),
		v.detailRow("Output ID"),
		v.detailRow("Output Hosts"),
		widget.NewSeparator(),
		v.detailSection("Timestamps"),
		v.detailRow("Last Checkin"),
		v.detailRow("Enrolled At"),
	)
	v.detailCard = widget.NewCard("Agent Details", "", container.NewStack(v.detailHint, v.detailBody))
	detailScroll := container.NewVScroll(v.detailCard)

	split := container.NewHSplit(tableStack, detailScroll)
	split.SetOffset(0.60)
	v.root = split

	v.syncEmptyState()
	v.renderDetail()
	return v
}

// CanvasObject returns the root Fyne object for this view.
func (v *AgentsView) CanvasObject() fyne.CanvasObject {
	return v.root
}

// SetSnapshot replaces the Fleet snapshot and reapplies active filters.
func (v *AgentsView) SetSnapshot(snap fleet.Snapshot) {
	var preserveID string
	if sel, ok := v.Selected(); ok {
		preserveID = sel.ID
	}
	v.snapshot = snap
	v.recomputeFiltered(preserveID)
}

// SetFilter updates filter criteria while preserving the selected agent when still visible.
func (v *AgentsView) SetFilter(opts fleet.FilterOptions) {
	var preserveID string
	if sel, ok := v.Selected(); ok {
		preserveID = sel.ID
	}
	v.filter = opts
	v.recomputeFiltered(preserveID)
}

// Filter returns the active filter options.
func (v *AgentsView) Filter() fleet.FilterOptions {
	return v.filter
}

// Snapshot returns the latest unfiltered snapshot.
func (v *AgentsView) Snapshot() fleet.Snapshot {
	return v.snapshot
}

// FilteredCount returns the number of agents matching the current filter.
func (v *AgentsView) FilteredCount() int {
	return len(v.filtered)
}

// Selected returns the currently selected AgentView, if any.
func (v *AgentsView) Selected() (fleet.AgentView, bool) {
	if len(v.filtered) == 0 || v.selected < 0 || v.selected >= len(v.filtered) {
		return fleet.AgentView{}, false
	}
	return v.filtered[v.selected], true
}

func (v *AgentsView) recomputeFiltered(preserveID string) {
	v.filtered = fleet.FilterAgents(v.snapshot.Agents, v.filter)
	if len(v.filtered) == 0 {
		v.selected = -1
		v.table.UnselectAll()
	} else {
		v.selected = 0
		if preserveID != "" {
			for i, a := range v.filtered {
				if a.ID == preserveID {
					v.selected = i
					break
				}
			}
		}
		v.table.Select(widget.TableCellID{Row: v.selected, Col: 0})
	}
	v.table.Refresh()
	v.syncEmptyState()
	v.renderDetail()
}

func (v *AgentsView) syncEmptyState() {
	if len(v.filtered) == 0 {
		v.emptyLabel.Show()
	} else {
		v.emptyLabel.Hide()
	}
}

func (v *AgentsView) updateCell(id widget.TableCellID, lbl *widget.Label) {
	if id.Row < 0 || id.Row >= len(v.filtered) {
		lbl.SetText("")
		lbl.Importance = widget.MediumImportance
		lbl.TextStyle = fyne.TextStyle{}
		return
	}

	a := v.filtered[id.Row]
	refTime := v.snapshot.FetchedAt
	if refTime.IsZero() {
		refTime = time.Now()
	}

	lbl.Importance = widget.MediumImportance
	lbl.TextStyle = fyne.TextStyle{}

	switch id.Col {
	case 0:
		lbl.TextStyle = fyne.TextStyle{Bold: true}
		if a.Active {
			lbl.Importance = widget.SuccessImportance
			lbl.SetText("ACTIVE")
		} else {
			lbl.Importance = widget.DangerImportance
			lbl.SetText("INACTIVE")
		}
	case 1:
		lbl.SetText(dashIfEmpty(a.Hostname))
	case 2:
		policy := a.PolicyName
		if policy == "" {
			policy = a.PolicyID
		}
		lbl.SetText(dashIfEmpty(policy))
	case 3:
		lbl.SetText(dashIfEmpty(a.OutputType))
	case 4:
		lbl.SetText(formatCheckinAge(a.LastCheckin, refTime))
	default:
		lbl.SetText("")
	}
}

func (v *AgentsView) detailSection(title string) fyne.CanvasObject {
	lbl := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	lbl.Importance = widget.HighImportance
	return lbl
}

func (v *AgentsView) detailRow(field string) fyne.CanvasObject {
	key := widget.NewLabelWithStyle(field+":", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	val := widget.NewLabel("-")
	val.Wrapping = fyne.TextWrapWord
	val.Selectable = true
	v.detailValue[field] = val
	return container.NewBorder(nil, nil, key, nil, val)
}

func (v *AgentsView) renderDetail() {
	a, ok := v.Selected()
	if !ok {
		v.detailCard.SetSubTitle("")
		v.detailHint.Show()
		v.detailBody.Hide()
		return
	}

	v.detailHint.Hide()
	v.detailBody.Show()
	v.detailCard.SetSubTitle(dashIfEmpty(a.Hostname))

	refTime := v.snapshot.FetchedAt
	if refTime.IsZero() {
		refTime = time.Now()
	}

	statusLbl := v.detailValue["Status"]
	if a.Active {
		statusLbl.Importance = widget.SuccessImportance
		statusLbl.SetText(fmt.Sprintf("ACTIVE (raw: %s)", dashIfEmpty(a.RawStatus)))
	} else {
		statusLbl.Importance = widget.DangerImportance
		statusLbl.SetText(fmt.Sprintf("INACTIVE (raw: %s)", dashIfEmpty(a.RawStatus)))
	}

	v.detailValue["Agent ID"].SetText(dashIfEmpty(a.ID))
	v.detailValue["Hostname"].SetText(dashIfEmpty(a.Hostname))
	v.detailValue["IPs"].SetText(dashIfEmpty(strings.Join(a.IPs, ", ")))
	v.detailValue["OS / Arch"].SetText(fmt.Sprintf("%s (%s)", dashIfEmpty(a.OS), dashIfEmpty(a.Arch)))
	v.detailValue["Version"].SetText(dashIfEmpty(a.Version))
	v.detailValue["Policy Name"].SetText(dashIfEmpty(a.PolicyName))
	v.detailValue["Policy ID"].SetText(dashIfEmpty(a.PolicyID))
	v.detailValue["Namespace"].SetText(dashIfEmpty(a.Namespace))
	v.detailValue["Output Type"].SetText(dashIfEmpty(a.OutputType))
	v.detailValue["Output ID"].SetText(dashIfEmpty(a.OutputID))
	v.detailValue["Output Hosts"].SetText(dashIfEmpty(strings.Join(a.OutputHosts, ", ")))
	v.detailValue["Last Checkin"].SetText(formatTimestamp(a.LastCheckin, refTime))
	v.detailValue["Enrolled At"].SetText(formatTimestamp(a.EnrolledAt, refTime))
}

func formatCheckinAge(ts, now time.Time) string {
	if ts.IsZero() {
		return "never"
	}
	d := now.Sub(ts).Round(time.Second)
	if d < 0 {
		return "0s ago"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh%dm ago", int(d.Hours()), int(d.Minutes())%60)
}

func formatTimestamp(ts, now time.Time) string {
	if ts.IsZero() {
		return "-"
	}
	return fmt.Sprintf("%s (%s)", ts.UTC().Format("2006-01-02 15:04:05 UTC"), formatCheckinAge(ts, now))
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
