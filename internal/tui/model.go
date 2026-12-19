package tui

import (
	"context"
	"fmt"
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"

	"devtool/internal/ai"
	"devtool/internal/config"
	"devtool/internal/db"
	fsmod "devtool/internal/fs"
)

const (
	stateMenu = iota
	stateDB
	stateFS
	stateMD
	stateAI
)

type dbConnectedMsg struct {
	db     *db.Neon
	tables []string
	err    error
}
type columnsLoadedMsg struct {
	table string
	cols  []db.Column
	err   error
}
type queryResultMsg struct {
	cols []string
	rows [][]any
	err  error
}
type fsConnectedMsg struct {
	store *fsmod.Store
	colls []string
	err   error
}
type docsLoadedMsg struct {
	coll string
	docs []string
	err  error
}
type docLoadedMsg struct {
	coll string
	id   string
	data map[string]any
	err  error
}
type aiChunkMsg struct {
	chunk string
	done  bool
	err   error
}
type schemaLoadedMsg struct {
	text string
	err  error
}
type tickMsg time.Time

type Model struct {
	cfg    config.Config
	state  int
	width  int
	height int

	menuItems  []string
	menuCursor int

	dbConn          *db.Neon
	dbSchema        string
	dbSchemas       []string
	dbSchemaCursor  int
	choosingSchema  bool
	dbTables        []string
	dbCursor  int
	dbCols    []db.Column
	dbTable   string
	showCols  bool
	sqlMode   bool
	sqlInput  textinput.Model
	queryCols []string
	queryRows [][]any
	queryErr  string

	queryHistory []string
	histIndex    int

	fsConn    *fsmod.Store
	fsColls   []string
	fsCollCur int
	fsDocs    []string
	fsDocCur  int
	fsColl    string
	fsDocID   string
	fsDocData map[string]any
	fsViewDoc bool

	mdArea    textarea.Model
	mdFile    string
	mdStatus  string
	mdPreview bool

	aiClient      *ai.Client
	palette       *ai.Palette
	aiInput       textinput.Model
	aiHistory     []string
		aiPartial     string
	aiLastResponse string
	aiLoading     bool
	showPalette   bool
	paletteInput  textinput.Model
	aiModel         string
	aiModelInput    textinput.Model
	choosingModel   bool
	availableModels []string
	modelCursor     int
	loadingModels   bool

	aiCompPrefix string
	aiCompWord   string
	aiCompActive bool

	aiScroll     int
	aiViewHeight int

	spinner spinner.Model
	loading bool
	status  string

	schemaText string
}

func NewModel(cfg config.Config) Model {
	ti := textinput.New()
	ti.Placeholder = "SQL query..."
	ti.CharLimit = 2000
	ti.Width = 60

	aiTi := textinput.New()
	aiTi.Placeholder = "Ask AI (slash: /summarize /improve /tag)..."
	aiTi.CharLimit = 4000
	aiTi.Width = 60
	aiTi.PromptStyle = lipgloss.NewStyle().Background(colorSurface)
	aiTi.TextStyle = lipgloss.NewStyle().Background(colorSurface)
	aiTi.PlaceholderStyle = lipgloss.NewStyle().Background(colorSurface).Foreground(colorMuted)

	palTi := textinput.New()
	palTi.Placeholder = "Command..."
	palTi.CharLimit = 200
	palTi.Width = 40

	modelTi := textinput.New()
	modelTi.Placeholder = "Model name (e.g. openrouter/free)"
	modelTi.CharLimit = 200
	modelTi.Width = 60

	ta := textarea.New()
	ta.Placeholder = "Write markdown here..."
	ta.Focus()

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(colorPrimary)

	m := Model{
		cfg:          cfg,
		state:        stateMenu,
		menuItems:    []string{"Neon DB", "Firestore", "Markdown Editor", "AI Assistant", "Quit"},
		sqlInput:     ti,
		aiInput:      aiTi,
		paletteInput: palTi,
		aiModelInput: modelTi,
		mdArea:       ta,
		mdFile:       "notes.md",
		dbSchema:     "public",
		aiScroll:     -1,
		aiViewHeight: 20,
		palette:      ai.NewPalette(),
		spinner:      sp,
		aiModel:      cfg.OpenRouterModel,
	}
	if m.aiModel == "" {
		m.aiModel = "openrouter/free"
	}
	if cfg.OpenRouterKey != "" {
		m.aiClient = ai.New(cfg.OpenRouterKey, m.aiModel)
	}
	return m
}

