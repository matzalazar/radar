package tui

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/matzalazar/radar/config"
	"github.com/matzalazar/radar/internal/core"
	"github.com/matzalazar/radar/internal/sources"
	"github.com/matzalazar/radar/internal/tui/styles"
	"github.com/matzalazar/radar/internal/tui/views"
)

type item struct {
	inner core.Item
}

func (i item) Title() string       { return i.inner.Title }
func (i item) Description() string { return i.inner.SourceName }
func (i item) FilterValue() string { return i.inner.Title + " " + i.inner.SourceName }
func (i item) Item() core.Item     { return i.inner }

type viewMode int
const (
	viewList viewMode = iota
	viewDetail
	viewSetup
	viewSettings
)

type setupPhase int
const (
	setupPhaseManage setupPhase = iota
	setupPhaseTypes
	setupPhaseForm
	setupPhaseResult
)

type fetchStatus struct {
	sourceID  string
	fetchedAt time.Time
	err       error
	fetching  bool
}

type Model struct {
	store     *core.Store
	scheduler *core.Scheduler
	ctx       context.Context
	mode      viewMode
	list      list.Model
	spinner   spinner.Model
	help      help.Model
	allItems  []core.Item
	width     int
	height    int
	activeTab int
	fetchStatuses map[string]fetchStatus
	noConfig  bool
	cfgPath   string
	setupPhase    setupPhase
	setupCursor   int
	formCursor    int
	formFields    []views.FormField
	formSrcType   string
	setupMsg      string
	setupMsgIsErr bool
	manageCursor    int
	manageConfirmIdx int
	settingsCursor int
	settingsSources []config.SourceConfig
	settingsConfirmIdx int
	settingsConfirmReset bool
	settingsMsg      string
	settingsMsgIsErr bool
	settingsShowResult bool
	selectedItem *core.Item
}

func New(store *core.Store, scheduler *core.Scheduler, ctx context.Context, noConfig bool, cfgPath string) (Model, error) {
	items, err := store.LoadItems(ctx, core.ItemFilter{})
	if err != nil {
		return Model{}, fmt.Errorf("tui: load: %w", err)
	}

	s := spinner.New()
	s.Spinner = spinner.MiniDot
	s.Style = lipgloss.NewStyle().Foreground(styles.AppTitleStyle.GetForeground())

	l := list.New(nil, views.NewItemDelegate(), 0, 0)
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(true)
	l.SetShowPagination(false)
	l.SetShowHelp(false)

	m := Model{
		store:            store,
		scheduler:        scheduler,
		ctx:              ctx,
		allItems:         items,
		fetchStatuses:    make(map[string]fetchStatus),
		noConfig:         noConfig,
		cfgPath:          cfgPath,
		list:             l,
		spinner:          s,
		help:             help.New(),
		manageConfirmIdx: -1,
		settingsConfirmIdx: -1,
	}

	m.updateListData()
	return m, nil
}

func (m *Model) updateListData() {
	var listItems []list.Item
	if m.isSavedTab() {
		for _, it := range m.allItems {
			if it.Saved {
				listItems = append(listItems, item{it})
			}
		}
	} else {
		sourceID := m.activeTabSourceID()
		for _, it := range m.allItems {
			if sourceID == "" || it.SourceID == sourceID {
				listItems = append(listItems, item{it})
			}
		}
	}
	m.list.SetItems(listItems)
}

func (m Model) isSavedTab() bool {
	return m.activeTab == len(m.tabSources())+1
}

