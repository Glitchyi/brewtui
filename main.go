package main

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ── types ─────────────────────────────────────────────────────────────────────

type freshness int

const (
	pkgFresh freshness = iota
	pkgAging
	pkgRotten
)

type pkgKind int

const (
	kindFormula pkgKind = iota
	kindCask
)

type pkg struct {
	name    string
	version string
	latest  string
	fresh   freshness
	kind    pkgKind
}

type action int

const (
	actNone action = iota
	actUpgrade
	actUninstall
)

// ── messages ──────────────────────────────────────────────────────────────────

type pkgsLoadedMsg struct {
	pkgs []pkg
	err  error
}

// ── model ─────────────────────────────────────────────────────────────────────

type model struct {
	all      []pkg
	formulas []pkg // filtered formulas
	casks    []pkg // filtered casks
	col      int   // 0=formulas, 1=casks
	cursorL  int
	cursorR  int
	selected map[string]bool
	action   action

	searching bool
	query     string
	w, h      int
	loading   bool
	err       error
	confirmed bool
}

func initial() model {
	return model{
		selected: make(map[string]bool),
		loading:  true,
	}
}

// ── styles ────────────────────────────────────────────────────────────────────

var (
	clrPurple = lipgloss.Color("#6d28d9")
	clrGreen  = lipgloss.Color("#4ade80")
	clrYellow = lipgloss.Color("#fbbf24")
	clrRed    = lipgloss.Color("#f87171")
	clrBlue   = lipgloss.Color("#38bdf8")
	clrGray   = lipgloss.Color("#64748b")
	clrWhite  = lipgloss.Color("#f1f5f9")
	clrDark   = lipgloss.Color("#0f172a")
	clrRow    = lipgloss.Color("#1e1b4b")
	clrSep    = lipgloss.Color("#334155")

	stFresh  = lipgloss.NewStyle().Foreground(clrGreen).Bold(true)
	stAging  = lipgloss.NewStyle().Foreground(clrYellow).Bold(true)
	stRotten = lipgloss.NewStyle().Foreground(clrRed).Bold(true)
	stGray   = lipgloss.NewStyle().Foreground(clrGray)
	stDim    = lipgloss.NewStyle().Foreground(clrGray).Italic(true)
	stCmd    = lipgloss.NewStyle().Foreground(clrGreen).Bold(true)
	stBlue   = lipgloss.NewStyle().Foreground(clrBlue).Bold(true)
	stWhite  = lipgloss.NewStyle().Foreground(clrWhite).Bold(true)
)

func cabbageIcon(f freshness) string {
	switch f {
	case pkgFresh:
		return stFresh.Render("<@>")
	case pkgAging:
		return stAging.Render("<~>")
	case pkgRotten:
		return stRotten.Render("<!>")
	}
	return "   "
}

// ── bubbletea ─────────────────────────────────────────────────────────────────

func (m model) Init() tea.Cmd {
	return func() tea.Msg {
		pkgs, err := fetchPackages()
		return pkgsLoadedMsg{pkgs: pkgs, err: err}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height

	case pkgsLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, tea.Quit
		}
		m.all = msg.pkgs
		m.formulas, m.casks = splitByKind(msg.pkgs)
		m.loading = false

	case tea.KeyMsg:
		if m.loading {
			if msg.String() == "ctrl+c" || msg.String() == "q" {
				return m, tea.Quit
			}
			break
		}
		if m.searching {
			return m.searchKey(msg)
		}
		return m.normalKey(msg)
	}

	return m, nil
}

func (m model) searchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searching = false
		m.query = ""
		m.formulas, m.casks = splitByKind(m.all)
		m.cursorL, m.cursorR = 0, 0
	case "enter":
		m.searching = false
	case "backspace":
		if len(m.query) > 0 {
			m.query = m.query[:len(m.query)-1]
			m.formulas, m.casks = filterAndSplit(m.all, m.query)
			m.cursorL = clampCursor(m.cursorL, len(m.formulas))
			m.cursorR = clampCursor(m.cursorR, len(m.casks))
		}
	default:
		if len(msg.Runes) == 1 {
			m.query += string(msg.Runes)
			m.formulas, m.casks = filterAndSplit(m.all, m.query)
			m.cursorL, m.cursorR = 0, 0
		}
	}
	return m, nil
}