func (m Model) Init() tea.Cmd {
	return m.spinner.Tick
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.mdArea.SetWidth(msg.Width - 4)
		m.mdArea.SetHeight(msg.Height - 8)
		m.aiViewHeight = msg.Height - 8
		if m.aiViewHeight < 3 {
			m.aiViewHeight = 3
		}
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case dbConnectedMsg:
		m.loading = false
		if msg.err != nil {
			m.status = "DB error: " + msg.err.Error()
			return m, nil
		}
		m.dbConn = msg.db
		m.dbTables = msg.tables
		m.status = fmt.Sprintf("Connected. %d tables", len(msg.tables))
		return m, m.loadSchemaCmd()
	case columnsLoadedMsg:
		if msg.err != nil {
			m.status = "cols error: " + msg.err.Error()
			return m, nil
		}
		m.dbCols = msg.cols
		m.dbTable = msg.table
		m.showCols = true
		return m, nil
	case queryResultMsg:
		if msg.err != nil {
			m.queryErr = msg.err.Error()
			m.queryCols = nil
			m.queryRows = nil
		} else {
			m.queryErr = ""
			m.queryCols = msg.cols
			m.queryRows = msg.rows
		}
		return m, nil
	case fsConnectedMsg:
		m.loading = false
		if msg.err != nil {
			m.status = "FS error: " + msg.err.Error()
			return m, nil
		}
		m.fsConn = msg.store
		m.fsColls = msg.colls
		m.status = fmt.Sprintf("Connected. %d collections", len(msg.colls))
		return m, nil
	case docsLoadedMsg:
		if msg.err != nil {
			m.status = "docs error: " + msg.err.Error()
			return m, nil
		}
		m.fsDocs = msg.docs
		m.fsColl = msg.coll
		m.fsViewDoc = false
		return m, nil
	case docLoadedMsg:
		if msg.err != nil {
			m.status = "doc error: " + msg.err.Error()
			return m, nil
		}
		m.fsDocID = msg.id
		m.fsDocData = msg.data
		m.fsViewDoc = true
		return m, nil
	case aiChunkMsg:
		if msg.err != nil {
			m.aiLoading = false
			m.aiHistory = append(m.aiHistory, "Error: "+msg.err.Error())
			m.aiPartial = ""
			return m, nil
		}
		if msg.done {
			if m.aiPartial != "" {
				m.aiLastResponse = m.aiPartial
				m.aiHistory = append(m.aiHistory, "AI: "+m.aiPartial)
				m.aiPartial = ""
			}
			m.aiLoading = false
			return m, nil
		}
		m.aiPartial += msg.chunk
		return m, nil
	case sqlResultMsg:
		m.aiLoading = false
		if msg.err != nil {
			m.aiHistory = append(m.aiHistory, "Error: "+msg.err.Error())
			return m, nil
		}
		if msg.db != nil && m.dbConn == nil {
			m.dbConn = msg.db
		}
		// format results
		var b strings.Builder
		b.WriteString("SQL: " + msg.sql + "\n")
		if len(msg.cols) == 0 {
			b.WriteString("(no columns)\n")
		} else {
			widths := make([]int, len(msg.cols))
			for i, c := range msg.cols {
				if len(c) > widths[i] {
					widths[i] = len(c)
				}
			}
			for _, r := range msg.rows {
				for i := range r {
					v := fmt.Sprintf("%v", r[i])
					if len(v) > widths[i] {
						widths[i] = len(v)
					}
				}
			}
			hdr := make([]string, len(msg.cols))
			for i, c := range msg.cols {
				hdr[i] = fmt.Sprintf("%-*s", widths[i], c)
			}
			b.WriteString(strings.Join(hdr, " | ") + "\n")
			sep := make([]string, len(msg.cols))
			for i := range msg.cols {
				sep[i] = strings.Repeat("-", widths[i])
			}
			b.WriteString(strings.Join(sep, "-+-") + "\n")
			for _, r := range msg.rows {
				vals := make([]string, len(r))
				for i, v := range r {
					vals[i] = fmt.Sprintf("%-*s", widths[i], fmt.Sprintf("%v", v))
				}
				b.WriteString(strings.Join(vals, " | ") + "\n")
			}
			if len(msg.rows) == 0 {
				b.WriteString("(0 rows)\n")
			} else {
				b.WriteString(fmt.Sprintf("(%d rows)\n", len(msg.rows)))
			}
		}
		m.aiHistory = append(m.aiHistory, "AI: "+b.String())
		m.aiLastResponse = b.String()
		m.aiScroll = -1
		return m, nil
	case dbInfoMsg:
		m.aiLoading = false
		if msg.err != nil {
			if m.choosingSchema {
				m.choosingSchema = false
				m.status = "schema error: " + msg.err.Error()
				return m, nil
			}
			m.aiHistory = append(m.aiHistory, "Error: "+msg.err.Error())
			return m, nil
		}
		if msg.db != nil && m.dbConn == nil {
			m.dbConn = msg.db
		}
		if m.choosingSchema && msg.kind == "schemas" {
			m.dbSchemas = msg.items
			m.dbSchemaCursor = 0
			for i, s := range msg.items {
				if s == m.dbSchema {
					m.dbSchemaCursor = i
				}
			}
			return m, nil
		}
		if msg.kind == "schemas" {
			var b strings.Builder
			b.WriteString("Schemas:\n")
			for _, s := range msg.items {
				mark := "  "
				if s == m.dbSchema {
					mark = "> "
				}
				b.WriteString(mark + s + "\n")
			}
			b.WriteString("Current: " + m.dbSchema + "\n")
			b.WriteString("Usage: /schema <name>")
			m.aiHistory = append(m.aiHistory, "AI: "+b.String())
			m.aiLastResponse = b.String()
			m.aiScroll = -1
			return m, nil
		}
		// tables
		if len(msg.items) > 0 {
			m.dbTables = msg.items
			m.dbCursor = 0
		}
		var b strings.Builder
		b.WriteString("Tables in schema " + msg.schema + ":\n")
		if len(msg.items) == 0 {
			b.WriteString("(none)\n")
		} else {
			for _, t := range msg.items {
				b.WriteString(t + "\n")
			}
		}
		m.aiHistory = append(m.aiHistory, "AI: "+b.String())
		m.aiLastResponse = b.String()
		m.aiScroll = -1
		return m, nil
	case schemaLoadedMsg:
		if msg.err == nil {
			m.schemaText = msg.text
		}
		return m, nil
	case mdSavedMsg:
		m.aiLoading = false
		if msg.err != nil {
			m.aiHistory = append(m.aiHistory, "Error: "+msg.err.Error())
			m.aiScroll = -1
			return m, nil
		}
		if m.fsConn == nil && msg.store != nil {
			m.fsConn = msg.store
		}
		if len(msg.colls) > 0 {
			m.fsColls = msg.colls
		}
		found := false
		for _, c := range m.fsColls {
			if c == "markdown" {
				found = true
			}
		}
		if !found {
			m.fsColls = append(m.fsColls, "markdown")
		}
		m.aiHistory = append(m.aiHistory, "AI: Saved markdown to Firestore collection 'markdown' (title: "+msg.title+", doc: "+msg.id+")")
		m.aiLastResponse = "Saved markdown to Firestore (markdown/" + msg.id + ") title: " + msg.title
		m.aiScroll = -1
		return m, nil
	case markdownListMsg:
		m.aiLoading = false
		if msg.err != nil {
			m.aiHistory = append(m.aiHistory, "Error: "+msg.err.Error())
			m.aiScroll = -1
			return m, nil
		}
		if m.fsConn == nil && msg.store != nil {
			m.fsConn = msg.store
		}
		if len(msg.colls) > 0 {
			m.fsColls = msg.colls
		}
		if len(msg.docs) == 0 {
			m.aiHistory = append(m.aiHistory, "AI: No markdown docs in Firestore collection 'markdown'.")
			m.aiLastResponse = "No markdown docs in Firestore collection 'markdown'."
		} else {
			var b strings.Builder
			for _, d := range msg.docs {
				b.WriteString(d + "\n")
			}
			m.aiHistory = append(m.aiHistory, "MDLIST: "+b.String())
			m.aiLastResponse = b.String()
		}
		m.aiScroll = -1
		return m, nil
	}

	if km, ok := msg.(tea.KeyMsg); ok {
		if km.String() == "ctrl+c" {
			m.cleanup()
			return m, tea.Quit
		}
		// global palette toggle
		if km.String() == "ctrl+k" {
			m.showPalette = !m.showPalette
			if m.showPalette {
				m.paletteInput.Focus()
				return m, textinput.Blink
			}
			m.paletteInput.Blur()
			return m, nil
		}
	}

	switch m.state {
	case stateMenu:
		return m.updateMenu(msg)
	case stateDB:
		return m.updateDB(msg)
	case stateFS:
		return m.updateFS(msg)
	case stateMD:
		return m.updateMD(msg)
	case stateAI:
		return m.updateAI(msg)
	}
	return m, nil
}

func (m *Model) cleanup() {
	if m.dbConn != nil {
		m.dbConn.Close()
	}
	if m.fsConn != nil {
		m.fsConn.Close()
	}
}

func (m *Model) runSQLCmd(sql string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		n := m.dbConn
		if n == nil {
			if m.cfg.NeonDSN == "" {
				return sqlResultMsg{sql: sql, err: fmt.Errorf("set NEON_DATABASE_URL (or NEON_DSN) in .env")}
			}
			var err error
			n, err = db.Connect(ctx, m.cfg.NeonDSN)
			if err != nil {
				return sqlResultMsg{sql: sql, err: err}
			}
		}
		rows, cols, err := n.RunQuery(ctx, sql, m.dbSchema)
		if err != nil {
			// close if newly connected? keep
			return sqlResultMsg{sql: sql, err: err}
		}
		return sqlResultMsg{sql: sql, cols: cols, rows: rows, db: n}
	}
}