func (m Model) Init() tea.Cmd {
	return m.spinner.Tick
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list.SetSize(msg.Width-4, msg.Height-10)

	case core.FetchResultMsg:
		m, cmd = m.handleFetchResult(msg)
		cmds = append(cmds, cmd)

	case spinner.TickMsg:
		m.spinner, cmd = m.spinner.Update(msg)
		cmds = append(cmds, cmd)

	case tea.KeyMsg:
		if m.list.FilterState() == list.Filtering {
			m.list, cmd = m.list.Update(msg)
			return m, cmd
		}
		switch m.mode {
		case viewList:
			m, cmd = m.handleListKey(msg)
			cmds = append(cmds, cmd)
		case viewDetail:
			m, cmd = m.handleDetailKey(msg)
			return m, cmd
		case viewSetup:
			m, cmd = m.handleSetupKey(msg)
			return m, cmd
		case viewSettings:
			m, cmd = m.handleSettingsKey(msg)
			return m, cmd
		}
	}

	if m.mode == viewList && m.list.FilterState() != list.Filtering {
		m.list, cmd = m.list.Update(msg)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

func (m Model) View() string {
	if m.width == 0 {
		return "…"
	}
	var sb strings.Builder
	sb.WriteString(m.renderHeader())
	sb.WriteString("\n\n")

	switch m.mode {
	case viewDetail:
		sb.WriteString(views.RenderDetail(*m.selectedItem, m.width))
	case viewSetup:
		switch m.setupPhase {
		case setupPhaseManage:
			sb.WriteString(views.RenderManageSources(m.settingsSources, m.manageCursor, m.manageConfirmIdx, m.width))
		case setupPhaseTypes:
			sb.WriteString(views.RenderSetupTypeList(m.setupCursor, m.width))
		case setupPhaseForm:
			sb.WriteString(views.RenderSetupForm(m.formSrcType, m.formFields, m.formCursor, m.width))
		case setupPhaseResult:
			sb.WriteString(views.RenderSetupResult(m.setupMsg, m.setupMsgIsErr, m.width))
		}
	case viewSettings:
		if m.settingsShowResult {
			sb.WriteString(views.RenderSettingsResult(m.settingsMsg, m.settingsMsgIsErr))
		} else {
			sb.WriteString(views.RenderSettingsList(m.settingsSources, m.settingsCursor, m.settingsConfirmIdx, m.settingsConfirmReset, m.width))
		}
	default:
		sb.WriteString(m.renderTabBar())
		sb.WriteString("\n\n")
		sb.WriteString(m.list.View())
	}

	sb.WriteString("\n\n")
	sb.WriteString(m.renderHelp())
	return styles.DocStyle.Render(sb.String())
}

func (m Model) handleListKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c": return m, tea.Quit
	case "enter":
		if i, ok := m.list.SelectedItem().(item); ok {
			it := i.inner
			m.selectedItem = &it
			m.mode = viewDetail
			if err := m.store.MarkRead(m.ctx, it.ID); err != nil {
				log.Printf("tui: mark read %s: %v", it.ID, err)
			}
			for idx := range m.allItems {
				if m.allItems[idx].ID == it.ID {
					m.allItems[idx].Read = true
					break
				}
			}
			m.updateListData()
		}
	case "left":
		if m.activeTab > 0 {
			m.activeTab--
			m.updateListData()
			m.list.Select(0)
		}
	case "right":
		if m.activeTab < len(m.tabSources())+1 {
			m.activeTab++
			m.updateListData()
			m.list.Select(0)
		}
	case "b":
		if i, ok := m.list.SelectedItem().(item); ok {
			newSaved, err := m.store.ToggleSaved(m.ctx, i.inner.ID)
			if err != nil {
				log.Printf("tui: toggle saved %s: %v", i.inner.ID, err)
			} else {
				for idx := range m.allItems {
					if m.allItems[idx].ID == i.inner.ID {
						m.allItems[idx].Saved = newSaved
						break
					}
				}
				m.updateListData()
			}
		}
	case "a":
		if cfg, err := config.Load(m.cfgPath); err == nil {
			m.settingsSources = cfg.Sources
		}
		m.mode, m.setupPhase, m.manageCursor, m.manageConfirmIdx = viewSetup, setupPhaseManage, 0, -1
	case "s":
		m.mode = viewSettings
		if cfg, err := config.Load(m.cfgPath); err == nil {
			m.settingsSources = cfg.Sources
		}
	case "r":
		for k, fs := range m.fetchStatuses {
			fs.fetching = true
			m.fetchStatuses[k] = fs
		}
		go m.scheduler.FetchAll(m.ctx)
	}
	return m, nil
}

func (m Model) handleDetailKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "backspace":
		m.mode = viewList
		m.selectedItem = nil
	case "b":
		if m.selectedItem != nil {
			newSaved, err := m.store.ToggleSaved(m.ctx, m.selectedItem.ID)
			if err != nil {
				log.Printf("tui: toggle saved %s: %v", m.selectedItem.ID, err)
			} else {
				m.selectedItem.Saved = newSaved
				for idx := range m.allItems {
					if m.allItems[idx].ID == m.selectedItem.ID {
						m.allItems[idx].Saved = newSaved
						break
					}
				}
			}
		}
	case "o":
		if m.selectedItem != nil { openURL(m.selectedItem.URL) }
	case "q", "ctrl+c": return m, tea.Quit
	}
	return m, nil
}