func (m model) normalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "/":
		m.searching = true

	case "esc":
		if m.query != "" {
			m.query = ""
			m.formulas, m.casks = splitByKind(m.all)
			m.cursorL, m.cursorR = 0, 0
		}

	case "left", "h":
		m.col = 0
	case "right", "l":
		m.col = 1
	case "tab":
		m.col = 1 - m.col

	case "up", "k":
		if m.col == 0 && m.cursorL > 0 {
			m.cursorL--
		} else if m.col == 1 && m.cursorR > 0 {
			m.cursorR--
		}
	case "down", "j":
		if m.col == 0 && m.cursorL < len(m.formulas)-1 {
			m.cursorL++
		} else if m.col == 1 && m.cursorR < len(m.casks)-1 {
			m.cursorR++
		}

	case " ":
		var name string
		if m.col == 0 && len(m.formulas) > 0 {
			name = m.formulas[m.cursorL].name
		} else if m.col == 1 && len(m.casks) > 0 {
			name = m.casks[m.cursorR].name
		}
		if name != "" {
			if m.selected[name] {
				delete(m.selected, name)
			} else {
				m.selected[name] = true
			}
		}

	case "u", "U":
		if m.action == actUpgrade {
			m.action = actNone
		} else {
			m.action = actUpgrade
		}

	case "d", "D":
		if m.action == actUninstall {
			m.action = actNone
		} else {
			m.action = actUninstall
		}

	case "enter":
		if m.action != actNone && len(m.selected) > 0 {
			m.confirmed = true
			return m, tea.Quit
		}
	}
	return m, nil
}

// ── view ──────────────────────────────────────────────────────────────────────

func (m model) View() string {
	if m.w == 0 {
		return ""
	}
	if m.err != nil {
		return fmt.Sprintf("\n  Error: %v\n\n  Press q to exit.\n", m.err)
	}

	var b strings.Builder
	b.WriteString(m.viewHeader())
	b.WriteByte('\n')
	if m.loading {
		b.WriteString(m.viewLoading())
	} else {
		b.WriteString(m.viewList())
		b.WriteByte('\n')
		b.WriteString(m.viewSearch())
	}
	b.WriteString(m.viewFooter())
	return b.String()
}

func (m model) viewHeader() string {
	var fOutdated, cOutdated, fCount, cCount int
	for _, p := range m.all {
		if p.kind == kindFormula {
			fCount++
			if p.fresh != pkgFresh {
				fOutdated++
			}
		} else {
			cCount++
			if p.fresh != pkgFresh {
				cOutdated++
			}
		}
	}

	title := lipgloss.NewStyle().Bold(true).Foreground(clrWhite).Render("brewtui")

	var stats string
	if m.loading {
		stats = stGray.Render("  fetching packages...")
	} else {
		stats = stGray.Render(fmt.Sprintf("  %d formulas", fCount))
		if fOutdated > 0 {
			stats += stAging.Render(fmt.Sprintf(" (%d outdated)", fOutdated))
		}
		stats += stGray.Render(fmt.Sprintf("  •  %d casks", cCount))
		if cOutdated > 0 {
			stats += stAging.Render(fmt.Sprintf(" (%d outdated)", cOutdated))
		}
	}

	return lipgloss.NewStyle().
		Width(m.w).
		Background(clrPurple).
		Foreground(clrWhite).
		Padding(0, 2).
		Render(title + stats)
}

func (m model) viewLoading() string {
	pad := m.h/2 - 2
	if pad < 0 {
		pad = 0
	}
	center := lipgloss.NewStyle().
		Width(m.w).
		Align(lipgloss.Center).
		Foreground(clrGray).
		Render("Fetching packages...")
	return strings.Repeat("\n", pad) + center + "\n"
}

const (
	headerLines = 2
	footerLines = 5
	searchLines = 2
	colHdrLines = 1
)

func (m model) viewList() string {
	listH := m.h - headerLines - footerLines - searchLines - colHdrLines
	if listH < 1 {
		listH = 1
	}

	colW := m.w / 2
	rightW := m.w - colW

	// Column label row
	activeStyle := lipgloss.NewStyle().Foreground(clrPurple).Bold(true)
	inactiveStyle := stGray

	var leftLabel, rightLabel string
	if m.col == 0 {
		leftLabel = "  " + activeStyle.Render("▶ FORMULAS")
		rightLabel = "    " + inactiveStyle.Render("CASKS")
	} else {
		leftLabel = "  " + inactiveStyle.Render("FORMULAS")
		rightLabel = "  " + activeStyle.Render("▶ CASKS")
	}

	colHdr := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(colW).Render(leftLabel),
		lipgloss.NewStyle().Width(rightW).Render(rightLabel),
	)

	leftRows := m.renderColumn(m.formulas, m.cursorL, listH, colW, m.col == 0)
	rightRows := m.renderColumn(m.casks, m.cursorR, listH, rightW, m.col == 1)

	rows := make([]string, 0, listH+1)
	rows = append(rows, colHdr)
	for i := 0; i < listH; i++ {
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, leftRows[i], rightRows[i]))
	}

	return strings.Join(rows, "\n")
}