func (m *Model) listSchemasCmd() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		n := m.dbConn
		if n == nil {
			if m.cfg.NeonDSN == "" {
				return dbInfoMsg{kind: "schemas", err: fmt.Errorf("set NEON_DATABASE_URL (or NEON_DSN) in .env")}
			}
			var err error
			n, err = db.Connect(ctx, m.cfg.NeonDSN)
			if err != nil {
				return dbInfoMsg{kind: "schemas", err: err}
			}
		}
		schemas, err := n.ListSchemas(ctx)
		if err != nil {
			return dbInfoMsg{kind: "schemas", err: err}
		}
		return dbInfoMsg{kind: "schemas", items: schemas, db: n}
	}
}

func (m *Model) listTablesCmd() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		n := m.dbConn
		if n == nil {
			if m.cfg.NeonDSN == "" {
				return dbInfoMsg{kind: "tables", err: fmt.Errorf("set NEON_DATABASE_URL (or NEON_DSN) in .env")}
			}
			var err error
			n, err = db.Connect(ctx, m.cfg.NeonDSN)
			if err != nil {
				return dbInfoMsg{kind: "tables", err: err}
			}
		}
		tables, err := n.ListTablesInSchema(ctx, m.dbSchema)
		if err != nil {
			return dbInfoMsg{kind: "tables", err: err}
		}
		return dbInfoMsg{kind: "tables", schema: m.dbSchema, items: tables, db: n}
	}
}

func (m *Model) loadDBSchemasCmd() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		n := m.dbConn
		if n == nil {
			if m.cfg.NeonDSN == "" {
				return dbInfoMsg{kind: "schemas", err: fmt.Errorf("set NEON_DATABASE_URL (or NEON_DSN) in .env")}
			}
			var err error
			n, err = db.Connect(ctx, m.cfg.NeonDSN)
			if err != nil {
				return dbInfoMsg{kind: "schemas", err: err}
			}
		}
		schemas, err := n.ListSchemas(ctx)
		if err != nil {
			return dbInfoMsg{kind: "schemas", err: err}
		}
		return dbInfoMsg{kind: "schemas", items: schemas, db: n}
	}
}

func (m *Model) connectDBCmd() tea.Cmd {
	m.loading = true
	if m.dbConn != nil {
		m.dbConn.Close()
		m.dbConn = nil
	}
	return func() tea.Msg {
		ctx := context.Background()
		n, err := db.Connect(ctx, m.cfg.NeonDSN)
		if err != nil {
			return dbConnectedMsg{err: err}
		}
		tables, err := n.ListTablesInSchema(ctx, m.dbSchema)
		if err != nil {
			n.Close()
			return dbConnectedMsg{err: err}
		}
		return dbConnectedMsg{db: n, tables: tables}
	}
}

func (m *Model) connectFSCmd() tea.Cmd {
	m.loading = true
	return func() tea.Msg {
		ctx := context.Background()
		s, err := fsmod.Connect(ctx, m.cfg.FirestoreProj, m.cfg.FirestoreCred)
		if err != nil {
			return fsConnectedMsg{err: err}
		}
		colls, err := s.ListCollections(ctx)
		if err != nil {
			s.Close()
			return fsConnectedMsg{err: err}
		}
		return fsConnectedMsg{store: s, colls: colls}
	}
}

func (m *Model) loadSchemaCmd() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if m.dbConn == nil {
			return schemaLoadedMsg{err: fmt.Errorf("no db")}
		}
		tables, err := m.dbConn.ListTablesInSchema(ctx, m.dbSchema)
		if err != nil {
			return schemaLoadedMsg{err: err}
		}
		var b strings.Builder
		for _, t := range tables {
			cols, _ := m.dbConn.ListColumnsInSchema(ctx, m.dbSchema, t)
			b.WriteString(t + "(")
			names := make([]string, 0, len(cols))
			for _, c := range cols {
				names = append(names, c.Name+":"+c.Type)
			}
			b.WriteString(strings.Join(names, ", "))
			b.WriteString(")\n")
		}
		return schemaLoadedMsg{text: b.String()}
	}
}

func (m Model) updateMenu(msg tea.Msg) (tea.Model, tea.Cmd) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch km.String() {
	case "up", "k":
		if m.menuCursor > 0 {
			m.menuCursor--
		}
	case "down", "j":
		if m.menuCursor < len(m.menuItems)-1 {
			m.menuCursor++
		}
	case "enter":
		switch m.menuCursor {
		case 0:
			m.state = stateDB
			m.choosingSchema = false
			if m.cfg.NeonDSN == "" {
				m.status = "Set NEON_DATABASE_URL (or NEON_DSN) in .env"
			} else if m.dbConn == nil {
				return m, m.connectDBCmd()
			}
		case 1:
			m.state = stateFS
			if m.cfg.FirestoreProj == "" {
				m.status = "Set FIRESTORE_PROJECT/FIREBASE_PROJECT_ID in .env"
			} else if m.fsConn == nil {
				return m, m.connectFSCmd()
			}
		case 2:
			m.state = stateMD
		case 3:
			m.state = stateAI
			m.choosingSchema = false
			m.aiInput.Focus()
			if m.dbConn == nil || len(m.dbTables) == 0 {
				return m, tea.Batch(textinput.Blink, m.listTablesCmd())
			}
			return m, textinput.Blink
		case 4:
			m.cleanup()
			return m, tea.Quit
		}
	case "q":
		m.cleanup()
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) saveMarkdownCmd(content, model, title string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		s := m.fsConn
		if s == nil {
			if m.cfg.FirestoreProj == "" && os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON") == "" {
				return mdSavedMsg{err: fmt.Errorf("set FIRESTORE_PROJECT/FIREBASE_PROJECT_ID or FIREBASE_SERVICE_ACCOUNT_JSON in .env")}
			}
			var err error
			s, err = fsmod.Connect(ctx, m.cfg.FirestoreProj, m.cfg.FirestoreCred)
			if err != nil {
				return mdSavedMsg{err: err}
			}
		}
		colls, _ := s.ListCollections(ctx)
		data := map[string]any{
			"title":      title,
			"content":    content,
			"model":      model,
			"source":     "ai-chat",
			"created_at": time.Now().UTC(),
		}
		id, err := s.AddDoc(ctx, "markdown", data)
		return mdSavedMsg{id: id, title: title, err: err, store: s, colls: colls}
	}
}

func (m *Model) listMarkdownCmd() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		s := m.fsConn
		if s == nil {
			if m.cfg.FirestoreProj == "" && os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON") == "" {
				return markdownListMsg{err: fmt.Errorf("set FIRESTORE_PROJECT/FIREBASE_PROJECT_ID or FIREBASE_SERVICE_ACCOUNT_JSON in .env")}
			}
			var err error
			s, err = fsmod.Connect(ctx, m.cfg.FirestoreProj, m.cfg.FirestoreCred)
			if err != nil {
				return markdownListMsg{err: err}
			}
		}
		docs, err := s.ListDocs(ctx, "markdown", 50)
		colls, _ := s.ListCollections(ctx)
		out := make([]string, 0, len(docs))
		for _, id := range docs {
			label := id
			if data, derr := s.GetDoc(ctx, "markdown", id); derr == nil {
				if t, ok := data["title"].(string); ok && strings.TrimSpace(t) != "" {
					label = id + "  -  " + t
				}
			}
			out = append(out, label)
		}
		return markdownListMsg{docs: out, err: err, store: s, colls: colls}
	}
}