func (m Model) handleFetchResult(msg core.FetchResultMsg) (Model, tea.Cmd) {
	m.fetchStatuses[msg.SourceID] = fetchStatus{sourceID: msg.SourceID, fetchedAt: msg.FetchedAt, err: msg.Err, fetching: false}
	if msg.Err == nil && len(msg.NewItems) > 0 {
		existing := make(map[string]bool, len(m.allItems))
		for _, it := range m.allItems { existing[it.ID] = true }
		for _, it := range msg.NewItems {
			if !existing[it.ID] { m.allItems = append([]core.Item{it}, m.allItems...) }
		}
		m.updateListData()
	}
	return m, nil
}

func (m Model) tabSources() []tabSource {
	seen := make(map[string]bool)
	var result []tabSource
	for _, it := range m.allItems {
		if !seen[it.SourceID] {
			seen[it.SourceID] = true
			result = append(result, tabSource{id: it.SourceID, name: it.SourceName})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].name < result[j].name })
	return result
}

func (m Model) activeTabSourceID() string {
	if m.activeTab == 0 { return "" }
	tabs := m.tabSources()
	if m.activeTab > len(tabs) { return "" }
	return tabs[m.activeTab-1].id
}

func (m Model) renderHeader() string {
	title := styles.AppTitleStyle.Render("RADAR")
	unreadCount := 0
	for _, it := range m.allItems { if !it.Read { unreadCount++ } }
	badge := styles.UnreadCountStyle.Render(fmt.Sprintf("%d unread", unreadCount))
	
	var status string
	var fetching bool
	for _, fs := range m.fetchStatuses { if fs.fetching { fetching = true; break } }
	if fetching {
		status = m.spinner.View() + " syncing"
	}
	
	left := lipgloss.JoinHorizontal(lipgloss.Center, title, badge)
	right := styles.StatusStyle.Render(status)
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 4
	if gap < 0 { gap = 0 }

	return lipgloss.JoinHorizontal(lipgloss.Center, left, strings.Repeat(" ", gap), right)
}

func (m Model) renderTabBar() string {
	tabs := m.tabSources()
	var items []string
	
	allLabel := "All"
	if m.activeTab == 0 { items = append(items, styles.TabActiveStyle.Render(allLabel))
	} else { items = append(items, styles.TabInactiveStyle.Render(allLabel)) }

	for i, src := range tabs {
		if m.activeTab == i+1 { items = append(items, styles.TabActiveStyle.Render(src.name))
		} else { items = append(items, styles.TabInactiveStyle.Render(src.name)) }
	}

	savedIdx := len(tabs) + 1
	savedLabel := "★ Saved"
	if m.activeTab == savedIdx {
		items = append(items, styles.TabActiveStyle.Render(savedLabel))
	} else {
		items = append(items, styles.TabInactiveStyle.Render(savedLabel))
	}

	return strings.Join(items, " ")
}

func (m Model) renderHelp() string {
	var hints []string
	switch m.mode {
	case viewList:
		hints = []string{"enter: open", "←/→: tabs", "b: bookmark", "a: add source", "s: settings", "r: refresh", "/: search", "q: quit"}
	case viewDetail:
		hints = []string{"esc: back", "b: bookmark", "o: open in browser", "q: quit"}
	case viewSetup:
		switch m.setupPhase {
		case setupPhaseManage:
			hints = []string{"j/k: move", "enter: add new", "d: delete", "esc: back"}
		case setupPhaseTypes:
			hints = []string{"j/k: move", "enter: select", "esc: back"}
		case setupPhaseForm:
			hints = []string{"tab: next field", "shift+tab: prev", "ctrl+s: save", "esc: back"}
		case setupPhaseResult:
			hints = []string{"a: add another", "esc: back"}
		}
	case viewSettings:
		hints = []string{"j/k: move", "enter: select", "d: delete source", "esc: back"}
	}
	return styles.HelpStyle.Render(strings.Join(hints, " • "))
}

type tabSource struct { id, name string }