func (m model) renderColumn(pkgs []pkg, cursor, listH, colW int, active bool) []string {
	empty := lipgloss.NewStyle().Width(colW).Render("")
	rows := make([]string, listH)

	if len(pkgs) == 0 {
		rows[0] = lipgloss.NewStyle().Width(colW).Render(stDim.Render("  No packages"))
		for i := 1; i < listH; i++ {
			rows[i] = empty
		}
		return rows
	}

	offset := maxInt(0, cursor-listH/2)
	if offset+listH > len(pkgs) {
		offset = maxInt(0, len(pkgs)-listH)
	}

	// Row layout: " [x] <name>  <ver> <cab>"
	// Fixed visible chars: 1+" "+3+"[x]"+1+" "+2+"  "+1+" "+3+"<@>" = 11
	// verWidth is capped; maxName fills the rest.
	const verWidth = 12
	maxName := colW - 11 - verWidth
	if maxName < 6 {
		maxName = 6
	}

	idx := 0
	for i := offset; i < len(pkgs) && idx < listH; i++ {
		p := pkgs[i]

		var chk string
		if m.selected[p.name] {
			chk = stBlue.Render("[✓]")
		} else {
			chk = stGray.Render("[ ]")
		}

		nameStr := p.name
		if len([]rune(nameStr)) > maxName {
			nameStr = string([]rune(nameStr)[:maxName-3]) + "..."
		}
		namePad := fmt.Sprintf("%-*s", maxName, nameStr)

		verStr := p.version
		if len(verStr) > verWidth {
			verStr = verStr[:verWidth-1] + "~"
		}
		ver := stGray.Render(fmt.Sprintf("%-*s", verWidth, verStr))
		cab := cabbageIcon(p.fresh)

		row := fmt.Sprintf(" %s %s  %s %s", chk, namePad, ver, cab)

		style := lipgloss.NewStyle().Width(colW).MaxWidth(colW)
		if i == cursor && active {
			style = style.Background(clrRow)
		}
		rows[idx] = style.Render(row)
		idx++
	}

	for ; idx < listH; idx++ {
		rows[idx] = empty
	}

	return rows
}

func (m model) viewSearch() string {
	if m.searching {
		bar := stAging.Render("/") +
			lipgloss.NewStyle().Foreground(clrWhite).Render(m.query) +
			stAging.Render("█")
		return "  " + bar + "\n"
	}
	if m.query != "" {
		return "  " + stGray.Render("/"+m.query) + "\n"
	}
	return "\n"
}

func (m model) viewFooter() string {
	sep := lipgloss.NewStyle().Foreground(clrSep).Render(strings.Repeat("─", m.w))

	kv := func(k, v string) string {
		return stWhite.Render(k) + stGray.Render(":"+v)
	}
	hints := "  " + strings.Join([]string{
		kv("space", "select"),
		kv("tab", "switch panel"),
		kv("u", "upgrade"),
		kv("d", "uninstall"),
		kv("/", "search"),
		kv("q", "quit"),
		kv("enter", "run"),
	}, stGray.Render("  "))

	var actionLine string
	sel := m.selectedNames()
	if len(sel) > 0 {
		selStr := strings.Join(sel, ", ")
		maxLen := m.w - 22
		if maxLen > 0 && len(selStr) > maxLen {
			selStr = selStr[:maxLen-3] + "..."
		}
		switch m.action {
		case actUpgrade:
			actionLine = "\n  " +
				lipgloss.NewStyle().Foreground(clrGreen).Bold(true).Render("UPGRADE") +
				stGray.Render("  "+selStr)
		case actUninstall:
			actionLine = "\n  " +
				lipgloss.NewStyle().Foreground(clrRed).Bold(true).Render("UNINSTALL") +
				stGray.Render("  "+selStr)
		default:
			actionLine = "\n  " + stDim.Render(
				fmt.Sprintf("%d selected  —  press u to upgrade or d to uninstall", len(sel)),
			)
		}
	}

	cmd := m.buildCommand()
	var cmdLine string
	switch {
	case cmd != "":
		cmdLine = "\n  " + stCmd.Render("$ "+cmd)
	case len(m.selected) == 0 && !m.loading:
		cmdLine = "\n  " + stDim.Render("select packages with space, then press u or d")
	}

	footer := lipgloss.NewStyle().
		Background(clrDark).
		Width(m.w).
		Render(hints + actionLine + cmdLine)

	return sep + "\n" + footer
}

// ── helpers ───────────────────────────────────────────────────────────────────