func (m *Model) loadColsCmd(table string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if m.dbConn == nil {
			return columnsLoadedMsg{err: fmt.Errorf("not connected")}
		}
		cols, err := m.dbConn.ListColumnsInSchema(ctx, m.dbSchema, table)
		if err != nil {
			return columnsLoadedMsg{err: err}
		}
		return columnsLoadedMsg{table: table, cols: cols}
	}
}

func (m *Model) runQueryCmd(q string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if m.dbConn == nil {
			return queryResultMsg{err: fmt.Errorf("not connected")}
		}
		rows, cols, err := m.dbConn.RunQuery(ctx, q, m.dbSchema)
		if err != nil {
			return queryResultMsg{err: err}
		}
		return queryResultMsg{cols: cols, rows: rows}
	}
}

func (m Model) updateDB(msg tea.Msg) (tea.Model, tea.Cmd) {
	km, ok := msg.(tea.KeyMsg)
	if m.sqlMode {
		if ok {
			switch km.String() {
			case "esc":
				m.sqlMode = false
				m.sqlInput.Blur()
				return m, nil
			case "enter":
				q := m.sqlInput.Value()
				if q != "" {
					m.queryHistory = append(m.queryHistory, q)
				}
				m.histIndex = len(m.queryHistory)
				m.sqlMode = false
				m.sqlInput.Blur()
				return m, m.runQueryCmd(q)
			case "up":
				if len(m.queryHistory) > 0 && m.histIndex > 0 {
					m.histIndex--
					m.sqlInput.SetValue(m.queryHistory[m.histIndex])
				}
				return m, nil
			case "down":
				if m.histIndex < len(m.queryHistory)-1 {
					m.histIndex++
					m.sqlInput.SetValue(m.queryHistory[m.histIndex])
				} else {
					m.histIndex = len(m.queryHistory)
					m.sqlInput.SetValue("")
				}
				return m, nil
			}
		}
			var cmd tea.Cmd
	m.sqlInput, cmd = m.sqlInput.Update(msg)
	return m, cmd
	}
	if m.choosingSchema {
		if !ok {
			return m, nil
		}
		switch km.String() {
		case "esc":
			m.choosingSchema = false
			return m, nil
		case "up", "k":
			if m.dbSchemaCursor > 0 {
				m.dbSchemaCursor--
			}
		case "down", "j":
			if m.dbSchemaCursor < len(m.dbSchemas)-1 {
				m.dbSchemaCursor++
			}
		case "enter":
			if len(m.dbSchemas) > 0 {
				m.dbSchema = m.dbSchemas[m.dbSchemaCursor]
				m.choosingSchema = false
				m.dbTables = nil
				m.dbCursor = 0
				return m, m.connectDBCmd()
			}
		}
		return m, nil
	}
	if !ok {
		return m, nil
	}
	switch km.String() {
	case "esc", "b":
		m.state = stateMenu
		m.showCols = false
	case "up", "k":
		if m.dbCursor > 0 {
			m.dbCursor--
		}
	case "down", "j":
		if m.dbCursor < len(m.dbTables)-1 {
			m.dbCursor++
		}
	case "enter":
		if len(m.dbTables) > 0 {
			t := m.dbTables[m.dbCursor]
			return m, m.loadColsCmd(t)
		}
	case "s":
		m.sqlMode = true
		m.sqlInput.SetValue("")
		m.sqlInput.Focus()
		return m, textinput.Blink
	case "S":
		m.choosingSchema = true
		m.dbSchemas = nil
		m.dbSchemaCursor = 0
		return m, m.loadDBSchemasCmd()
	case "q":
		m.cleanup()
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) loadDocsCmd(coll string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if m.fsConn == nil {
			return docsLoadedMsg{err: fmt.Errorf("not connected")}
		}
		docs, err := m.fsConn.ListDocs(ctx, coll, 50)
		if err != nil {
			return docsLoadedMsg{err: err}
		}
		return docsLoadedMsg{coll: coll, docs: docs}
	}
}

func (m *Model) loadDocCmd(coll, id string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if m.fsConn == nil {
			return docLoadedMsg{err: fmt.Errorf("not connected")}
		}
		data, err := m.fsConn.GetDoc(ctx, coll, id)
		if err != nil {
			return docLoadedMsg{err: err}
		}
		return docLoadedMsg{coll: coll, id: id, data: data}
	}
}