func (m Model) handleSetupKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch m.setupPhase {
	case setupPhaseManage: return m.handleSetupManageKey(msg)
	case setupPhaseTypes: return m.handleSetupTypeKey(msg)
	case setupPhaseForm: return m.handleSetupFormKey(msg)
	case setupPhaseResult: return m.handleSetupResultKey(msg)
	}
	return m, nil
}
func (m Model) handleSetupManageKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	addIdx := len(m.settingsSources)
	if m.manageConfirmIdx >= 0 {
		switch msg.String() {
		case "y": return m.manageDeleteSource(m.manageConfirmIdx)
		case "n", "esc": m.manageConfirmIdx = -1
		}
		return m, nil
	}
	switch msg.String() {
	case "esc", "q": m.mode = viewList
	case "up", "k": if m.manageCursor > 0 { m.manageCursor-- }
	case "down", "j": if m.manageCursor < addIdx { m.manageCursor++ }
	case "d":
		if m.manageCursor < len(m.settingsSources) { m.manageConfirmIdx = m.manageCursor }
	case "enter":
		if m.manageCursor == addIdx {
			m.setupPhase, m.setupCursor = setupPhaseTypes, 0
		}
	}
	return m, nil
}
func (m Model) manageDeleteSource(idx int) (Model, tea.Cmd) {
	m.manageConfirmIdx = -1
	src := m.settingsSources[idx]
	if err := config.RemoveSource(m.cfgPath, src.Name); err != nil {
		m.setupMsg, m.setupMsgIsErr, m.setupPhase = err.Error(), true, setupPhaseResult
		return m, nil
	}
	removedID := sources.SourceIDFor(src)
	m.scheduler.RemoveSource(removedID)
	m.allItems = filterItems(m.allItems, func(it core.Item) bool { return it.SourceID != removedID })
	m.updateListData()
	if cfg, err := config.Load(m.cfgPath); err == nil {
		m.settingsSources = cfg.Sources
	}
	if m.manageCursor >= len(m.settingsSources) {
		m.manageCursor = max(0, len(m.settingsSources)-1)
	}
	return m, nil
}
func (m Model) handleSetupTypeKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q": m.mode = viewList
	case "up", "k": if m.setupCursor > 0 { m.setupCursor-- }
	case "down", "j": if m.setupCursor < len(views.AvailableSourceTypes)-1 { m.setupCursor++ }
	case "enter":
		st := views.AvailableSourceTypes[m.setupCursor]
		m.formSrcType, m.formFields, m.formCursor, m.setupPhase = st.Key, views.FormFieldsFor(st.Key), 0, setupPhaseForm
	}
	return m, nil
}
func (m Model) handleSetupFormKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+s": return m.saveSetupSource()
	case "esc": m.setupPhase = setupPhaseTypes
	case "up", "shift+tab": if m.formCursor > 0 { m.formCursor-- }
	case "down", "tab": if m.formCursor < len(m.formFields)-1 { m.formCursor++ }
	case "backspace":
		f := m.formFields[m.formCursor]
		runes := []rune(f.Value)
		if len(runes) > 0 { f.Value = string(runes[:len(runes)-1]); m.formFields[m.formCursor] = f }
	default:
		if len(msg.Runes) == 1 {
			f := m.formFields[m.formCursor]
			f.Value += string(msg.Runes); m.formFields[m.formCursor] = f
		}
	}
	return m, nil
}
func (m Model) handleSetupResultKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "a": m.setupPhase, m.setupCursor = setupPhaseTypes, 0
	case "esc", "q": m.mode, m.setupPhase = viewList, setupPhaseTypes
	}
	return m, nil
}
func (m Model) saveSetupSource() (Model, tea.Cmd) {
	srcCfg, err := m.buildSourceConfig()
	if err != nil { m.setupMsg, m.setupMsgIsErr, m.setupPhase = err.Error(), true, setupPhaseResult; return m, nil }
	if err := config.AppendSource(m.cfgPath, srcCfg); err != nil { m.setupMsg, m.setupMsgIsErr, m.setupPhase = err.Error(), true, setupPhaseResult; return m, nil }
	src, err := sources.BuildSource(srcCfg)
	if err != nil { m.setupMsg, m.setupMsgIsErr, m.setupPhase = fmt.Sprintf("in config, not active: %v", err), true, setupPhaseResult; return m, nil }
	m.scheduler.AddSource(src); m.noConfig, m.setupMsg, m.setupMsgIsErr, m.setupPhase = false, fmt.Sprintf("%q added", srcCfg.Name), false, setupPhaseResult
	return m, nil
}
func (m Model) buildSourceConfig() (config.SourceConfig, error) {
	fieldMap := make(map[string]string, len(m.formFields))
	for _, f := range m.formFields { fieldMap[f.Label] = strings.TrimSpace(f.Value) }
	for _, f := range m.formFields { if f.Required && strings.TrimSpace(f.Value) == "" { return config.SourceConfig{}, fmt.Errorf("%s required", f.Label) } }
	intervalStr := fieldMap["Poll interval"]
	if intervalStr == "" { intervalStr = "1h" }
	dur, err := time.ParseDuration(intervalStr)
	if err != nil { return config.SourceConfig{}, fmt.Errorf("invalid interval %q", intervalStr) }
	var tags []string
	if t := fieldMap["Tags"]; t != "" {
		for _, tag := range strings.Split(t, ",") { if trimmed := strings.TrimSpace(tag); trimmed != "" { tags = append(tags, trimmed) } }
	}
	srcCfg := config.SourceConfig{Type: m.formSrcType, Name: fieldMap["Name"], PollInterval: config.TomlDuration{Duration: dur}, Tags: tags}
	switch m.formSrcType {
	case "reddit": srcCfg.Subreddit = fieldMap["Subreddit"]
	case "github_issues":
		srcCfg.Owner, srcCfg.Repo, srcCfg.Token = fieldMap["Owner"], fieldMap["Repo"], fieldMap["Token"]
		if l := fieldMap["Labels"]; l != "" {
			for _, label := range strings.Split(l, ",") { if trimmed := strings.TrimSpace(label); trimmed != "" { srcCfg.Labels = append(srcCfg.Labels, trimmed) } }
		}
	case "kaggle": srcCfg.Search, srcCfg.Username, srcCfg.Key = fieldMap["Search"], fieldMap["Username"], fieldMap["Key"]
	case "rss": srcCfg.URL = fieldMap["URL"]
	}
	return srcCfg, nil
}
func (m Model) handleSettingsKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	if m.settingsShowResult { if msg.String() == "esc" || msg.String() == "q" || msg.String() == "enter" { m.settingsShowResult = false }; return m, nil }
	if m.settingsConfirmIdx >= 0 {
		switch msg.String() {
		case "y": return m.settingsDeleteSource(m.settingsConfirmIdx)
		case "esc", "n": m.settingsConfirmIdx = -1
		}
		return m, nil
	}
	if m.settingsConfirmReset {
		switch msg.String() {
		case "y": return m.settingsResetDB()
		case "esc", "n": m.settingsConfirmReset = false
		}
		return m, nil
	}
	addIdx, resetIdx := len(m.settingsSources), len(m.settingsSources)+1
	switch msg.String() {
	case "esc", "q": m.mode = viewList
	case "up", "k": if m.settingsCursor > 0 { m.settingsCursor-- }
	case "down", "j": if m.settingsCursor < resetIdx { m.settingsCursor++ }
	case "d", "delete": if m.settingsCursor < len(m.settingsSources) { m.settingsConfirmIdx = m.settingsCursor }
	case "enter":
		switch m.settingsCursor {
		case addIdx: m.mode, m.setupPhase, m.setupCursor = viewSetup, setupPhaseTypes, 0
		case resetIdx: m.settingsConfirmReset = true
		default: m.settingsConfirmIdx = m.settingsCursor
		}
	}
	return m, nil
}
func (m Model) settingsMaxCursor() int { return len(m.settingsSources) + 2 }
func (m Model) settingsDeleteSource(idx int) (Model, tea.Cmd) {
	m.settingsConfirmIdx = -1
	src := m.settingsSources[idx]
	if err := config.RemoveSource(m.cfgPath, src.Name); err != nil { m.settingsMsg, m.settingsMsgIsErr, m.settingsShowResult = err.Error(), true, true; return m, nil }
	m.scheduler.RemoveSource(sources.SourceIDFor(src))
	removedID := sources.SourceIDFor(src)
	m.allItems = filterItems(m.allItems, func(item core.Item) bool { return item.SourceID != removedID })
	m.updateListData()
	if cfg, err := config.Load(m.cfgPath); err == nil { m.settingsSources = cfg.Sources }
	if m.settingsCursor >= len(m.settingsSources) { m.settingsCursor = max(0, len(m.settingsSources)-1) }
	m.settingsMsg, m.settingsMsgIsErr, m.settingsShowResult = fmt.Sprintf("%q removed", src.Name), false, true
	return m, nil
}
func (m Model) settingsResetDB() (Model, tea.Cmd) {
	m.settingsConfirmReset = false
	if err := m.store.ResetItems(m.ctx); err != nil { m.settingsMsg, m.settingsMsgIsErr, m.settingsShowResult = err.Error(), true, true; return m, nil }
	m.allItems = nil
	m.updateListData()
	m.fetchStatuses = make(map[string]fetchStatus)
	m.settingsMsg, m.settingsMsgIsErr, m.settingsShowResult = "DB reset", false, true
	return m, nil
}
func filterItems(items []core.Item, pred func(core.Item) bool) []core.Item {
	out := make([]core.Item, 0, len(items))
	for _, item := range items { if pred(item) { out = append(out, item) } }
	return out
}
func openURL(url string) {
	var cmd string; var args []string
	switch runtime.GOOS {
	case "linux": cmd, args = "xdg-open", []string{url}
	case "darwin": cmd, args = "open", []string{url}
	case "windows": cmd, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	default: return
	}
	if err := exec.Command(cmd, args...).Start(); err != nil {
		log.Printf("tui: open url %q: %v", url, err)
	}
}