func (m model) buildCommand() string {
	if m.action == actNone || len(m.selected) == 0 {
		return ""
	}

	kindMap := make(map[string]pkgKind, len(m.all))
	for _, p := range m.all {
		kindMap[p.name] = p.kind
	}

	var formulas, casks []string
	for name := range m.selected {
		if kindMap[name] == kindCask {
			casks = append(casks, name)
		} else {
			formulas = append(formulas, name)
		}
	}
	sort.Strings(formulas)
	sort.Strings(casks)

	var parts []string
	switch m.action {
	case actUpgrade:
		if len(formulas) > 0 {
			parts = append(parts, "brew upgrade "+strings.Join(formulas, " "))
		}
		if len(casks) > 0 {
			parts = append(parts, "brew upgrade --cask "+strings.Join(casks, " "))
		}
	case actUninstall:
		if len(formulas) > 0 {
			parts = append(parts, "brew uninstall "+strings.Join(formulas, " "))
		}
		if len(casks) > 0 {
			parts = append(parts, "brew uninstall --cask "+strings.Join(casks, " "))
		}
	}
	return strings.Join(parts, " && ")
}

func (m model) selectedNames() []string {
	names := make([]string, 0, len(m.selected))
	for name := range m.selected {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func splitByKind(all []pkg) (formulas, casks []pkg) {
	for _, p := range all {
		if p.kind == kindCask {
			casks = append(casks, p)
		} else {
			formulas = append(formulas, p)
		}
	}
	return
}

func filterAndSplit(all []pkg, query string) (formulas, casks []pkg) {
	q := strings.ToLower(query)
	for _, p := range all {
		if q == "" || strings.Contains(strings.ToLower(p.name), q) {
			if p.kind == kindCask {
				casks = append(casks, p)
			} else {
				formulas = append(formulas, p)
			}
		}
	}
	return
}

func clampCursor(cursor, length int) int {
	if length == 0 || cursor < length {
		return cursor
	}
	return length - 1
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ── brew ──────────────────────────────────────────────────────────────────────

// caskWarning records a non-fatal cask listing failure, shown after the TUI exits.
var caskWarning error

func fetchPackages() ([]pkg, error) {
	type result struct {
		pkgs []pkg
		err  error
	}

	formulaCh := make(chan result, 1)
	caskCh := make(chan result, 1)

	go func() {
		pkgs, err := fetchKind("--formula", kindFormula)
		formulaCh <- result{pkgs, err}
	}()
	go func() {
		pkgs, err := fetchKind("--cask", kindCask)
		caskCh <- result{pkgs, err}
	}()

	fr := <-formulaCh
	if fr.err != nil {
		return nil, fr.err
	}
	cr := <-caskCh
	if cr.err != nil {
		// Casks are best-effort: an untrusted tap shouldn't stop formulae from loading.
		caskWarning = cr.err
		cr.pkgs = nil
	}

	all := append(fr.pkgs, cr.pkgs...)
	sort.Slice(all, func(i, j int) bool { return all[i].name < all[j].name })
	return all, nil
}

func fetchKind(flag string, kind pkgKind) ([]pkg, error) {
	out, err := exec.Command("brew", "list", flag, "--versions").Output()
	if err != nil {
		return nil, fmt.Errorf("brew list %s: %w", flag, err)
	}

	outdatedOut, _ := exec.Command("brew", "outdated", flag, "--verbose").Output()
	latestMap := parseOutdated(string(outdatedOut))

	var pkgs []pkg
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		p := pkg{
			name:    fields[0],
			version: fields[1],
			fresh:   pkgFresh,
			kind:    kind,
		}
		if latest, ok := latestMap[p.name]; ok {
			p.latest = latest
			p.fresh = freshnessOf(p.version, latest)
		}
		pkgs = append(pkgs, p)
	}
	return pkgs, nil
}

func parseOutdated(s string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 4 && fields[2] == "<" {
			m[fields[0]] = fields[3]
		}
	}
	return m
}

func freshnessOf(current, latest string) freshness {
	cp := strings.SplitN(current, ".", 2)
	lp := strings.SplitN(latest, ".", 2)
	if len(cp) > 0 && len(lp) > 0 && cp[0] != lp[0] {
		return pkgRotten
	}
	return pkgAging
}

// ── main ──────────────────────────────────────────────────────────────────────

func main() {
	p := tea.NewProgram(initial(), tea.WithAltScreen())
	result, err := p.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	if caskWarning != nil {
		fmt.Fprintln(os.Stderr, "warning: casks skipped:", caskWarning)
	}

	m, ok := result.(model)
	if ok && m.err != nil {
		fmt.Fprintln(os.Stderr, "error:", m.err)
		os.Exit(1)
	}
	if !ok || !m.confirmed {
		return
	}

	cmd := m.buildCommand()
	if cmd == "" {
		return
	}

	clr := exec.Command("clear")
	clr.Stdout = os.Stdout
	_ = clr.Run()

	fmt.Println(stCmd.Render("$ " + cmd))
	fmt.Println()

	brew := exec.Command("sh", "-c", cmd)
	brew.Stdout = os.Stdout
	brew.Stderr = os.Stderr
	brew.Stdin = os.Stdin
	if err := brew.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "\ncommand failed:", err)
		os.Exit(1)
	}
}