func (m Model) updateFS(msg tea.Msg) (tea.Model, tea.Cmd) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	if m.fsViewDoc {
		switch km.String() {
		case "esc", "b":
			m.fsViewDoc = false
		case "q":
			m.cleanup()
			return m, tea.Quit
		}
		return m, nil
	}
	if len(m.fsDocs) > 0 && m.fsColl != "" {
		switch km.String() {
		case "esc", "b":
			m.fsDocs = nil
			m.fsColl = ""
			m.fsDocCur = 0
		case "up", "k":
			if m.fsDocCur > 0 {
				m.fsDocCur--
			}
		case "down", "j":
			if m.fsDocCur < len(m.fsDocs)-1 {
				m.fsDocCur++
			}
		case "enter":
			if len(m.fsDocs) > 0 {
				id := m.fsDocs[m.fsDocCur]
				return m, m.loadDocCmd(m.fsColl, id)
			}
		case "q":
			m.cleanup()
			return m, tea.Quit
		}
		return m, nil
	}
	switch km.String() {
	case "esc", "b":
		m.state = stateMenu
	case "up", "k":
		if m.fsCollCur > 0 {
			m.fsCollCur--
		}
	case "down", "j":
		if m.fsCollCur < len(m.fsColls)-1 {
			m.fsCollCur++
		}
	case "enter":
		if len(m.fsColls) > 0 {
			c := m.fsColls[m.fsCollCur]
			return m, m.loadDocsCmd(c)
		}
	case "q":
		m.cleanup()
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) updateMD(msg tea.Msg) (tea.Model, tea.Cmd) {
	km, ok := msg.(tea.KeyMsg)
	if ok {
		if km.String() == "ctrl+b" {
			m.state = stateMenu
			return m, nil
		}
		if km.String() == "ctrl+s" {
			content := m.mdArea.Value()
			err := os.WriteFile(m.mdFile, []byte(content), 0644)
			if err != nil {
				m.mdStatus = "Save error: " + err.Error()
			} else {
				m.mdStatus = "Saved " + m.mdFile
			}
			return m, nil
		}
		if km.String() == "ctrl+p" {
			m.mdPreview = !m.mdPreview
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.mdArea, cmd = m.mdArea.Update(msg)
	return m, cmd
}

type modelsLoadedMsg struct {
	models []string
	err    error
}

type sqlResultMsg struct {
	sql  string
	cols []string
	rows [][]any
	db   *db.Neon
	err  error
}

type mdSavedMsg struct {
	id    string
	title string
	err   error
	store *fsmod.Store
	colls []string
}

type markdownListMsg struct {
	docs  []string
	err   error
	store *fsmod.Store
	colls []string
}

type dbInfoMsg struct {
	kind   string
	schema string
	items  []string
	db     *db.Neon
	err    error
}

func (m Model) fetchModelsCmd() tea.Cmd {
	return func() tea.Msg {
		models, err := fetchFreeModels(m.cfg.OpenRouterKey)
		return modelsLoadedMsg{models: models, err: err}
	}
}

func fetchFreeModels(apiKey string) ([]string, error) {
	req, err := http.NewRequest("GET", "https://openrouter.ai/api/v1/models", nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var payload struct {
		Data []struct {
			ID      string `json:"id"`
			Pricing struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	var free []string
	seen := map[string]bool{}
	for _, m := range payload.Data {
		isFree := strings.HasSuffix(m.ID, ":free") || (m.Pricing.Prompt == "0" && m.Pricing.Completion == "0")
		if !isFree || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		free = append(free, m.ID)
	}
	sort.Strings(free)
	if len(free) == 0 {
		free = []string{"openrouter/free"}
	}
	return free, nil
}

func (m Model) updateAI(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.choosingSchema {
		km, ok := msg.(tea.KeyMsg)
		if ok {
			switch km.String() {
			case "esc":
				m.choosingSchema = false
				m.aiLoading = false
				m.aiInput.Focus()
				return m, textinput.Blink
			case "up", "k":
				if m.dbSchemaCursor > 0 {
					m.dbSchemaCursor--
				}
				return m, nil
			case "down", "j":
				if m.dbSchemaCursor < len(m.dbSchemas)-1 {
					m.dbSchemaCursor++
				}
				return m, nil
			case "enter":
				if len(m.dbSchemas) > 0 {
					chosen := m.dbSchemas[m.dbSchemaCursor]
					m.dbSchema = chosen
					m.choosingSchema = false
					m.aiLoading = true
					m.aiHistory = append(m.aiHistory, "AI: Active schema set to: "+chosen)
					m.aiLastResponse = "Active schema set to: " + chosen
					m.aiScroll = -1
					m.aiInput.Focus()
					return m, tea.Batch(textinput.Blink, m.listTablesCmd())
				}
				return m, nil
			}
		}
		return m, nil
	}
	if m.choosingModel {
		if ml, ok := msg.(modelsLoadedMsg); ok {
			m.loadingModels = false
			if ml.err == nil && len(ml.models) > 0 {
				m.availableModels = ml.models
			}
			return m, nil
		}
		km, ok := msg.(tea.KeyMsg)
		if ok {
			switch km.String() {
			case "esc":
				m.choosingModel = false
				m.aiModelInput.Blur()
				return m, nil
			case "up":
				if len(m.availableModels) > 0 && m.modelCursor > 0 {
					m.modelCursor--
				}
				return m, nil
			case "down":
				if len(m.availableModels) > 0 && m.modelCursor < len(m.availableModels)-1 {
					m.modelCursor++
				}
				return m, nil
			case "enter":
				name := strings.TrimSpace(m.aiModelInput.Value())
				if name == "" && len(m.availableModels) > 0 {
					name = m.availableModels[m.modelCursor]
				}
				if name != "" {
					m.aiModel = name
					if m.aiClient != nil {
						m.aiClient.Model = name
					} else if m.cfg.OpenRouterKey != "" {
						m.aiClient = ai.New(m.cfg.OpenRouterKey, name)
					}
					m.aiHistory = append(m.aiHistory, "Model: "+name)
					m.aiScroll = -1
				}
				m.aiModelInput.SetValue("")
				m.choosingModel = false
				m.aiModelInput.Blur()
				return m, nil
			}
		}
		var cmd tea.Cmd
		m.aiModelInput, cmd = m.aiModelInput.Update(msg)
		return m, cmd
	}
	if m.showPalette {
		km, ok := msg.(tea.KeyMsg)
		if ok {
			switch km.String() {
			case "esc":
				m.showPalette = false
				m.paletteInput.Blur()
				return m, nil
			case "enter":
				cmdName := m.paletteInput.Value()
				m.paletteInput.SetValue("")
				m.showPalette = false
				m.paletteInput.Blur()
				m.aiHistory = append(m.aiHistory, "Cmd: "+cmdName)
				return m, nil
			}
		}
		var cmd tea.Cmd
		m.paletteInput, cmd = m.paletteInput.Update(msg)
		return m, cmd
	}
	km, ok := msg.(tea.KeyMsg)
	if ok {
		switch km.String() {
		case "up", "k":
			lines := strings.Split(m.aiContentString(), "\n")
			maxOff := len(lines) - m.aiViewHeight
			if maxOff < 0 {
				maxOff = 0
			}
			if m.aiScroll == -1 {
				m.aiScroll = maxOff
			}
			if m.aiScroll > 0 {
				m.aiScroll--
			}
			return m, nil
		case "down", "j":
			lines := strings.Split(m.aiContentString(), "\n")
			maxOff := len(lines) - m.aiViewHeight
			if maxOff < 0 {
				maxOff = 0
			}
			if m.aiScroll == -1 {
				m.aiScroll = maxOff
			}
			if m.aiScroll < maxOff {
				m.aiScroll++
			} else {
				m.aiScroll = -1
			}
			return m, nil
		case "pgup":
			lines := strings.Split(m.aiContentString(), "\n")
			maxOff := len(lines) - m.aiViewHeight
			if maxOff < 0 {
				maxOff = 0
			}
			if m.aiScroll == -1 {
				m.aiScroll = maxOff
			}
			m.aiScroll -= m.aiViewHeight
			if m.aiScroll < 0 {
				m.aiScroll = 0
			}
			return m, nil
		case "pgdown", "pgdn":
			lines := strings.Split(m.aiContentString(), "\n")
			maxOff := len(lines) - m.aiViewHeight
			if maxOff < 0 {
				maxOff = 0
			}
			if m.aiScroll == -1 {
				return m, nil
			}
			m.aiScroll += m.aiViewHeight
			if m.aiScroll >= maxOff {
				m.aiScroll = -1
			}
			return m, nil
		case "home":
			m.aiScroll = 0
			return m, nil
		case "end":
			m.aiScroll = -1
			return m, nil
		case "esc", "b":
			if !m.aiInput.Focused() {
				m.choosingSchema = false
				m.state = stateMenu
				return m, nil
			}
		case "ctrl+b":
			m.choosingSchema = false
			m.state = stateMenu
			return m, nil
		case "m":
			if !m.aiInput.Focused() {
				m.choosingModel = true
				m.aiModelInput.Focus()
				m.aiModelInput.SetValue(m.aiModel)
				m.loadingModels = true
				m.availableModels = nil
				m.modelCursor = 0
				return m, tea.Batch(textinput.Blink, m.fetchModelsCmd())
			}
		case "c":
			if !m.aiInput.Focused() && m.aiLastResponse != "" {
				if err := clipboard.WriteAll(m.aiLastResponse); err != nil {
					m.status = "Copy failed: " + err.Error()
				} else {
					m.status = "Copied AI response"
				}
				return m, nil
			}
		case "tab":
			if m.aiInput.Focused() {
				val := m.aiInput.Value()
				trimmed := strings.TrimRight(val, " ")
				tokens := strings.Fields(trimmed)
				var currentPartial, before string
				fromFound := false
				if len(tokens) >= 1 && strings.EqualFold(tokens[len(tokens)-1], "from") {
					currentPartial = ""
					before = trimmed + " "
					fromFound = true
				} else if len(tokens) >= 2 && strings.EqualFold(tokens[len(tokens)-2], "from") {
					currentPartial = tokens[len(tokens)-1]
					before = trimmed[:len(trimmed)-len(currentPartial)]
					fromFound = true
				}
				if fromFound {
					if len(m.dbTables) == 0 {
						return m, m.listTablesCmd()
					}
					// determine active prefix
					prefix := currentPartial
					if m.aiCompActive && strings.EqualFold(currentPartial, m.aiCompWord) {
						prefix = m.aiCompPrefix
					} else {
						m.aiCompPrefix = currentPartial
						m.aiCompActive = true
					}
					// collect matches for prefix
					var matches []string
					for _, t := range m.dbTables {
						if prefix == "" || strings.HasPrefix(strings.ToLower(t), strings.ToLower(prefix)) {
							matches = append(matches, t)
						}
					}
					if len(matches) == 0 {
						m.aiCompActive = false
						return m, nil
					}
					// find next index
					idx := -1
					for i, mm := range matches {
						if strings.EqualFold(mm, m.aiCompWord) {
							idx = i
							break
						}
					}
					next := 0
					if idx >= 0 {
						next = (idx + 1) % len(matches)
					}
					chosen := matches[next]
					m.aiCompWord = chosen
					m.aiInput.SetValue(before + chosen)
					m.aiInput.CursorEnd()
					return m, nil
				}
				return m, nil
			}
		case "enter":
			if m.aiInput.Focused() && m.aiInput.Value() != "" {
				q := m.aiInput.Value()
				lower := strings.ToLower(strings.TrimSpace(q))
				if strings.HasPrefix(lower, "/model") {
					arg := strings.TrimSpace(q[len("/model"):])
					m.aiInput.SetValue("")
					if arg != "" {
						m.aiModel = arg
						if m.aiClient != nil {
							m.aiClient.Model = arg
						} else if m.cfg.OpenRouterKey != "" {
							m.aiClient = ai.New(m.cfg.OpenRouterKey, arg)
						}
						m.aiHistory = append(m.aiHistory, "Model: "+arg)
					m.aiScroll = -1
						return m, nil
					}
					m.choosingModel = true
					m.aiModelInput.Focus()
					m.aiModelInput.SetValue(m.aiModel)
					m.loadingModels = true
					m.availableModels = nil
					m.modelCursor = 0
					return m, tea.Batch(textinput.Blink, m.fetchModelsCmd())
				}
				if strings.HasPrefix(lower, "/models") {
					m.aiInput.SetValue("")
					m.aiHistory = append(m.aiHistory, "Free models: openrouter/free, meta-llama/llama-3.1-8b-instruct:free, google/gemini-2.0-flash-exp:free, mistralai/mistral-7b-instruct:free")
					m.aiScroll = -1
					return m, nil
				}
				if strings.HasPrefix(lower, "/list") {
					m.aiInput.SetValue("")
					m.aiLoading = true
					m.aiHistory = append(m.aiHistory, "You: "+q)
					m.aiScroll = -1
					return m, m.listTablesCmd()
				}
				if strings.HasPrefix(lower, "/schema") {
					arg := strings.TrimSpace(q[len("/schema"):])
					m.aiInput.SetValue("")
					if arg == "" {
						m.choosingSchema = true
						m.dbSchemas = nil
						m.dbSchemaCursor = 0
						m.aiLoading = true
						m.aiInput.Blur()
						m.aiHistory = append(m.aiHistory, "You: "+q)
						m.aiScroll = -1
						return m, m.listSchemasCmd()
					}
					m.dbSchema = arg
					m.aiHistory = append(m.aiHistory, "You: "+q)
					m.aiHistory = append(m.aiHistory, "AI: Active schema set to: "+arg)
					m.aiLastResponse = "Active schema set to: " + arg
					m.aiScroll = -1
					if m.dbConn != nil {
						return m, m.listTablesCmd()
					}
					return m, nil
				}
				if strings.HasPrefix(lower, "/mdlist") {
					m.aiInput.SetValue("")
					m.aiLoading = true
					m.aiPartial = ""
					m.aiHistory = append(m.aiHistory, "You: "+q)
					m.aiScroll = -1
					return m, m.listMarkdownCmd()
				}
				savePrefix := ""
				for _, p := range []string{"/trackmd", "/mdsave", "/savemd", "/md"} {
					if strings.HasPrefix(lower, p) {
						savePrefix = p
						break
					}
				}
				if savePrefix != "" {
					content := m.aiLastResponse
					if strings.TrimSpace(content) == "" {
						content = m.aiPartial
					}
					if strings.TrimSpace(content) == "" {
						m.aiInput.SetValue("")
						m.aiHistory = append(m.aiHistory, "AI: No markdown response to save.")
						m.aiScroll = -1
						return m, nil
					}
					title := strings.TrimSpace(q[len(savePrefix):])
					if title == "" {
						for _, line := range strings.Split(content, "\n") {
							t := strings.TrimSpace(strings.TrimLeft(line, "#"))
							if t != "" {
								title = t
								break
							}
						}
						if title == "" {
							title = "AI markdown " + time.Now().Format("2006-01-02 15:04:05")
						}
					}
					m.aiInput.SetValue("")
					m.aiHistory = append(m.aiHistory, "You: "+q)
					m.aiLoading = true
					m.aiPartial = ""
					m.aiScroll = -1
					return m, m.saveMarkdownCmd(content, m.aiModel, title)
				}
				if strings.HasPrefix(lower, "/sql") {
					sql := strings.TrimSpace(q[len("/sql"):])
					m.aiInput.SetValue("")
					if sql == "" {
						m.aiHistory = append(m.aiHistory, "Usage: /sql SELECT ...")
						return m, nil
					}
					lowsql := strings.ToLower(strings.TrimSpace(sql))
					if !strings.HasPrefix(lowsql, "select") {
						m.aiHistory = append(m.aiHistory, "Error: only SELECT queries are supported")
						return m, nil
					}
					m.aiLoading = true
					m.aiPartial = ""
					m.aiHistory = append(m.aiHistory, "You: "+q)
					m.aiScroll = -1
					return m, m.runSQLCmd(sql)
				}
				if strings.HasPrefix(lower, "select") {
					sql := strings.TrimSpace(q)
					m.aiInput.SetValue("")
					m.aiLoading = true
					m.aiPartial = ""
					m.aiHistory = append(m.aiHistory, "You: "+q)
					m.aiScroll = -1
					return m, m.runSQLCmd(sql)
				}
				m.aiInput.SetValue("")
				m.aiHistory = append(m.aiHistory, "You: "+q)
				m.aiLoading = true
				m.aiPartial = ""
				m.aiScroll = -1
				return m, m.aiChatCmd(q)
			}
		}
	}
	var cmd tea.Cmd
	m.aiInput, cmd = m.aiInput.Update(msg)
	return m, cmd
}

func (m *Model) aiChatCmd(q string) tea.Cmd {
	return func() tea.Msg {
		if m.aiClient == nil {
			return aiChunkMsg{err: fmt.Errorf("set OPENROUTER_API_KEY")}
		}
		ctx := context.Background()
		system := "You are DevTool assistant. Be concise. Use markdown."
		if m.schemaText != "" {
			system += "\nDB schema:\n" + m.schemaText
		}
		// slash commands
		lower := strings.ToLower(strings.TrimSpace(q))
		if strings.HasPrefix(lower, "/summarize") {
			system += "\nTask: Summarize the following markdown concisely."
			q = strings.TrimSpace(q[len("/summarize"):])
			if q == "" {
				q = m.mdArea.Value()
			}
		} else if strings.HasPrefix(lower, "/improve") {
			system += "\nTask: Improve writing quality of the following markdown."
			q = strings.TrimSpace(q[len("/improve"):])
			if q == "" {
				q = m.mdArea.Value()
			}
		} else if strings.HasPrefix(lower, "/tag") {
			system += "\nTask: Suggest tags for the following markdown."
			q = strings.TrimSpace(q[len("/tag"):])
			if q == "" {
				q = m.mdArea.Value()
			}
		}
		// streaming via goroutine
		go func() {
			err := m.aiClient.ChatStream(ctx, system, q, func(chunk string) {
				if Program != nil {
					Program.Send(aiChunkMsg{chunk: chunk})
				}
			})
			if Program != nil {
				if err != nil {
					Program.Send(aiChunkMsg{err: err})
				} else {
					Program.Send(aiChunkMsg{done: true})
				}
			}
		}()
		return nil
	}
}

func (m Model) View() string {
	if m.showPalette {
		return m.viewPalette()
	}
	var s string
	switch m.state {
	case stateMenu:
		s = m.viewMenu()
	case stateDB:
		s = m.viewDB()
	case stateFS:
		s = m.viewFS()
	case stateMD:
		s = m.viewMD()
	case stateAI:
		s = m.viewAI()
	}
	pad := lipgloss.NewStyle().Padding(0, 2)
	return pad.Render(s)
}

func (m Model) viewPalette() string {
	var b strings.Builder
	b.WriteString(TitleStyle.Render("Command Palette (Ctrl+K)") + "\n\n")
	b.WriteString(m.paletteInput.View() + "\n\n")
	for _, c := range m.palette.List() {
		b.WriteString(fmt.Sprintf("  %-12s %s\n", c.Name, c.Description))
	}
	b.WriteString("\n" + HelpStyle.Render("Enter run  Esc close"))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, 2).Render(b.String())
}

func (m Model) viewMenu() string {
	var b strings.Builder
	b.WriteString(TitleStyle.Render("DevTool CLI") + "\n\n")
	for i, it := range m.menuItems {
		cursor := "  "
		style := MenuStyle
		if i == m.menuCursor {
			cursor = "> "
			style = SelStyle
		}
		b.WriteString(cursor + style.Render(it) + "\n")
	}
	b.WriteString("\n" + HelpStyle.Render("↑/↓ navigate  Enter select  Ctrl+K palette  q quit"))
	if m.loading {
		b.WriteString("\n" + m.spinner.View() + " loading...")
	}
	if m.status != "" {
		b.WriteString("\n" + HelpStyle.Render(m.status))
	}
	return b.String()
}

func (m Model) viewDB() string {
	var b strings.Builder
	b.WriteString(TitleStyle.Render("Neon DB") + "\n\n")
	if m.dbConn == nil {
		b.WriteString("Not connected. Set NEON_DATABASE_URL.\n")
		b.WriteString(HelpStyle.Render(m.status) + "\n")
		b.WriteString(HelpStyle.Render("esc/b back  q quit"))
		return b.String()
	}
	b.WriteString("Schema: " + m.dbSchema + "\n")
	if m.choosingSchema {
		b.WriteString("Select schema:\n")
		if len(m.dbSchemas) == 0 {
			b.WriteString(HelpStyle.Render("Loading schemas...") + "\n")
		} else {
			for i, s := range m.dbSchemas {
				if i == m.dbSchemaCursor {
					b.WriteString(SelStyle.Render("> "+s) + "\n")
				} else {
					b.WriteString("  " + s + "\n")
				}
			}
		}
		b.WriteString(HelpStyle.Render("Up/Down select  Enter confirm  Esc cancel") + "\n")
		return b.String()
	}
	b.WriteString("Tables:\n")
	for i, t := range m.dbTables {
		cursor := "  "
		style := MenuStyle
		if i == m.dbCursor {
			cursor = "> "
			style = SelStyle
		}
		b.WriteString(cursor + style.Render(t) + "\n")
	}
	if m.showCols && m.dbTable != "" {
		b.WriteString("\nColumns for " + m.dbTable + ":\n")
		for _, c := range m.dbCols {
			b.WriteString(fmt.Sprintf("  %s  %s  %s\n", c.Name, c.Type, c.Nullable))
		}
	}
	if m.sqlMode {
		b.WriteString("\nSQL> " + m.sqlInput.View() + "\n")
		b.WriteString(HelpStyle.Render("Enter run  ↑/↓ history  Esc cancel"))
	} else if m.queryErr != "" {
		b.WriteString("\n" + ErrStyle.Render("Error: "+m.queryErr) + "\n")
	} else if len(m.queryCols) > 0 {
		b.WriteString("\nResults:\n")
		b.WriteString(strings.Join(m.queryCols, " | ") + "\n")
		for _, r := range m.queryRows {
			vals := make([]string, len(r))
			for i, v := range r {
				vals[i] = fmt.Sprintf("%v", v)
			}
			b.WriteString(strings.Join(vals, " | ") + "\n")
		}
	}
	b.WriteString("\n" + lipgloss.NewStyle().Foreground(colorLink).Bold(true).Render("Schema aktif: "+m.dbSchema))
	b.WriteString("\n" + HelpStyle.Render("↑/↓ tables  Enter cols  s SQL  S schema  Ctrl+K palette  esc/b back  q quit"))
	if m.loading {
		b.WriteString("  " + m.spinner.View())
	}
	return b.String()
}

func (m Model) viewFS() string {
	var b strings.Builder
	b.WriteString(TitleStyle.Render("Firestore") + "\n\n")
	if m.fsConn == nil {
		b.WriteString("Not connected. Set FIRESTORE_PROJECT/FIREBASE_PROJECT_ID.\n")
		b.WriteString(HelpStyle.Render(m.status) + "\n")
		b.WriteString(HelpStyle.Render("esc/b back  q quit"))
		return b.String()
	}
	if m.fsViewDoc {
		b.WriteString("Doc: " + m.fsDocID + "\n")
		for k, v := range m.fsDocData {
			b.WriteString(fmt.Sprintf("  %s: %v\n", k, v))
		}
		b.WriteString("\n" + HelpStyle.Render("esc/b back  q quit"))
		return b.String()
	}
	if len(m.fsDocs) > 0 && m.fsColl != "" {
		b.WriteString("Collection: " + m.fsColl + " (docs)\n")
		for i, d := range m.fsDocs {
			cursor := "  "
			style := MenuStyle
			if i == m.fsDocCur {
				cursor = "> "
				style = SelStyle
			}
			b.WriteString(cursor + style.Render(d) + "\n")
		}
		b.WriteString("\n" + HelpStyle.Render("↑/↓ docs  Enter view  esc/b back  q quit"))
		return b.String()
	}
	b.WriteString("Collections:\n")
	for i, c := range m.fsColls {
		cursor := "  "
		style := MenuStyle
		if i == m.fsCollCur {
			cursor = "> "
			style = SelStyle
		}
		b.WriteString(cursor + style.Render(c) + "\n")
	}
	b.WriteString("\n" + HelpStyle.Render("↑/↓ collections  Enter open  Ctrl+K palette  esc/b back  q quit"))
	if m.status != "" {
		b.WriteString("\n" + HelpStyle.Render(m.status))
	}
	return b.String()
}

func (m Model) viewMD() string {
	var b strings.Builder
	b.WriteString(TitleStyle.Render("Markdown Editor") + "\n")
	b.WriteString(m.mdArea.View() + "\n")
	if m.mdPreview {
		r, _ := glamour.NewTermRenderer(glamour.WithAutoStyle(), glamour.WithWordWrap(m.width-4))
		if r != nil {
			out, err := r.Render(m.mdArea.Value())
			if err == nil {
				b.WriteString("\n--- Preview ---\n" + out)
			}
		}
	}
	if m.mdStatus != "" {
		b.WriteString("\n" + HelpStyle.Render(m.mdStatus))
	}
	b.WriteString("\n" + HelpStyle.Render("Ctrl+S save  Ctrl+P preview  Ctrl+B back"))
	return b.String()
}

func (m Model) aiContentString() string {
	var b strings.Builder
	for _, line := range m.aiHistory {
		switch {
		case strings.HasPrefix(line, "You:"):
			b.WriteString(lipgloss.NewStyle().Foreground(colorPrimary).Render(line) + "\n")
		case strings.HasPrefix(line, "Error:"):
			b.WriteString(ErrStyle.Render(line) + "\n")
		case strings.HasPrefix(line, "Cmd:"):
			b.WriteString(HelpStyle.Render(line) + "\n")
		case strings.HasPrefix(line, "MDLIST: "):
			content := strings.TrimPrefix(line, "MDLIST: ")
			b.WriteString(lipgloss.NewStyle().Foreground(colorLink).Bold(true).Render("Markdown docs:") + "\n")
			for _, tl := range strings.Split(strings.TrimRight(content, "\n"), "\n") {
				if strings.TrimSpace(tl) == "" {
					continue
				}
				parts := strings.SplitN(tl, "  -  ", 2)
				if len(parts) == 2 {
					b.WriteString(lipgloss.NewStyle().Foreground(colorGray).Render(parts[0]) + "  -  " + lipgloss.NewStyle().Foreground(colorLink).Render(parts[1]) + "\n")
				} else {
					b.WriteString(lipgloss.NewStyle().Foreground(colorGray).Render(tl) + "\n")
				}
			}
		case strings.HasPrefix(line, "AI: "):
			content := strings.TrimPrefix(line, "AI: ")
			trimmed := strings.TrimSpace(content)
			if (strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) || (strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) {
				var buf bytes.Buffer
				if err := json.Indent(&buf, []byte(trimmed), "", "  "); err == nil {
					b.WriteString(lipgloss.NewStyle().Foreground(colorLink).Bold(true).Render("AI [JSON]:") + "\n")
					b.WriteString(lipgloss.NewStyle().Foreground(colorLink).Render(buf.String()) + "\n")
				} else {
					b.WriteString("AI: " + content + "\n")
				}
			} else {
				b.WriteString(lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("AI [MD]:") + "\n")
				b.WriteString(lipgloss.NewStyle().Foreground(colorFg).Render(content) + "\n")
			}
		default:
			b.WriteString(line + "\n")
		}
	}
	if m.aiPartial != "" {
		b.WriteString("AI: " + m.aiPartial + "\n")
	}
	if m.aiLoading {
		b.WriteString(m.spinner.View() + " thinking...\n")
	}
	return b.String()
}

func (m Model) viewAI() string {
	var b strings.Builder
	b.WriteString(TitleStyle.Render("AI Assistant") + "\n")
	keyStatus := "key: missing"
	if m.cfg.OpenRouterKey != "" {
		keyStatus = "key: ok"
	}
	b.WriteString("\n")
	if m.choosingModel {
		b.WriteString("Select model:\n")
		if m.loadingModels {
			b.WriteString(HelpStyle.Render("Loading models...") + "\n")
		} else if len(m.availableModels) == 0 {
			b.WriteString(HelpStyle.Render("No models loaded. Type a name below.") + "\n")
		} else {
			start := 0
			if m.modelCursor >= 10 {
				start = m.modelCursor - 9
			}
			end := start + 20
			if end > len(m.availableModels) {
				end = len(m.availableModels)
			}
			for i := start; i < end; i++ {
				line := m.availableModels[i]
				if i == m.modelCursor {
					b.WriteString(SelStyle.Render("> "+line) + "\n")
				} else {
					b.WriteString("  " + line + "\n")
				}
			}
			if len(m.availableModels) > 20 {
				b.WriteString(HelpStyle.Render(fmt.Sprintf("%d/%d", m.modelCursor+1, len(m.availableModels))) + "\n")
			}
		}
		b.WriteString(m.aiModelInput.View() + "\n")
		b.WriteString(HelpStyle.Render("Up/Down select  Enter confirm  Esc cancel  (or type name)") + "\n")
		return b.String()
	}
	if m.choosingSchema {
		b.WriteString("Select schema:\n")
		if len(m.dbSchemas) == 0 {
			b.WriteString(HelpStyle.Render("Loading schemas...") + "\n")
		} else {
			for i, s := range m.dbSchemas {
				if i == m.dbSchemaCursor {
					b.WriteString(SelStyle.Render("> "+s) + "\n")
				} else {
					b.WriteString("  " + s + "\n")
				}
			}
		}
		b.WriteString(HelpStyle.Render("Up/Down select  Enter confirm  Esc cancel") + "\n")
		return b.String()
	}
	content := m.aiContentString()
	lines := strings.Split(content, "\n")
	height := m.aiViewHeight
	if height < 1 {
		height = 10
	}
	maxOff := len(lines) - height
	if maxOff < 0 {
		maxOff = 0
	}
	off := m.aiScroll
	if off == -1 || off > maxOff {
		off = maxOff
	}
	if off < 0 {
		off = 0
	}
	end := off + height
	if end > len(lines) {
		end = len(lines)
	}
	visible := []string{}
	if off < len(lines) {
		visible = lines[off:end]
	}
	for len(visible) < height {
		visible = append(visible, "")
	}
	b.WriteString(strings.Join(visible, "\n") + "\n")
	m.aiInput.Placeholder = "Ask AI (" + m.aiModel + ")..."
	boxWidth := m.width - 8
	if boxWidth < 20 {
		boxWidth = 20
	}
	inputBox := lipgloss.NewStyle().Width(boxWidth).Border(lipgloss.RoundedBorder()).BorderForeground(colorBorder).Background(colorSurface).Padding(0, 1).Render(m.aiInput.View())
	b.WriteString("\n" + inputBox + "\n")
	b.WriteString(lipgloss.NewStyle().Foreground(colorPrimary).Render("Model: "+m.aiModel+"  ("+keyStatus+")") + "   " + lipgloss.NewStyle().Foreground(colorLink).Bold(true).Render("Schema aktif: "+m.dbSchema) + "\n")
	b.WriteString(HelpStyle.Render("Enter send  /model /models /list /schema /md /mdlist  m model  c copy  /sql /summarize /improve /tag  Ctrl+B back"))
	return b.String()
}
